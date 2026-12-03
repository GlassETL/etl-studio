package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmptyJoinConfigCannotPublish(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "配置项目"}, 201, &proj)
	var wf struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows", map[string]string{"name": "空连接"}, 201, &wf)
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
		map[string]any{"id": "joined", "type": "transform.join", "version": 1, "config": map[string]any{}},
	}
	def["edges"] = []any{
		map[string]any{"source": "orders", "source_port": "out", "target": "joined", "target_port": "left"},
		map[string]any{"source": "costs", "source_port": "out", "target": "joined", "target_port": "right"},
	}
	c.json("PUT", "/api/v1/workflows/"+wf.ID+"/draft", map[string]any{
		"revision": draft.Revision, "definition": def, "layout": map[string]any{"nodes": []any{}},
	}, 200, &draft)

	resp := c.do("POST", "/api/v1/workflows/"+wf.ID+"/publish", nil, nil)
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusCreated {
		t.Fatalf("empty join config must not publish successfully, body=%s", body)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", resp.StatusCode, body)
	}
	var errBody struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &errBody); err != nil {
		t.Fatal(err)
	}
	if errBody.Code != "EMPTY_CONFIG" {
		t.Fatalf("code=%s want EMPTY_CONFIG body=%s", errBody.Code, body)
	}
	if !strings.Contains(errBody.Message, "空配置不能发布") {
		t.Fatalf("message should tell user empty config cannot be published: %s", errBody.Message)
	}
}

func TestCompositeJoinAndAllocationExecute(t *testing.T) {
	hs, st, cfg := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "复合连接与分摊"}, 201, &proj)

	orders := "order_id,sku,region,quantity\n1,A,east,2\n2,A,west,3\n3,B,east,1\n"
	costs := "sku,region,unit_cost\nA,east,1.50\nA,west,2.00\nB,east,3.00\n"
	c.json("POST", "/api/v1/projects/"+proj.ID+"/files", map[string]string{"path": "data/orders_region.csv", "content": orders}, 201, nil)
	c.json("POST", "/api/v1/projects/"+proj.ID+"/files", map[string]string{"path": "data/costs_region.csv", "content": costs}, 201, nil)

	fees, err := os.ReadFile("/workspace/etl-engine/examples/data/fees.csv")
	if err != nil {
		t.Fatal(err)
	}
	weights, err := os.ReadFile("/workspace/etl-engine/examples/data/dept_weights.csv")
	if err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/files", map[string]string{"path": "data/fees.csv", "content": string(fees)}, 201, nil)
	c.json("POST", "/api/v1/projects/"+proj.ID+"/files", map[string]string{"path": "data/dept_weights.csv", "content": string(weights)}, 201, nil)

	joinDef := map[string]any{
		"version": 1, "workflow_id": "sku_region_join", "name": "按商品和地区连接",
		"execution": map[string]any{"mode": "debug", "materialization": "auto"},
		"nodes": []any{
			map[string]any{"id": "orders", "type": "source.csv", "version": 1, "config": map[string]any{
				"path": "data/orders_region.csv", "header": true,
				"columns": []any{
					map[string]any{"name": "order_id", "type": "INTEGER"},
					map[string]any{"name": "sku", "type": "VARCHAR"},
					map[string]any{"name": "region", "type": "VARCHAR"},
					map[string]any{"name": "quantity", "type": "INTEGER", "nullable": true},
				},
			}},
			map[string]any{"id": "costs", "type": "source.csv", "version": 1, "config": map[string]any{
				"path": "data/costs_region.csv", "header": true,
				"columns": []any{
					map[string]any{"name": "sku", "type": "VARCHAR"},
					map[string]any{"name": "region", "type": "VARCHAR"},
					map[string]any{"name": "unit_cost", "type": "DECIMAL(18,4)"},
				},
			}},
			map[string]any{"id": "joined", "type": "transform.join", "version": 1, "config": map[string]any{
				"join_type": "inner",
				"keys":      []any{map[string]any{"left": "sku", "right": "sku"}, map[string]any{"left": "region", "right": "region"}},
				"conflict":  "suffix",
			}},
			map[string]any{"id": "out_csv", "type": "sink.csv", "version": 1, "config": map[string]any{"path": "output/joined_region.csv", "header": true}},
		},
		"edges": []any{
			map[string]any{"source": "orders", "source_port": "out", "target": "joined", "target_port": "left"},
			map[string]any{"source": "costs", "source_port": "out", "target": "joined", "target_port": "right"},
			map[string]any{"source": "joined", "source_port": "out", "target": "out_csv", "target_port": "in"},
		},
	}
	var joinWF struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows/import", map[string]any{"name": "按商品和地区连接", "definition": joinDef}, 201, &joinWF)
	var joinVer struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+joinWF.ID+"/publish", nil, 201, &joinVer)
	var joinRun struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+joinWF.ID+"/runs", map[string]any{"version_id": joinVer.ID}, 201, &joinRun)
	waitRun(t, c, joinRun.ID, "succeeded")

	outPath := filepath.Join(cfg.DataDir, "runs", joinRun.ID, "src", "output", "joined_region.csv")
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("composite join output missing: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "unit_cost") {
		t.Fatalf("join output should include unit_cost:\n%s", text)
	}
	// 3 orders each match exactly one cost row when joining on sku+region (not a cartesian on sku).
	rows := 0
	for i, line := range strings.Split(strings.TrimSpace(text), "\n") {
		if i == 0 {
			continue
		}
		if strings.TrimSpace(line) != "" {
			rows++
		}
	}
	if rows != 3 {
		t.Fatalf("composite join should yield 3 rows, got %d\n%s", rows, text)
	}
	if !strings.Contains(text, "A,east") || !strings.Contains(text, "A,west") || !strings.Contains(text, "B,east") {
		t.Fatalf("expected all sku+region pairs in output:\n%s", text)
	}

	allocRaw, err := os.ReadFile("/workspace/etl-engine/examples/sku_allocation.json")
	if err != nil {
		t.Fatal(err)
	}
	var allocDef any
	if err := json.Unmarshal(allocRaw, &allocDef); err != nil {
		t.Fatal(err)
	}
	var allocWF struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows/import", map[string]any{"name": "费用分摊", "definition": allocDef}, 201, &allocWF)
	var allocVer struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+allocWF.ID+"/publish", nil, 201, &allocVer)
	var allocRun struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+allocWF.ID+"/runs", map[string]any{"version_id": allocVer.ID}, 201, &allocRun)
	waitRun(t, c, allocRun.ID, "succeeded")
	allocOut := filepath.Join(cfg.DataDir, "runs", allocRun.ID, "src", "output", "allocation.csv")
	allocBytes, err := os.ReadFile(allocOut)
	if err != nil {
		t.Fatalf("allocation output missing: %v", err)
	}
	if !strings.Contains(string(allocBytes), "dept") || len(strings.TrimSpace(string(allocBytes))) < 10 {
		t.Fatalf("allocation output looks empty:\n%s", allocBytes)
	}
}
