package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/GlassETL/etl-studio/server/internal/store"
	"github.com/gin-gonic/gin"
)

type lineageNode struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // workflow, dataset, file, connection, node
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

type lineageEdge struct {
	From    string   `json:"from"`
	To      string   `json:"to"`
	Kind    string   `json:"kind"` // reads, writes, binds, field, unknown
	Fields  []string `json:"fields,omitempty"`
	Unknown bool     `json:"unknown"`
	Note    string   `json:"note,omitempty"`
	NoteZH  string   `json:"note_zh,omitempty"`
}

type lineageGraph struct {
	Nodes []lineageNode `json:"nodes"`
	Edges []lineageEdge `json:"edges"`
}

func (s *Server) projectLineage(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "read"); !ok {
		return
	}
	g, err := s.buildLineage(c.Request.Context(), pid)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "构建血缘失败")
		return
	}
	c.JSON(http.StatusOK, g)
}

func (s *Server) assetImpact(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "read"); !ok {
		return
	}
	kind := c.Query("kind")
	id := c.Query("id")
	if kind == "" || id == "" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请指定资产类型和编号")
		return
	}
	g, err := s.buildLineage(c.Request.Context(), pid)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "构建血缘失败")
		return
	}
	key := kind + ":" + id
	down := walkFrom(g, key)
	up := walkTo(g, key)
	c.JSON(http.StatusOK, gin.H{"asset": key, "downstream": down, "upstream": up, "graph": g})
}

