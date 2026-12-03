package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/GlassETL/etl-studio/server/internal/store"
	"github.com/google/uuid"
)

func TestScheduleIdempotencyOverlapCancelLeaseAndDeps(t *testing.T) {
	hs, st, _, srv := setupAll(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	ctx := context.Background()
	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "调度项目"}, 201, &proj)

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
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows/import", map[string]any{"name": "定时销量", "definition": definition}, 201, &wf)
	var pubVer struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/publish", nil, 201, &pubVer)

	resp := c.do("POST", "/api/v1/projects/"+proj.ID+"/schedules", map[string]any{
		"name": "坏表达式", "workflow_id": wf.ID, "cron_expr": "not-a-cron", "timezone": "Asia/Shanghai",
	}, nil)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(b), "Cron") {
		t.Fatalf("invalid cron: %d %s", resp.StatusCode, b)
	}

	var sch struct {
		ID        string     `json:"id"`
		NextRunAt *time.Time `json:"next_run_at"`
		Timezone  string     `json:"timezone"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/schedules", map[string]any{
		"name": "每分钟销量", "workflow_id": wf.ID, "cron_expr": "* * * * *", "timezone": "Asia/Shanghai",
		"misfire_policy": "skip", "overlap_policy": "skip", "concurrency_limit": 1,
	}, 201, &sch)
	if sch.Timezone != "Asia/Shanghai" || sch.NextRunAt == nil {
		t.Fatalf("schedule should have next_run_at in Asia/Shanghai: %+v", sch)
	}

	srv.Tick(ctx, sch.NextRunAt.Add(-time.Second))
	var runs struct {
		Items []struct {
			ID     string  `json:"id"`
			Status string  `json:"status"`
			Error  *string `json:"error"`
		} `json:"items"`
	}
	c.json("GET", "/api/v1/workflows/"+wf.ID+"/runs", nil, 200, &runs)
	if len(runs.Items) != 0 {
		t.Fatalf("should not fire before due, got %d runs", len(runs.Items))
	}

	due := sch.NextRunAt.Add(time.Second)
	srv.Tick(ctx, due)
	c.json("GET", "/api/v1/workflows/"+wf.ID+"/runs", nil, 200, &runs)
	if len(runs.Items) != 1 {
		t.Fatalf("expected one scheduled run, got %d", len(runs.Items))
	}
	first := runs.Items[0].ID
	srv.Tick(ctx, due)
	c.json("GET", "/api/v1/workflows/"+wf.ID+"/runs", nil, 200, &runs)
	if len(runs.Items) != 1 || runs.Items[0].ID != first {
		t.Fatalf("duplicate slot must not create another run: %+v", runs.Items)
	}
	waitRun(t, c, first, "succeeded")

	// Simulate an in-flight run with a live lease, then fire the next slot — overlap must skip.
	blocker := &store.Run{
		ID: uuid.NewString(), WorkflowID: wf.ID, WorkflowVersionID: pubVer.ID,
		ProjectID: proj.ID, Status: "running", CreatedAt: time.Now(),
	}
	if err := st.CreateRun(ctx, blocker); err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRun(ctx, blocker.ID, map[string]any{
		"started_at": time.Now(), "lease_owner": "test", "lease_until": time.Now().Add(time.Hour),
	})
	c.json("GET", "/api/v1/workflows/"+wf.ID+"/runs", nil, 200, &runs)
	before := len(runs.Items)
	got, err := st.Schedule(ctx, sch.ID)
	if err != nil || got.NextRunAt == nil {
		t.Fatalf("next_run_at after first fire: %v %+v", err, got)
	}
	srv.Tick(ctx, got.NextRunAt.Add(time.Second))
	c.json("GET", "/api/v1/workflows/"+wf.ID+"/runs", nil, 200, &runs)
	if len(runs.Items) != before {
		t.Fatalf("overlap skip should not add a run, before=%d after=%d", before, len(runs.Items))
	}
	got, _ = st.Schedule(ctx, sch.ID)
	if got.LastSkipReason == nil || !strings.Contains(*got.LastSkipReason, "重叠") {
		t.Fatalf("expected overlap skip reason, got %v", got.LastSkipReason)
	}

	c.json("POST", "/api/v1/runs/"+blocker.ID+"/cancel", nil, 200, nil)
	var canceled struct {
		Status string `json:"status"`
	}
	c.json("GET", "/api/v1/runs/"+blocker.ID, nil, 200, &canceled)
	if canceled.Status != "canceled" {
		t.Fatalf("cancel failed: %s", canceled.Status)
	}

	c.json("GET", "/api/v1/workflows/"+wf.ID+"/runs", nil, 200, &runs)
	countBefore := len(runs.Items)
	srv.Tick(ctx, time.Now().Add(3*time.Hour))
	c.json("GET", "/api/v1/workflows/"+wf.ID+"/runs", nil, 200, &runs)
	if len(runs.Items) > countBefore {
		t.Fatalf("misfire=skip must not backfill missed hours, before=%d after=%d", countBefore, len(runs.Items))
	}

	// Expired lease is marked failed and does not start a new engine run / replay sinks.
	stale := &store.Run{
		ID: uuid.NewString(), WorkflowID: wf.ID, WorkflowVersionID: pubVer.ID,
		ProjectID: proj.ID, Status: "running", CreatedAt: time.Now(),
	}
	if err := st.CreateRun(ctx, stale); err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRun(ctx, stale.ID, map[string]any{
		"started_at": time.Now().Add(-time.Minute), "lease_owner": "dead", "lease_until": time.Now().Add(-time.Minute),
	})
	if n := srv.RecoverExpiredLeases(ctx, time.Now()); n < 1 {
		t.Fatalf("expected to recover at least one stale lease, got %d", n)
	}
	var staleRun struct {
		ID     string  `json:"id"`
		Status string  `json:"status"`
		Error  *string `json:"error"`
	}
	c.json("GET", "/api/v1/runs/"+stale.ID, nil, 200, &staleRun)
	if staleRun.Status != "failed" {
		t.Fatalf("expired lease should be failed, got %s", staleRun.Status)
	}
	if staleRun.Error == nil || !strings.Contains(*staleRun.Error, "未自动重放 Sink") {
		t.Fatalf("stale run error should mention no sink replay: %v", staleRun.Error)
	}

	var ds struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/datasets", map[string]any{"name": "发布触发", "type": "etl.published", "resource_spec": map[string]any{}}, 201, &ds)
	c.json("POST", "/api/v1/projects/"+proj.ID+"/schedules", map[string]any{
		"name": "依赖发布", "workflow_id": wf.ID, "cron_expr": "0 8 * * *", "timezone": "Asia/Shanghai",
		"dependencies": []map[string]string{{"depends_on_type": "dataset", "depends_on_id": ds.ID}},
	}, 201, nil)

	var schA struct {
		ID string `json:"id"`
	}
	var schB struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/schedules", map[string]any{
		"name": "A", "workflow_id": wf.ID, "cron_expr": "0 9 * * *", "timezone": "Asia/Shanghai",
	}, 201, &schA)
	c.json("POST", "/api/v1/projects/"+proj.ID+"/schedules", map[string]any{
		"name": "B", "workflow_id": wf.ID, "cron_expr": "0 10 * * *", "timezone": "Asia/Shanghai",
		"dependencies": []map[string]string{{"depends_on_type": "schedule", "depends_on_id": schA.ID}},
	}, 201, &schB)
	resp = c.do("PATCH", "/api/v1/schedules/"+schA.ID, map[string]any{
		"dependencies": []map[string]string{{"depends_on_type": "schedule", "depends_on_id": schB.ID}},
	}, nil)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(b), "循环依赖") {
		t.Fatalf("cycle should be rejected: %d %s", resp.StatusCode, b)
	}

	c.json("GET", "/api/v1/workflows/"+wf.ID+"/runs", nil, 200, &runs)
	beforeDep := len(runs.Items)
	c.json("POST", "/api/v1/datasets/"+ds.ID+"/publish", map[string]any{"run_id": first, "node_id": "output", "port": "out"}, 201, nil)
	c.json("GET", "/api/v1/workflows/"+wf.ID+"/runs", nil, 200, &runs)
	if len(runs.Items) != beforeDep+1 {
		t.Fatalf("dataset publish should trigger dependent schedule once, before=%d after=%d", beforeDep, len(runs.Items))
	}
}
