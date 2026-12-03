package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestDatasetPublishKeepsOldVersionBindingAndPruneSafety(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "发布项目"}, 201, &proj)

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
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows/import", map[string]any{"name": "销量", "definition": definition}, 201, &wf)
	var ver struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/publish", nil, 201, &ver)
	var run struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/runs", map[string]any{"version_id": ver.ID}, 201, &run)
	waitRun(t, c, run.ID, "succeeded")

	var arts struct {
		Items []struct {
			NodeID string `json:"node_id"`
			Port   string `json:"port"`
			State  string `json:"state"`
		} `json:"items"`
	}
	c.json("GET", "/api/v1/runs/"+run.ID+"/artifacts", nil, 200, &arts)
	var node, port string
	for _, a := range arts.Items {
		if strings.Contains(a.NodeID, "out") || a.Port != "" {
			node, port = a.NodeID, a.Port
			if strings.HasPrefix(a.NodeID, "out") || a.NodeID == "sink" || strings.Contains(a.NodeID, "sales") {
				break
			}
		}
	}
	if node == "" && len(arts.Items) > 0 {
		node, port = arts.Items[0].NodeID, arts.Items[0].Port
	}
	if node == "" {
		t.Fatalf("no artifacts to publish: %+v", arts.Items)
	}

	var ds struct {
		ID               string  `json:"id"`
		CurrentVersionID *string `json:"current_version_id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/datasets", map[string]any{
		"name": "销量发布结果", "type": "etl.published", "resource_spec": map[string]any{},
	}, 201, &ds)

	var v1 struct {
		ID        string `json:"id"`
		Version   int    `json:"version"`
		Status    string `json:"status"`
		Protected bool   `json:"protected"`
	}
	c.json("POST", "/api/v1/datasets/"+ds.ID+"/publish", map[string]any{
		"run_id": run.ID, "node_id": node, "port": port,
	}, 201, &v1)
	if v1.Status != "published" || !v1.Protected || v1.Version != 1 {
		t.Fatalf("v1=%+v", v1)
	}

	var pv struct {
		Source string           `json:"source"`
		Mode   string           `json:"mode"`
		Rows   []map[string]any `json:"rows"`
	}
	c.json("POST", "/api/v1/datasets/"+ds.ID+"/preview", map[string]any{"limit": 20}, 200, &pv)
	if pv.Source != "published_dataset" || !strings.Contains(pv.Mode, "v1") {
		t.Fatalf("preview should be from published v1, got source=%s mode=%s", pv.Source, pv.Mode)
	}
	if len(pv.Rows) == 0 {
		t.Fatal("published preview returned no rows")
	}
	oldSKU := ""
	if row := pv.Rows[0]; row != nil {
		for k, val := range row {
			if strings.EqualFold(k, "sku") {
				oldSKU = stringify(val)
			}
		}
	}

	// Failed publish must keep v1 as the visible version.
	resp := c.do("POST", "/api/v1/datasets/"+ds.ID+"/publish", map[string]any{
		"run_id": run.ID, "node_id": "no-such-node", "port": "out",
	}, nil)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode == http.StatusCreated {
		t.Fatalf("failed publish must not switch the visible version: %s", b)
	}
	if !strings.Contains(string(b), "已保留旧版本") {
		t.Fatalf("failure should say old version remains: %s", b)
	}
	var dsNow struct {
		CurrentVersionID *string `json:"current_version_id"`
	}
	c.json("GET", "/api/v1/datasets/"+ds.ID, nil, 200, &dsNow)
	if dsNow.CurrentVersionID == nil || *dsNow.CurrentVersionID != v1.ID {
		t.Fatalf("current version should stay %s, got %v", v1.ID, dsNow.CurrentVersionID)
	}
	var vers struct {
		Items []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"items"`
		CurrentVersionID *string `json:"current_version_id"`
	}
	c.json("GET", "/api/v1/datasets/"+ds.ID+"/versions", nil, 200, &vers)
	sawFail := false
	for _, it := range vers.Items {
		if it.Status == "failed" {
			sawFail = true
		}
	}
	if !sawFail {
		t.Fatalf("staging failure should be recorded, got %+v", vers.Items)
	}

	// Downstream binding: fixed to v1, then publish v2 from a second run; fixed still resolves v1.
	var down struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows", map[string]string{"name": "下游任务"}, 201, &down)
	var bind struct {
		ID             string  `json:"id"`
		Mode           string  `json:"mode"`
		FixedVersionID *string `json:"fixed_version_id"`
	}
	c.json("POST", "/api/v1/workflows/"+down.ID+"/bindings", map[string]any{
		"dataset_id": ds.ID, "mode": "fixed", "fixed_version_id": v1.ID,
	}, 200, &bind)
	if bind.Mode != "fixed" || bind.FixedVersionID == nil || *bind.FixedVersionID != v1.ID {
		t.Fatalf("fixed binding: %+v", bind)
	}

	// second run + v2
	var run2 struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/runs", map[string]any{"version_id": ver.ID}, 201, &run2)
	waitRun(t, c, run2.ID, "succeeded")
	var v2 struct {
		ID      string `json:"id"`
		Version int    `json:"version"`
		Status  string `json:"status"`
	}
	c.json("POST", "/api/v1/datasets/"+ds.ID+"/publish", map[string]any{
		"run_id": run2.ID, "node_id": node, "port": port,
	}, 201, &v2)
	if v2.Version == v1.Version || v2.Status != "published" {
		t.Fatalf("expected a new published version, got %+v", v2)
	}
	var resolved struct {
		ResolvedVersionID string `json:"resolved_version_id"`
		Version           int    `json:"version"`
	}
	c.json("POST", "/api/v1/bindings/"+bind.ID+"/resolve", nil, 200, &resolved)
	if resolved.ResolvedVersionID != v1.ID {
		t.Fatalf("fixed binding should stay on v1, got %s (v2=%s)", resolved.ResolvedVersionID, v2.ID)
	}

	var latestBind struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+down.ID+"/bindings", map[string]any{
		"dataset_id": ds.ID, "mode": "latest",
	}, 200, &latestBind)
	c.json("POST", "/api/v1/bindings/"+latestBind.ID+"/resolve", nil, 200, &resolved)
	if resolved.ResolvedVersionID != v2.ID {
		t.Fatalf("latest binding should resolve v2, got %s", resolved.ResolvedVersionID)
	}

	// Creating a run of the downstream workflow should record the resolved version.
	var downRun struct {
		ID     string `json:"id"`
		Inputs []struct {
			DatasetID         string `json:"dataset_id"`
			Mode              string `json:"mode"`
			ResolvedVersionID string `json:"resolved_version_id"`
		} `json:"inputs"`
	}
	c.json("POST", "/api/v1/workflows/"+down.ID+"/runs", map[string]any{"from_draft": true}, 201, &downRun)
	c.json("GET", "/api/v1/runs/"+downRun.ID, nil, 200, &downRun)
	foundLatest := false
	for _, in := range downRun.Inputs {
		if in.DatasetID == ds.ID && in.Mode == "latest" && in.ResolvedVersionID == v2.ID {
			foundLatest = true
		}
	}
	if !foundLatest {
		t.Fatalf("run should record resolved dataset version, inputs=%+v", downRun.Inputs)
	}

	// Prune must not delete published data.
	var plan struct {
		ID         string `json:"id"`
		Candidates []struct {
			Path string `json:"path"`
		} `json:"candidates"`
		Skipped []struct {
			Path      string `json:"path"`
			Protected bool   `json:"protected"`
			Reason    string `json:"reason"`
		} `json:"skipped"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/artifacts/prune/plan", nil, 201, &plan)
	for _, it := range plan.Candidates {
		if strings.Contains(it.Path, "/published/") {
			t.Fatalf("published path must not be a prune candidate: %s", it.Path)
		}
	}
	var applied struct {
		Deleted []string `json:"deleted"`
		Refused []string `json:"refused"`
		Message string   `json:"message"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/artifacts/prune", map[string]any{"plan_id": plan.ID}, 200, &applied)
	if !strings.Contains(applied.Message, "已发布") {
		t.Fatalf("prune message: %s", applied.Message)
	}
	// Preview of current (v2) and explicit v1 still work after prune.
	c.json("POST", "/api/v1/datasets/"+ds.ID+"/preview", map[string]any{"limit": 5}, 200, &pv)
	if pv.Source != "published_dataset" || len(pv.Rows) == 0 {
		t.Fatal("current published preview broken after prune")
	}
	c.json("POST", "/api/v1/datasets/"+ds.ID+"/preview", map[string]any{"limit": 5, "version_id": v1.ID}, 200, &pv)
	if pv.Source != "published_dataset" || !strings.Contains(pv.Mode, "v1") {
		t.Fatalf("v1 preview after prune: %+v", pv)
	}
	_ = st
	_ = oldSKU
}

func stringify(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(strings.Trim(strings.ReplaceAll(jsonString(v), "\"", ""), " "))
}

func jsonString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