func (s *Server) openMetadataStatus(c *gin.Context) {
	url := strings.TrimSpace(os.Getenv("STUDIO_OPENMETADATA_URL"))
	if url == "" {
		c.JSON(http.StatusOK, gin.H{
			"enabled": false, "configured": false,
			"message": "未配置 OpenMetadata（STUDIO_OPENMETADATA_URL）。项目内血缘和影响分析仍可用，核心功能不依赖该集成。",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"enabled": true, "configured": true, "url": url,
		"message":  "已配置 OpenMetadata，但本阶段未做联调验证；关闭或不可达时不影响 Studio 核心血缘。",
		"verified": false,
	})
}

func walkFrom(g *lineageGraph, start string) []lineageNode {
	adj := map[string][]string{}
	idx := map[string]lineageNode{}
	for _, n := range g.Nodes {
		idx[n.ID] = n
	}
	for _, e := range g.Edges {
		adj[e.From] = append(adj[e.From], e.To)
	}
	seen := map[string]bool{start: true}
	var out []lineageNode
	var dfs func(string)
	dfs = func(id string) {
		for _, n := range adj[id] {
			if seen[n] {
				continue
			}
			seen[n] = true
			if node, ok := idx[n]; ok {
				out = append(out, node)
			}
			dfs(n)
		}
	}
	dfs(start)
	return out
}

func walkTo(g *lineageGraph, start string) []lineageNode {
	rev := map[string][]string{}
	idx := map[string]lineageNode{}
	for _, n := range g.Nodes {
		idx[n.ID] = n
	}
	for _, e := range g.Edges {
		rev[e.To] = append(rev[e.To], e.From)
	}
	seen := map[string]bool{start: true}
	var out []lineageNode
	var dfs func(string)
	dfs = func(id string) {
		for _, n := range rev[id] {
			if seen[n] {
				continue
			}
			seen[n] = true
			if node, ok := idx[n]; ok {
				out = append(out, node)
			}
			dfs(n)
		}
	}
	dfs(start)
	return out
}

func (s *Server) buildLineage(ctx context.Context, projectID string) (*lineageGraph, error) {
	g := &lineageGraph{Nodes: []lineageNode{}, Edges: []lineageEdge{}}
	add := func(n lineageNode) {
		for _, x := range g.Nodes {
			if x.ID == n.ID {
				return
			}
		}
		g.Nodes = append(g.Nodes, n)
	}
	link := func(e lineageEdge) { g.Edges = append(g.Edges, e) }

	wfs, err := s.Store.ListWorkflows(ctx, projectID)
	if err != nil {
		return nil, err
	}
	datasets, _ := s.Store.ListDatasets(ctx, projectID)
	dsByID := map[string]store.Dataset{}
	for _, d := range datasets {
		dsByID[d.ID] = d
		title := d.Name
		add(lineageNode{ID: "dataset:" + d.ID, Kind: "dataset", Name: title, Type: d.Type})
	}
	for _, wf := range wfs {
		add(lineageNode{ID: "workflow:" + wf.ID, Kind: "workflow", Name: wf.Name})
		def := json.RawMessage(nil)
		if wf.PublishedVersionID != nil {
			if ver, err := s.Store.Version(ctx, *wf.PublishedVersionID); err == nil {
				def = ver.Definition
			}
		}
		if len(def) == 0 {
			if d, err := s.Store.Draft(ctx, wf.ID); err == nil {
				def = d.Definition
			}
		}
		s.collectWorkflowLineage(wf.ID, wf.Name, def, add, link)

		binds, _ := s.Store.ListBindings(ctx, wf.ID)
		for _, b := range binds {
			add(lineageNode{ID: "dataset:" + b.DatasetID, Kind: "dataset", Name: dsByID[b.DatasetID].Name, Type: dsByID[b.DatasetID].Type})
			note := "绑定模式：" + b.Mode
			if b.Mode == "fixed" {
				note += "（固定版本）"
			} else {
				note += "（运行时解析最新已发布版本）"
			}
			link(lineageEdge{From: "dataset:" + b.DatasetID, To: "workflow:" + wf.ID, Kind: "binds", NoteZH: note})
		}
	}
	// published datasets produced by a run of a workflow
	for _, d := range datasets {
		if d.Type != "etl.published" {
			continue
		}
		vers, _ := s.Store.ListDatasetVersions(ctx, d.ID)
		for _, v := range vers {
			if v.Status != "published" || v.SourceRunID == nil {
				continue
			}
			run, err := s.Store.Run(ctx, *v.SourceRunID)
			if err != nil {
				continue
			}
			add(lineageNode{ID: "workflow:" + run.WorkflowID, Kind: "workflow", Name: "工作流"})
			link(lineageEdge{From: "workflow:" + run.WorkflowID, To: "dataset:" + d.ID, Kind: "writes", NoteZH: fmt.Sprintf("发布版本 v%d（节点 %s）", v.Version, strPtr(v.SourceNodeID))})
		}
	}
	return g, nil
}

func strPtr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Server) collectWorkflowLineage(wfID, wfName string, def json.RawMessage, add func(lineageNode), link func(lineageEdge)) {
	var doc struct {
		Nodes []struct {
			ID     string         `json:"id"`
			Type   string         `json:"type"`
			Config map[string]any `json:"config"`
		} `json:"nodes"`
		Edges []struct {
			Source     string `json:"source"`
			Target     string `json:"target"`
			SourcePort string `json:"source_port"`
			TargetPort string `json:"target_port"`
		} `json:"edges"`
	}
	if len(def) == 0 || json.Unmarshal(def, &doc) != nil {
		return
	}
	wfKey := "workflow:" + wfID
	for _, n := range doc.Nodes {
		nodeKey := "node:" + wfID + ":" + n.ID
		add(lineageNode{ID: nodeKey, Kind: "node", Name: wfName + " / " + n.ID, Type: n.Type})
		link(lineageEdge{From: wfKey, To: nodeKey, Kind: "contains"})
		cfg := n.Config
		if cfg == nil {
			cfg = map[string]any{}
		}
		if path, _ := cfg["path"].(string); path != "" && strings.HasPrefix(n.Type, "source.") {
			fileKey := "file:" + path
			add(lineageNode{ID: fileKey, Kind: "file", Name: path, Type: n.Type})
			link(lineageEdge{From: fileKey, To: nodeKey, Kind: "reads", NoteZH: "从文件读取"})
			link(lineageEdge{From: fileKey, To: wfKey, Kind: "reads", NoteZH: "工作流读取文件 " + path})
		}
		if dsid, _ := cfg["dataset_id"].(string); dsid != "" {
			link(lineageEdge{From: "dataset:" + dsid, To: nodeKey, Kind: "reads", NoteZH: "从数据集读取"})
			link(lineageEdge{From: "dataset:" + dsid, To: wfKey, Kind: "reads"})
		}
		switch {
		case n.Type == "transform.sql":
			link(lineageEdge{From: nodeKey, To: wfKey, Kind: "unknown", Unknown: true, NoteZH: "SQL 节点的字段级血缘未知，只记录节点存在，不会编造字段映射"})
		case n.Type == "transform.filter":
			fields := fieldNames(cfg["condition"])
			link(lineageEdge{From: nodeKey, To: wfKey, Kind: "field", Fields: fields, NoteZH: "过滤字段：" + strings.Join(fields, ", ")})
		case n.Type == "transform.join":
			var fields []string
			if keys, ok := cfg["keys"].([]any); ok {
				for _, k := range keys {
					if m, ok := k.(map[string]any); ok {
						if l, _ := m["left"].(string); l != "" {
							fields = append(fields, l)
						}
						if r, _ := m["right"].(string); r != "" {
							fields = append(fields, r)
						}
					}
				}
			}
			link(lineageEdge{From: nodeKey, To: wfKey, Kind: "field", Fields: fields, NoteZH: "连接键：" + strings.Join(fields, ", ")})
		case n.Type == "transform.aggregate":
			fields := stringList(cfg["group_by"])
			link(lineageEdge{From: nodeKey, To: wfKey, Kind: "field", Fields: fields, NoteZH: "聚合分组：" + strings.Join(fields, ", ")})
		}
	}
	for _, e := range doc.Edges {
		link(lineageEdge{
			From: "node:" + wfID + ":" + e.Source, To: "node:" + wfID + ":" + e.Target,
			Kind: "field", NoteZH: "节点连线 " + e.Source + " → " + e.Target,
		})
	}
}

func fieldNames(v any) []string {
	var out []string
	switch t := v.(type) {
	case map[string]any:
		if f, _ := t["field"].(string); f != "" {
			out = append(out, f)
		}
		for _, c := range t {
			out = append(out, fieldNames(c)...)
		}
	case []any:
		for _, c := range t {
			out = append(out, fieldNames(c)...)
		}
	}
	return unique(out)
}

func stringList(v any) []string {
	var out []string
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	case []string:
		out = t
	}
	return out
}

func unique(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
