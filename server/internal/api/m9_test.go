package api_test

import (
	"encoding/json"
	"testing"
)

func TestDraftLayoutDoesNotPolluteExecutionJSON(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "画布项目"}, 201, &proj)
	var wf struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows", map[string]string{"name": "多输入合并"}, 201, &wf)

	var draft struct {
		Revision   int             `json:"revision"`
		Definition json.RawMessage `json:"definition"`
		Layout     json.RawMessage `json:"layout"`
	}
	c.json("GET", "/api/v1/workflows/"+wf.ID+"/draft", nil, 200, &draft)

	def := map[string]any{}
	if err := json.Unmarshal(draft.Definition, &def); err != nil {
		t.Fatal(err)
	}
	def["nodes"] = []any{
		map[string]any{"id": "orders", "type": "source.csv", "version": 1, "config": map[string]any{"path": "data/orders.csv", "header": true}},
		map[string]any{"id": "costs", "type": "source.csv", "version": 1, "config": map[string]any{"path": "data/costs.csv", "header": true}},
		map[string]any{"id": "joined", "type": "transform.join", "version": 1, "config": map[string]any{"left_key": "sku", "right_key": "sku", "how": "inner"}},
	}
	def["edges"] = []any{
		map[string]any{"source": "orders", "source_port": "out", "target": "joined", "target_port": "left"},
		map[string]any{"source": "costs", "source_port": "out", "target": "joined", "target_port": "right"},
	}
	layout := map[string]any{"nodes": []any{
		map[string]any{"id": "orders", "x": 40, "y": 80},
		map[string]any{"id": "costs", "x": 40, "y": 240},
		map[string]any{"id": "joined", "x": 320, "y": 160},
	}}
	c.json("PUT", "/api/v1/workflows/"+wf.ID+"/draft", map[string]any{
		"revision": draft.Revision, "definition": def, "layout": layout,
	}, 200, &draft)

	var stored map[string]any
	if err := json.Unmarshal(draft.Definition, &stored); err != nil {
		t.Fatal(err)
	}
	if _, ok := stored["layout"]; ok {
		t.Fatal("execution definition must not contain layout")
	}
	for _, n := range stored["nodes"].([]any) {
		m := n.(map[string]any)
		if _, ok := m["x"]; ok {
			t.Fatalf("node %v has layout x in execution JSON", m["id"])
		}
	}
	var lay struct {
		Nodes []struct {
			ID string  `json:"id"`
			X  float64 `json:"x"`
			Y  float64 `json:"y"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(draft.Layout, &lay); err != nil {
		t.Fatalf("layout: %v %s", err, draft.Layout)
	}
	if len(lay.Nodes) != 3 || lay.Nodes[0].X != 40 {
		t.Fatalf("layout not round-tripped: %+v", lay)
	}

	// Illegal edge: occupy left twice, should fail engine validate after save.
	def["edges"] = append(def["edges"].([]any), map[string]any{"source": "costs", "source_port": "out", "target": "joined", "target_port": "left"})
	c.json("PUT", "/api/v1/workflows/"+wf.ID+"/draft", map[string]any{
		"revision": draft.Revision, "definition": def, "layout": layout,
	}, 200, &draft)
	var val struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/validate", nil, 200, &val)
	if val.OK {
		t.Fatal("engine validate must reject an illegal second edge into join.left")
	}
	if val.Message == "" {
		t.Fatal("expected a Chinese validation message")
	}
}
