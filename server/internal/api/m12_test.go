package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/GlassETL/etl-studio/server/internal/store"
)

func TestMidNodeFailureBlockedSinkAndSSEResume(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "运行中心项目"}, 201, &proj)
	orders, err := os.ReadFile("/workspace/etl-engine/examples/data/orders.csv")
	if err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/files", map[string]string{"path": "data/orders.csv", "content": string(orders)}, 201, nil)

	def := map[string]any{
		"version": 1, "workflow_id": "mid_fail", "name": "中途失败",
		"execution": map[string]any{"mode": "debug", "materialization": "auto"},
		"nodes": []any{
			map[string]any{"id": "orders", "type": "source.csv", "version": 1, "config": map[string]any{"path": "data/orders.csv", "header": true}},
			map[string]any{"id": "valid", "type": "transform.filter", "version": 1, "config": map[string]any{"condition": map[string]any{"field": "quantity", "operator": "gt", "value": 0}}},
			map[string]any{"id": "boom", "type": "transform.sql", "version": 1, "config": map[string]any{"sql": "SELECT * FROM input"}},
			map[string]any{"id": "out", "type": "sink.csv", "version": 1, "config": map[string]any{"path": "output/nope.csv", "header": true}},
		},
		"edges": []any{
			map[string]any{"source": "orders", "source_port": "out", "target": "valid", "target_port": "in"},
			map[string]any{"source": "valid", "source_port": "out", "target": "boom", "target_port": "in"},
			map[string]any{"source": "boom", "source_port": "out", "target": "out", "target_port": "in"},
		},
	}
	var wf struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows/import", map[string]any{"name": "中途失败", "definition": def}, 201, &wf)
	var ver struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/publish", nil, 201, &ver)
	var run struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/runs", map[string]any{"version_id": ver.ID}, 201, &run)

	var detail struct {
		Status string  `json:"status"`
		Error  *string `json:"error"`
		Nodes  []struct {
			NodeID string  `json:"node_id"`
			Status string  `json:"status"`
			Error  *string `json:"error"`
		} `json:"nodes"`
	}
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		c.json("GET", "/api/v1/runs/"+run.ID, nil, 200, &detail)
		if detail.Status == "failed" || detail.Status == "canceled" {
			break
		}
		if detail.Status == "succeeded" {
			t.Fatal("injected mid-node failure must not make the run succeed")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if detail.Status != "failed" {
		t.Fatalf("run status=%s want failed nodes=%+v", detail.Status, detail.Nodes)
	}
	byID := map[string]string{}
	boomErr := ""
	for _, n := range detail.Nodes {
		byID[n.NodeID] = n.Status
		if n.NodeID == "boom" && n.Error != nil {
			boomErr = *n.Error
		}
	}
	if byID["orders"] != "succeeded" || byID["valid"] != "succeeded" {
		t.Fatalf("upstream nodes should succeed, got %v", byID)
	}
	if byID["boom"] != "failed" {
		t.Fatalf("injected node should be failed, got %v", byID)
	}
	if boomErr == "" && detail.Error == nil {
		t.Fatal("failed mid-node should surface an error message")
	}
	if byID["out"] != "blocked" && byID["out"] != "skipped" {
		t.Fatalf("downstream sink should be blocked or skipped, got %v", byID)
	}

	var evs struct {
		Items []struct {
			Sequence int64 `json:"sequence"`
		} `json:"items"`
	}
	c.json("GET", "/api/v1/runs/"+run.ID+"/events?format=json", nil, 200, &evs)
	if len(evs.Items) < 2 {
		t.Fatalf("expected persisted events, got %d", len(evs.Items))
	}
	mid := evs.Items[0].Sequence
	resp := c.do("GET", "/api/v1/runs/"+run.ID+"/events?format=json", nil, map[string]string{"Last-Event-ID": itoa(int(mid))})
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("resume events: %d %s", resp.StatusCode, b)
	}
	var evs2 struct {
		Items []struct {
			Sequence int64 `json:"sequence"`
		} `json:"items"`
	}
	if err := json.Unmarshal(b, &evs2); err != nil {
		t.Fatal(err)
	}
	for _, it := range evs2.Items {
		if it.Sequence <= mid {
			t.Fatalf("reconnect replayed sequence %d (last id %d)", it.Sequence, mid)
		}
	}

	sseReq, err := http.NewRequest("GET", hs.URL+"/api/v1/runs/"+run.ID+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	sseReq.Header.Set("Authorization", "Bearer "+c.token)
	sseReq.Header.Set("Last-Event-ID", itoa(int(mid)))
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatal(err)
	}
	defer sseResp.Body.Close()
	sc := bufio.NewScanner(sseResp.Body)
	for i := 0; i < 40 && sc.Scan(); i++ {
		line := sc.Text()
		if strings.HasPrefix(line, "id:") {
			seq := strings.TrimSpace(strings.TrimPrefix(line, "id:"))
			n := 0
			for _, ch := range seq {
				if ch >= '0' && ch <= '9' {
					n = n*10 + int(ch-'0')
				}
			}
			if n > 0 && n <= int(mid) {
				t.Fatalf("SSE replayed id %d <= %d", n, mid)
			}
		}
		if strings.Contains(line, "event: done") {
			break
		}
	}

	var listed struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	c.json("GET", "/api/v1/projects/"+proj.ID+"/runs", nil, 200, &listed)
	found := false
	for _, it := range listed.Items {
		if it.ID == run.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("run list missing %s", run.ID)
	}
	var pinned struct {
		Pinned bool `json:"pinned"`
	}
	c.json("POST", "/api/v1/runs/"+run.ID+"/pin", nil, 200, &pinned)
	if !pinned.Pinned {
		t.Fatal("expected pinned=true")
	}

	if err := st.UpsertArtifact(context.Background(), run.ID, store.Artifact{
		NodeID: "orders", Port: "out", URI: "mem://expired", State: "expired",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertArtifact(context.Background(), run.ID, store.Artifact{
		NodeID: "valid", Port: "out", URI: "mem://archive", State: "archive_failed",
	}); err != nil {
		t.Fatal(err)
	}
	resp = c.do("GET", "/api/v1/runs/"+run.ID+"/artifacts", nil, nil)
	ab, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(ab), "已过期") || !strings.Contains(string(ab), "归档失败") {
		t.Fatalf("expired and archive failure must be explicit: %s", ab)
	}
	if !strings.Contains(string(ab), "不会重新查询实时数据源") {
		t.Fatalf("expired/archive notes should say they will not re-query live sources: %s", ab)
	}
}

func TestResumeRefusesWhenSinkAlreadyWritten(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "恢复项目"}, 201, &proj)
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
	_ = st
	resp := c.do("POST", "/api/v1/runs/"+run.ID+"/resume", map[string]string{"from_node": "orders"}, nil)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 when sink already wrote, got %d %s", resp.StatusCode, b)
	}
	if !strings.Contains(string(b), "不会自动重放外部 Sink") {
		t.Fatalf("message should refuse blind sink replay: %s", b)
	}
}
