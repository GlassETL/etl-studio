package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/GlassETL/etl-studio/server/internal/preview"
	"github.com/GlassETL/etl-studio/server/internal/store"
	"github.com/gin-gonic/gin"
)

func (s *Server) listDatasetVersions(c *gin.Context) {
	d, ok := s.datasetAccess(c, "read")
	if !ok {
		return
	}
	items, err := s.Store.ListDatasetVersions(c.Request.Context(), d.ID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "列出版本失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "current_version_id": d.CurrentVersionID})
}

func (s *Server) publishDatasetVersion(c *gin.Context) {
	d, ok := s.datasetAccess(c, "write")
	if !ok {
		return
	}
	if d.Type != "etl.published" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "只有「ETL 发布结果」类型的数据集可以从运行产物发布版本")
		return
	}
	var req struct {
		RunID  string `json:"run_id"`
		NodeID string `json:"node_id"`
		Port   string `json:"port"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.RunID) == "" || strings.TrimSpace(req.NodeID) == "" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请选择来源运行、节点和端口")
		return
	}
	if req.Port == "" {
		req.Port = "out"
	}
	run, err := s.Store.Run(c.Request.Context(), req.RunID)
	if err != nil || run.ProjectID != d.ProjectID {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "找不到来源运行或不属于本项目")
		return
	}
	prevPointer := d.CurrentVersionID

	num, err := s.Store.NextDatasetVersionNum(c.Request.Context(), d.ID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "分配版本号失败")
		return
	}
	v := &store.DatasetVersion{
		DatasetID:    d.ID,
		Version:      num,
		Status:       "staging",
		SourceRunID:  &run.ID,
		SourceNodeID: &req.NodeID,
		SourcePort:   &req.Port,
		Protected:    false,
	}
	if err := s.Store.InsertDatasetVersion(c.Request.Context(), v); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建暂存版本失败")
		return
	}

	src, art, err := s.locateRunArtifact(run, req.NodeID, req.Port)
	if err != nil {
		s.failStaging(c.Request.Context(), v.ID, err.Error())
		s.fail(c, http.StatusBadRequest, "PUBLISH_FAILED", "发布失败，已保留旧版本："+err.Error())
		return
	}
	dstDir := filepath.Join(s.Cfg.DataDir, "published", d.ID, v.ID)
	if err := os.MkdirAll(dstDir, 0o750); err != nil {
		s.failStaging(c.Request.Context(), v.ID, "创建发布目录失败："+err.Error())
		s.fail(c, http.StatusInternalServerError, "PUBLISH_FAILED", "发布失败，已保留旧版本：无法创建发布目录")
		return
	}
	dst := filepath.Join(dstDir, filepath.Base(src))
	if err := copyFile(src, dst); err != nil {
		s.failStaging(c.Request.Context(), v.ID, "复制产物失败："+err.Error())
		s.fail(c, http.StatusBadGateway, "PUBLISH_FAILED", "发布失败，已保留旧版本：无法复制运行产物")
		return
	}
	sum, size, err := checksumFile(dst)
	if err != nil || size == 0 {
		s.failStaging(c.Request.Context(), v.ID, "暂存校验失败：发布文件为空或无法读取")
		s.fail(c, http.StatusBadRequest, "PUBLISH_FAILED", "发布失败，已保留旧版本：暂存文件未通过校验")
		return
	}
	// Keep pointer unchanged until validation passes.
	if prevPointer != nil && *prevPointer != "" {
		cur, _ := s.Store.Dataset(c.Request.Context(), d.ID)
		if cur != nil && (cur.CurrentVersionID == nil || *cur.CurrentVersionID != *prevPointer) {
			s.failStaging(c.Request.Context(), v.ID, "发布中途发现版本指针被改动，已中止")
			s.fail(c, http.StatusConflict, "PUBLISH_FAILED", "发布失败，已保留旧版本")
			return
		}
	}
	fields := map[string]any{
		"status":      "published",
		"storage_ref": dst,
		"checksum":    sum,
		"protected":   1,
		"error":       nil,
	}
	if art != nil && art.RowCount != nil {
		fields["row_count"] = *art.RowCount
	}
	if err := s.Store.UpdateDatasetVersion(c.Request.Context(), v.ID, fields); err != nil {
		s.failStaging(c.Request.Context(), v.ID, "保存发布版本失败")
		s.fail(c, http.StatusInternalServerError, "PUBLISH_FAILED", "发布失败，已保留旧版本")
		return
	}
	if err := s.Store.SetCurrentDatasetVersion(c.Request.Context(), d.ID, v.ID); err != nil {
		s.failStaging(c.Request.Context(), v.ID, "切换可见版本失败")
		s.fail(c, http.StatusInternalServerError, "PUBLISH_FAILED", "发布失败，已保留旧版本")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, d.ProjectID, "dataset.publish", v.ID, "ok", rid(c))
	out, _ := s.Store.DatasetVersion(c.Request.Context(), v.ID)
	s.onDatasetPublished(c.Request.Context(), d.ID, v.ID)
	c.JSON(http.StatusCreated, out)
}

func (s *Server) failStaging(ctx context.Context, id, msg string) {
	_ = s.Store.UpdateDatasetVersion(ctx, id, map[string]any{"status": "failed", "error": msg, "protected": 0})
}

func (s *Server) locateRunArtifact(run *store.Run, nodeID, port string) (string, *store.Artifact, error) {
	arts, err := s.Store.Artifacts(context.Background(), run.ID)
	if err != nil {
		return "", nil, fmt.Errorf("读取产物索引失败")
	}
	var hit *store.Artifact
	for i := range arts {
		if arts[i].NodeID == nodeID && (port == "" || arts[i].Port == port) {
			hit = &arts[i]
			break
		}
	}
	if hit == nil {
		sinks := s.mergeSinkArtifacts(context.Background(), run, nil)
		for i := range sinks {
			if sinks[i].NodeID == nodeID && (port == "" || sinks[i].Port == port) {
				hit = &sinks[i]
				break
			}
		}
	}
	if hit == nil {
		return "", nil, fmt.Errorf("运行中没有节点 %s 端口 %s 的产物", nodeID, port)
	}
	if hit.State == "expired" || hit.State == "archive_failed" || hit.State == "missing" || hit.State == "not_retained" {
		return "", hit, fmt.Errorf("产物状态为%s，不能发布，也不会重查实时源", artifactStateLabel(hit.State))
	}
	path := resolveURI(run, hit.URI)
	if path == "" {
		return "", hit, fmt.Errorf("找不到产物文件")
	}
	if st, err := os.Stat(path); err != nil || st.Size() == 0 {
		return "", hit, fmt.Errorf("产物文件不存在或为空")
	}
	return path, hit, nil
}

func (s *Server) mergeSinkArtifacts(ctx context.Context, run *store.Run, items []store.Artifact) []store.Artifact {
	if run == nil || run.WorkflowVersionID == "" {
		return items
	}
	ver, err := s.Store.Version(ctx, run.WorkflowVersionID)
	if err != nil || ver == nil {
		return items
	}
	var def struct {
		Nodes []struct {
			ID     string         `json:"id"`
			Type   string         `json:"type"`
			Config map[string]any `json:"config"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(ver.Definition, &def); err != nil {
		return items
	}
	have := map[string]bool{}
	for _, it := range items {
		have[it.NodeID+"/"+it.Port] = true
	}
	for _, n := range def.Nodes {
		if !strings.HasPrefix(n.Type, "sink.") {
			continue
		}
		if have[n.ID+"/out"] {
			continue
		}
		path, _ := n.Config["path"].(string)
		if strings.TrimSpace(path) == "" {
			continue
		}
		var cands []string
		if filepath.IsAbs(path) {
			cands = append(cands, path)
		}
		if run.WorkspacePath != nil && *run.WorkspacePath != "" {
			ws := *run.WorkspacePath
			cands = append(cands, filepath.Join(ws, path), filepath.Join(filepath.Dir(ws), "src", path), filepath.Join(ws, "src", path))
		}
		var found string
		var size int64
		for _, p := range cands {
			st, err := os.Stat(p)
			if err == nil && st.Size() > 0 && !st.IsDir() {
				found = p
				size = st.Size()
				break
			}
		}
		if found == "" {
			continue
		}
		sz := size
		items = append(items, store.Artifact{NodeID: n.ID, Port: "out", URI: found, State: "available", Size: &sz})
		have[n.ID+"/out"] = true
	}
	return items
}

