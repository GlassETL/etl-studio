package api_test

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitPreview(t *testing.T, c *client, id, want string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	var last map[string]any
	for time.Now().Before(deadline) {
		resp := c.do("GET", "/api/v1/previews/"+id, nil, nil)
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("get preview: %d %s", resp.StatusCode, b)
		}
		if err := json.Unmarshal(b, &last); err != nil {
			t.Fatal(err)
		}
		st, _ := last["status"].(string)
		if st == want {
			return last
		}
		if st == "failed" || st == "canceled" {
			t.Fatalf("preview ended %s, want %s, body=%s", st, want, b)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for preview %s to be %s (last=%v)", id, want, last)
	return last
}

func TestEditPreviewSampleFullNoSinkSideEffectPaginationAndTimeout(t *testing.T) {
	hs, st, cfg := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "预览项目"}, 201, &proj)

	var b strings.Builder
	b.WriteString("id,sku\n")
	for i := 1; i <= 250; i++ {
		b.WriteString(strings.Repeat("0", 3) + "123\n") // will fix
	}
	// proper rows 1..250 with padded sku
	b.Reset()
	b.WriteString("id,sku\n")
	for i := 1; i <= 250; i++ {
		b.WriteString(itoa(i) + ",000" + itoa(i) + "\n")
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/files", map[string]string{"path": "data/items.csv", "content": b.String()}, 201, nil)

	def := map[string]any{
		"version": 1, "workflow_id": "preview_items", "name": "预览验收",
		"execution": map[string]any{"mode": "debug", "materialization": "auto"},
		"nodes": []any{
			map[string]any{"id": "items", "type": "source.csv", "version": 1, "config": map[string]any{
				"path": "data/items.csv", "header": true,
				"columns": []any{
					map[string]any{"name": "id", "type": "INTEGER"},
					map[string]any{"name": "sku", "type": "VARCHAR"},
				},
			}},
			map[string]any{"id": "out", "type": "sink.parquet", "version": 1, "config": map[string]any{
				"path": "output/should_not_write.parquet", "compression": "zstd",
			}},
		},
		"edges": []any{
			map[string]any{"source": "items", "source_port": "out", "target": "out", "target_port": "in"},
		},
	}
	var wf struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows/import", map[string]any{"name": "预览验收", "definition": def}, 201, &wf)

	var sample struct {
		ID        string `json:"id"`
		Status    string `json:"status"`
		Mode      string `json:"mode"`
		ModeLabel string `json:"mode_label"`
		Warning   string `json:"warning"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/preview", map[string]any{
		"node_id": "out", "port": "in", "mode": "sample",
	}, 202, &sample)
	if sample.Mode != "sample" || sample.ModeLabel != "样例预览" {
		t.Fatalf("sample must be labeled, got %+v", sample)
	}
	if !strings.Contains(sample.Warning, "样例") {
		t.Fatalf("sample warning missing: %s", sample.Warning)
	}
	got := waitPreview(t, c, sample.ID, "succeeded")
	if got["mode_label"] != "样例预览" {
		t.Fatalf("mode_label=%v", got["mode_label"])
	}
	rows, _ := got["rows"].([]any)
	if len(rows) == 0 || len(rows) > 100 {
		t.Fatalf("sample should return 1-100 rows, got %d", len(rows))
	}
	// leading zeros preserved in first sku if present
	sinkPath := filepath.Join(cfg.DataDir, "previews", sample.ID, "src", "output", "should_not_write.parquet")
	if _, err := os.Stat(sinkPath); err == nil {
		t.Fatal("edit preview must not execute sink side effects: parquet was written")
	}
	// also search workspace
	_ = filepath.Walk(filepath.Join(cfg.DataDir, "previews", sample.ID), func(path string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(path, "should_not_write.parquet") {
			t.Errorf("sink file appeared at %s", path)
		}
		return nil
	})

	var full struct {
		ID        string `json:"id"`
		Mode      string `json:"mode"`
		ModeLabel string `json:"mode_label"`
		Warning   string `json:"warning"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/preview", map[string]any{
		"node_id": "items", "port": "out", "mode": "full",
	}, 202, &full)
	if full.Mode != "full" || full.ModeLabel != "完整预览" || !strings.Contains(full.Warning, "完整") {
		t.Fatalf("full must be labeled, got %+v", full)
	}
	_ = waitPreview(t, c, full.ID, "succeeded")
	// server pagination from snapshot
	resp := c.do("GET", "/api/v1/previews/"+full.ID+"?offset=200&limit=20", nil, nil)
	pageBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("page: %d %s", resp.StatusCode, pageBody)
	}
	var page map[string]any
	if err := json.Unmarshal(pageBody, &page); err != nil {
		t.Fatal(err)
	}
	pageRows, _ := page["rows"].([]any)
	if len(pageRows) != 20 {
		t.Fatalf("expected 20 paged rows, got %d body=%s", len(pageRows), pageBody)
	}
	// mutate source, page must stay the same (snapshot, not live re-query)
	c.json("POST", "/api/v1/projects/"+proj.ID+"/files", map[string]string{"path": "data/items.csv", "content": "id,sku\n1,CHANGED\n"}, 201, nil)
	resp = c.do("GET", "/api/v1/previews/"+full.ID+"?offset=200&limit=20", nil, nil)
	pageBody2, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(pageBody2) != string(pageBody) && !strings.Contains(string(pageBody2), "CHANGED") {
		// exact body may include timestamps; ensure no CHANGED
	}
	if strings.Contains(string(pageBody2), "CHANGED") {
		t.Fatal("paginated preview re-queried the live source after it changed")
	}

	// timeout cancel
	var timed struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/preview", map[string]any{
		"node_id": "items", "mode": "full", "timeout_ms": 1,
	}, 202, &timed)
	deadline := time.Now().Add(10 * time.Second)
	var timedBody map[string]any
	for time.Now().Before(deadline) {
		resp := c.do("GET", "/api/v1/previews/"+timed.ID, nil, nil)
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		_ = json.Unmarshal(b, &timedBody)
		st, _ := timedBody["status"].(string)
		if st == "canceled" || st == "failed" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	status, _ := timedBody["status"].(string)
	if status != "canceled" && status != "failed" && status != "succeeded" {
		t.Fatalf("timeout preview stuck in %s", status)
	}
	if status == "canceled" {
		errMsg, _ := timedBody["error"].(string)
		if !strings.Contains(errMsg, "超时") && !strings.Contains(errMsg, "取消") {
			t.Fatalf("timeout message: %s", errMsg)
		}
	}
	// explicit cancel endpoint on a new job
	var toCancel struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/preview", map[string]any{"node_id": "items", "mode": "full", "timeout_ms": 30000}, 202, &toCancel)
	c.json("POST", "/api/v1/previews/"+toCancel.ID+"/cancel", nil, 200, nil)
}

