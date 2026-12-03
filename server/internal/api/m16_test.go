package api_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestLineageImpactUnknownSQLAndOpenMetadataOptional(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "治理项目"}, 201, &proj)

	orders, err := os.ReadFile("/workspace/etl-engine/examples/data/orders.csv")
	if err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/files", map[string]string{"path": "data/orders.csv", "content": string(orders)}, 201, nil)
	def, err := os.ReadFile("/workspace/etl-engine/examples/sku_sales.json")
	if err != nil {
		t.Fatal(err)
	}
	var definition any
	if err := json.Unmarshal(def, &definition); err != nil {
		t.Fatal(err)
	}
	var wf struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows/import", map[string]any{"name": "销量血缘", "definition": definition}, 201, &wf)
	var ver struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/publish", nil, 201, &ver)
	var run struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/runs", map[string]any{"version_id": ver.ID}, 201, &run)
	waitRun(t, c, run.ID, "succeeded")

	var ds struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/datasets", map[string]any{"name": "发布销量", "type": "etl.published", "resource_spec": map[string]any{}}, 201, &ds)
	c.json("POST", "/api/v1/datasets/"+ds.ID+"/publish", map[string]any{"run_id": run.ID, "node_id": "output", "port": "out"}, 201, nil)
	var down struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows", map[string]string{"name": "下游血缘"}, 201, &down)
	c.json("POST", "/api/v1/workflows/"+down.ID+"/bindings", map[string]any{"dataset_id": ds.ID, "mode": "latest"}, 200, nil)

	var g struct {
		Nodes []struct {
			ID, Kind, Name, Type string
		} `json:"nodes"`
		Edges []struct {
			From, To, Kind string
			NoteZH         string   `json:"note_zh"`
			Unknown        bool     `json:"unknown"`
			Fields         []string `json:"fields"`
		} `json:"edges"`
	}
	c.json("GET", "/api/v1/projects/"+proj.ID+"/lineage", nil, 200, &g)
	has := func(kind, needle string) bool {
		for _, n := range g.Nodes {
			if n.Kind == kind && (strings.Contains(n.Name, needle) || strings.Contains(n.ID, needle) || n.Type == needle) {
				return true
			}
		}
		return false
	}
	if !has("file", "orders.csv") || !has("workflow", "销量血缘") || !has("dataset", "发布销量") || !has("workflow", "下游血缘") {
		b, _ := json.Marshal(g.Nodes)
		t.Fatalf("lineage missing expected assets: %s", b)
	}
	wrote, bound := false, false
	for _, e := range g.Edges {
		if e.From == "workflow:"+wf.ID && e.To == "dataset:"+ds.ID && e.Kind == "writes" {
			wrote = true
		}
		if e.From == "dataset:"+ds.ID && e.To == "workflow:"+down.ID && e.Kind == "binds" {
			bound = true
		}
	}
	if !wrote || !bound {
		b, _ := json.Marshal(g.Edges)
		t.Fatalf("expected write and bind edges, got %s", b)
	}

	var impact struct {
		Downstream []struct {
			ID, Kind, Name string
		} `json:"downstream"`
		Upstream []struct {
			ID, Kind, Name string
		} `json:"upstream"`
	}
	c.json("GET", "/api/v1/projects/"+proj.ID+"/impact?kind=dataset&id="+ds.ID, nil, 200, &impact)
	foundDown := false
	for _, n := range impact.Downstream {
		if n.ID == "workflow:"+down.ID {
			foundDown = true
		}
	}
	if !foundDown {
		t.Fatalf("impact of published dataset should include downstream workflow: %+v", impact.Downstream)
	}

	sqlDef := map[string]any{
		"version": 1, "name": "sql未知",
		"nodes": []any{
			map[string]any{"id": "orders", "type": "source.csv", "config": map[string]any{"path": "data/orders.csv", "header": true}},
			map[string]any{"id": "q", "type": "transform.sql", "config": map[string]any{"sql": "SELECT * FROM input"}},
		},
		"edges": []any{map[string]any{"source": "orders", "source_port": "out", "target": "q", "target_port": "in"}},
	}
	var sqlWF struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows/import", map[string]any{"name": "SQL未知血缘", "definition": sqlDef}, 201, &sqlWF)
	c.json("GET", "/api/v1/projects/"+proj.ID+"/lineage", nil, 200, &g)
	unknown := false
	for _, e := range g.Edges {
		if e.Unknown && strings.Contains(e.NoteZH, "未知") {
			unknown = true
		}
	}
	if !unknown {
		t.Fatal("SQL node must be marked as unknown field lineage, not invented")
	}

	var om struct {
		Enabled bool   `json:"enabled"`
		Message string `json:"message"`
	}
	c.json("GET", "/api/v1/integrations/openmetadata", nil, 200, &om)
	if om.Enabled {
		t.Fatal("OpenMetadata should be disabled when unconfigured")
	}
	if !strings.Contains(om.Message, "不依赖") && !strings.Contains(om.Message, "仍可用") {
		t.Fatalf("status should say core lineage works without OM: %s", om.Message)
	}
	// lineage still works (already 200 above)
	_ = st
}