func resolveURI(run *store.Run, uri string) string {
	if uri == "" {
		return ""
	}
	var cands []string
	if filepath.IsAbs(uri) {
		cands = append(cands, uri)
	} else {
		cands = append(cands, uri)
		if run != nil && run.WorkspacePath != nil && *run.WorkspacePath != "" {
			ws := *run.WorkspacePath
			cands = append(cands,
				filepath.Join(ws, uri),
				filepath.Join(ws, "src", uri),
				filepath.Join(filepath.Dir(ws), "src", uri),
				filepath.Join(filepath.Dir(ws), "src", filepath.Base(uri)),
			)
		}
	}
	for _, p := range cands {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func checksumFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func (s *Server) upsertBinding(c *gin.Context) {
	wf, ok := s.workflowAccess(c, c.Param("workflowId"), "write")
	if !ok {
		return
	}
	var req struct {
		DatasetID      string `json:"dataset_id"`
		Mode           string `json:"mode"`
		FixedVersionID string `json:"fixed_version_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.DatasetID) == "" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请选择要绑定的数据集")
		return
	}
	mode := req.Mode
	if mode == "" {
		mode = "latest"
	}
	if mode != "fixed" && mode != "latest" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "绑定方式只能是「固定版本」或「每次解析最新已发布版本」")
		return
	}
	ds, err := s.Store.Dataset(c.Request.Context(), req.DatasetID)
	if err != nil || ds.ProjectID != wf.ProjectID {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "数据集不存在或不属于本项目")
		return
	}
	b := &store.DatasetBinding{ProjectID: wf.ProjectID, WorkflowID: wf.ID, DatasetID: ds.ID, Mode: mode}
	if mode == "fixed" {
		vid := req.FixedVersionID
		if vid == "" && ds.CurrentVersionID != nil {
			vid = *ds.CurrentVersionID
		}
		if vid == "" {
			s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "固定版本绑定时请指定一个已发布版本")
			return
		}
		ver, err := s.Store.DatasetVersion(c.Request.Context(), vid)
		if err != nil || ver.DatasetID != ds.ID || ver.Status != "published" {
			s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "指定的数据集版本不可用")
			return
		}
		b.FixedVersionID = &vid
	}
	if err := s.Store.UpsertBinding(c.Request.Context(), b); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "保存绑定失败")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, wf.ProjectID, "dataset.bind", b.ID, "ok", rid(c))
	items, _ := s.Store.ListBindings(c.Request.Context(), wf.ID)
	for i := range items {
		if items[i].DatasetID == ds.ID {
			c.JSON(http.StatusOK, items[i])
			return
		}
	}
	c.JSON(http.StatusOK, b)
}

func (s *Server) listBindings(c *gin.Context) {
	wf, ok := s.workflowAccess(c, c.Param("workflowId"), "read")
	if !ok {
		return
	}
	items, err := s.Store.ListBindings(c.Request.Context(), wf.ID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "列出绑定失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) resolveBinding(c *gin.Context) {
	b, err := s.Store.Binding(c.Request.Context(), c.Param("bindingId"))
	if err != nil {
		s.fail(c, http.StatusNotFound, "NOT_FOUND", "找不到绑定")
		return
	}
	if _, ok := s.member(c, b.ProjectID, "read"); !ok {
		return
	}
	res, err := s.resolveDatasetBinding(c.Request.Context(), *b)
	if err != nil {
		s.fail(c, http.StatusBadRequest, "RESOLVE_FAILED", err.Error())
		return
	}
	_ = s.Store.SetBindingResolved(c.Request.Context(), b.ID, res.ID)
	c.JSON(http.StatusOK, gin.H{
		"binding_id": b.ID, "dataset_id": b.DatasetID, "mode": b.Mode,
		"resolved_version_id": res.ID, "version": res.Version, "status": res.Status,
		"storage_ref": res.StorageRef,
	})
}

func (s *Server) resolveDatasetBinding(ctx context.Context, b store.DatasetBinding) (*store.DatasetVersion, error) {
	ds, err := s.Store.Dataset(ctx, b.DatasetID)
	if err != nil {
		return nil, fmt.Errorf("找不到数据集")
	}
	var id string
	if b.Mode == "fixed" {
		if b.FixedVersionID == nil {
			return nil, fmt.Errorf("固定版本绑定没有指定版本")
		}
		id = *b.FixedVersionID
	} else if ds.CurrentVersionID != nil {
		id = *ds.CurrentVersionID
	}
	if id == "" {
		return nil, fmt.Errorf("数据集还没有已发布版本")
	}
	ver, err := s.Store.DatasetVersion(ctx, id)
	if err != nil || ver.Status != "published" {
		return nil, fmt.Errorf("解析到的版本不可用")
	}
	return ver, nil
}

func (s *Server) recordRunInputs(ctx context.Context, run *store.Run) {
	bindings, err := s.Store.ListBindings(ctx, run.WorkflowID)
	if err != nil {
		return
	}
	for _, b := range bindings {
		ver, err := s.resolveDatasetBinding(ctx, b)
		if err != nil {
			continue
		}
		_ = s.Store.SetBindingResolved(ctx, b.ID, ver.ID)
		in := store.RunInput{RunID: run.ID, DatasetID: b.DatasetID, Mode: b.Mode, ResolvedVersionID: ver.ID}
		in.RequestedVersionID = b.FixedVersionID
		_ = s.Store.InsertRunInput(ctx, in)
	}
}

type pruneItem struct {
	Path      string `json:"path"`
	RunID     string `json:"run_id,omitempty"`
	Reason    string `json:"reason"`
	Protected bool   `json:"protected"`
}

func (s *Server) createPrunePlan(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "write"); !ok {
		return
	}
	protected, err := s.Store.ProtectedStorageRefs(c.Request.Context(), pid)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取受保护发布产物失败")
		return
	}
	prot := map[string]bool{}
	for _, p := range protected {
		prot[filepath.Clean(p)] = true
	}
	pinned, _ := s.Store.PinnedRunIDs(c.Request.Context(), pid)
	runs, _ := s.Store.ListProjectRunWorkspaces(c.Request.Context(), pid)
	candidates, skipped := make([]pruneItem, 0), make([]pruneItem, 0)
	for _, run := range runs {
		arts, _ := s.Store.Artifacts(c.Request.Context(), run.ID)
		for _, a := range arts {
			path := resolveURI(&run, a.URI)
			if path == "" {
				continue
			}
			item := pruneItem{Path: path, RunID: run.ID}
			if prot[filepath.Clean(path)] {
				item.Protected = true
				item.Reason = "已被已发布数据集引用，清理时不会删除"
				skipped = append(skipped, item)
				continue
			}
			if pinned[run.ID] {
				item.Protected = true
				item.Reason = "运行已锁定，清理时不会删除"
				skipped = append(skipped, item)
				continue
			}
			// published copies live under DataDir/published and are never candidates
			if strings.Contains(filepath.ToSlash(path), "/published/") {
				item.Protected = true
				item.Reason = "位于发布目录，清理时不会删除"
				skipped = append(skipped, item)
				continue
			}
			item.Reason = "未锁定且未被发布数据集引用的运行产物"
			candidates = append(candidates, item)
		}
	}
	body, _ := json.Marshal(gin.H{"candidates": candidates, "skipped": skipped})
	plan := &store.PrunePlan{ProjectID: pid, CreatedBy: currentUser(c).ID, Plan: body}
	if err := s.Store.CreatePrunePlan(c.Request.Context(), plan); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "保存清理计划失败")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": plan.ID, "candidates": candidates, "skipped": skipped})
}

func (s *Server) applyPrunePlan(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "write"); !ok {
		return
	}
	var req struct {
		PlanID string `json:"plan_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.PlanID == "" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请提供清理计划")
		return
	}
	plan, err := s.Store.PrunePlan(c.Request.Context(), req.PlanID)
	if err != nil || plan.ProjectID != pid {
		s.fail(c, http.StatusNotFound, "NOT_FOUND", "找不到清理计划")
		return
	}
	if plan.Applied {
		s.fail(c, http.StatusConflict, "ALREADY_APPLIED", "该清理计划已经执行过")
		return
	}
	var parsed struct {
		Candidates []pruneItem `json:"candidates"`
	}
	_ = json.Unmarshal(plan.Plan, &parsed)
	protected, _ := s.Store.ProtectedStorageRefs(c.Request.Context(), pid)
	prot := map[string]bool{}
	for _, p := range protected {
		prot[filepath.Clean(p)] = true
	}
	var deleted, refused []string
	for _, it := range parsed.Candidates {
		clean := filepath.Clean(it.Path)
		if prot[clean] || strings.Contains(filepath.ToSlash(clean), "/published/") || it.Protected {
			refused = append(refused, clean)
			continue
		}
		if err := os.Remove(clean); err == nil {
			deleted = append(deleted, clean)
		}
	}
	_ = s.Store.MarkPruneApplied(c.Request.Context(), plan.ID)
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, pid, "artifacts.prune", plan.ID, "ok", rid(c))
	c.JSON(http.StatusOK, gin.H{"deleted": deleted, "refused": refused, "message": "已发布数据不会被删除"})
}