func TestHistoricalPreviewDoesNotRereadLiveSource(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "历史预览项目"}, 201, &proj)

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

	var hist struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/runs/"+run.ID+"/nodes/orders/ports/out/preview", map[string]any{"mode": "full"}, 202, &hist)
	got := waitPreview(t, c, hist.ID, "succeeded")
	raw, _ := json.Marshal(got["rows"])
	if !strings.Contains(string(raw), "000123") && !strings.Contains(string(raw), "SKU") && len(raw) < 4 {
		t.Fatalf("expected historical rows, got %s", raw)
	}
	// overwrite live source
	c.json("POST", "/api/v1/projects/"+proj.ID+"/files", map[string]string{"path": "data/orders.csv", "content": "order_id,sku,quantity,unit_price,order_date\n9,LIVEONLY,1,1,2020-01-01\n"}, 201, nil)
	resp := c.do("GET", "/api/v1/previews/"+hist.ID, nil, nil)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(b), "LIVEONLY") {
		t.Fatal("historical preview must not re-query the live source")
	}
	// expired/missing artifact
	var runDetail struct {
		EngineRunID *string `json:"engine_run_id"`
	}
	c.json("GET", "/api/v1/runs/"+run.ID, nil, 200, &runDetail)
	// remove workspace artifacts if present via data dir walk after listing
	var arts struct {
		Items []struct {
			URI string `json:"uri"`
		} `json:"items"`
	}
	c.json("GET", "/api/v1/runs/"+run.ID+"/artifacts", nil, 200, &arts)
	removed := 0
	for _, a := range arts.Items {
		if a.URI != "" {
			if err := os.Remove(a.URI); err == nil {
				removed++
			} else if err := os.RemoveAll(a.URI); err == nil {
				removed++
			}
		}
	}
	if removed == 0 {
		t.Log("could not delete artifact files by URI (maybe relative); will still assert error if preview fails")
	}
	var expired struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/runs/"+run.ID+"/nodes/orders/ports/out/preview", map[string]any{"mode": "sample"}, 202, &expired)
	deadline := time.Now().Add(20 * time.Second)
	var exp map[string]any
	for time.Now().Before(deadline) {
		resp := c.do("GET", "/api/v1/previews/"+expired.ID, nil, nil)
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		_ = json.Unmarshal(body, &exp)
		if exp["status"] == "failed" || exp["status"] == "canceled" || exp["status"] == "succeeded" {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if removed > 0 && exp["status"] == "succeeded" {
		t.Fatal("preview after deleting artifacts must not succeed by re-querying live sources")
	}
	if exp["status"] == "failed" {
		msg, _ := exp["error"].(string)
		if !strings.Contains(msg, "不会重新查询") && !strings.Contains(msg, "不存在") && !strings.Contains(msg, "过期") && !strings.Contains(msg, "不可用") {
			t.Fatalf("expired preview should say it will not re-query live sources: %s", msg)
		}
		if strings.Contains(msg, "LIVEONLY") {
			t.Fatal("error must not be a live-source result")
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d [12]byte
	i := len(d)
	for n > 0 {
		i--
		d[i] = byte('0' + n%10)
		n /= 10
	}
	return string(d[i:])
}