func (s *Server) previewPublished(ctx context.Context, d *store.Dataset, versionID string, limit int) (*preview.Result, error) {
	var ver *store.DatasetVersion
	var err error
	if versionID != "" {
		ver, err = s.Store.DatasetVersion(ctx, versionID)
	} else if d.CurrentVersionID != nil {
		ver, err = s.Store.DatasetVersion(ctx, *d.CurrentVersionID)
	}
	if err != nil || ver == nil {
		return nil, fmt.Errorf("该数据集还没有可用的已发布版本")
	}
	if ver.DatasetID != d.ID {
		return nil, fmt.Errorf("版本不属于该数据集")
	}
	if ver.Status != "published" || ver.StorageRef == nil {
		return nil, fmt.Errorf("该版本不可用（状态：%s），仍显示旧的已发布版本或请重新发布", ver.Status)
	}
	path := *ver.StorageRef
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("已发布文件不存在，不会重新查询实时数据源")
	}
	srcType := "source.parquet"
	switch strings.ToLower(filepath.Ext(path)) {
	case ".csv":
		srcType = "source.csv"
	case ".json":
		srcType = "source.json"
	case ".xlsx", ".xls":
		srcType = "source.excel"
	}
	cfg := map[string]any{"path": filepath.Base(path)}
	if srcType == "source.csv" {
		cfg["header"] = true
	}
	res, err := preview.Run(ctx, s.Engine, preview.Request{
		SourceType: srcType, Config: cfg, AllowedDir: filepath.Dir(path), Limit: limit,
		WorkDir: filepath.Join(s.Cfg.DataDir, "preview", "published-"+ver.ID),
	})
	if err != nil {
		return nil, err
	}
	res.Source = "published_dataset"
	res.Mode = fmt.Sprintf("已发布版本 v%d", ver.Version)
	return res, nil
}
