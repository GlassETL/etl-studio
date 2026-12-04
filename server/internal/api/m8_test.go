package api_test

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/go-sql-driver/mysql"

	"github.com/GlassETL/etl-studio/server/internal/config"
)

func TestFileCSVAndParquetSchemaPreview(t *testing.T) {
	hs, st, cfg := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")

	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "数据中心验收"}, 201, &proj)

	orders, err := os.ReadFile("/workspace/etl-engine/examples/data/orders.csv")
	if err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/files", map[string]string{
		"path": "data/orders.csv", "content": string(orders),
	}, 201, nil)

	var csvDS struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/datasets", map[string]any{
		"name": "订单 CSV", "type": "file.csv",
		"resource_spec": map[string]any{"path": "data/orders.csv"},
	}, 201, &csvDS)

	var schema struct {
		Schema struct {
			Fields []struct {
				Name string `json:"name"`
				Type string `json:"type"`
			} `json:"fields"`
		} `json:"schema"`
	}
	c.json("GET", "/api/v1/datasets/"+csvDS.ID+"/schema", nil, 200, &schema)
	names := map[string]string{}
	for _, f := range schema.Schema.Fields {
		names[f.Name] = f.Type
	}
	for _, want := range []string{"order_id", "sku", "quantity", "unit_price", "order_date"} {
		if _, ok := names[want]; !ok {
			t.Fatalf("csv schema missing %s: %+v", want, names)
		}
	}

	var pv struct {
		Rows      []map[string]any `json:"rows"`
		Truncated bool             `json:"truncated"`
		Limit     int              `json:"limit"`
		Source    string           `json:"source"`
	}
	c.json("POST", "/api/v1/datasets/"+csvDS.ID+"/preview", map[string]any{"limit": 5}, 200, &pv)
	if len(pv.Rows) == 0 {
		t.Fatal("csv preview returned no rows")
	}
	if _, ok := pv.Rows[0]["sku"]; !ok {
		t.Fatalf("preview row missing sku: %+v", pv.Rows[0])
	}
	// DECIMAL must be a lossless string, not a float and not a {Width,Scale,Value} object.
	if price, ok := pv.Rows[0]["unit_price"]; ok {
		switch price.(type) {
		case string:
		case float64:
			t.Fatalf("unit_price must not be a JSON number (precision risk): %v", price)
		case map[string]any:
			t.Fatalf("unit_price should be normalized to a decimal string, got object %v", price)
		}
	}

	// Build a real parquet via the engine, then upload and preview it.
	parquet := buildOrdersParquet(t, cfg.EngineBin)
	b, err := os.ReadFile(parquet)
	if err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/files", map[string]any{
		"path": "data/orders.parquet", "content": base64.StdEncoding.EncodeToString(b), "encoding": "base64",
	}, 201, nil)

	var pqDS struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/datasets", map[string]any{
		"name": "订单 Parquet", "type": "file.parquet",
		"resource_spec": map[string]any{"path": "data/orders.parquet"},
	}, 201, &pqDS)
	c.json("GET", "/api/v1/datasets/"+pqDS.ID+"/schema", nil, 200, &schema)
	if len(schema.Schema.Fields) == 0 {
		t.Fatal("parquet schema empty")
	}
	c.json("POST", "/api/v1/datasets/"+pqDS.ID+"/preview", map[string]any{"limit": 5}, 200, &pv)
	if len(pv.Rows) == 0 {
		t.Fatal("parquet preview returned no rows")
	}
}

func buildOrdersParquet(t *testing.T, engine string) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "data")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	in, err := os.ReadFile("/workspace/etl-engine/examples/data/orders.csv")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "orders.csv"), in, 0o644); err != nil {
		t.Fatal(err)
	}
	wf := `{
		"version": 1, "workflow_id": "m8_parquet", "name": "to parquet",
		"resources": {"threads": 1, "memory_limit": "1GB", "max_temp_directory_size": "4GB", "timeout_seconds": 120},
		"execution": {"mode": "debug", "materialization": "auto"},
		"retention": {"success": {"keep_runs": 1, "keep_results": "all_completed"}, "failure": {"keep_runs": 1, "keep_results": "all_completed"}, "canceled": {"keep_runs": 1, "keep_results": "all_completed"}, "storage": {"type": "local", "format": "parquet", "compression": "zstd"}, "preview": {"enabled": true, "max_rows": 100}, "protect_pinned": true, "protect_referenced": true},
		"parameters": {},
		"nodes": [
			{"id": "orders", "type": "source.csv", "version": 1, "config": {"path": "data/orders.csv", "header": true}},
			{"id": "out", "type": "sink.parquet", "version": 1, "config": {"path": "output/orders.parquet", "compression": "zstd"}}
		],
		"edges": [{"source": "orders", "source_port": "out", "target": "out", "target_port": "in"}]
	}`
	wfp := filepath.Join(dir, "workflow.json")
	if err := os.WriteFile(wfp, []byte(wf), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(engine, "run", wfp, "--workspace", filepath.Join(dir, "ws"), "--allowed-dir", dir)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("engine run for parquet: %v\n%s", err, out)
	}
	p := filepath.Join(dir, "output", "orders.parquet")
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("parquet not written: %v\n%s", err, out)
	}
	return p
}

func TestConnectionSecretsNotReturnedAndMySQLPreview(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "连接验收"}, 201, &proj)

	var conn struct {
		ID        string         `json:"id"`
		Config    map[string]any `json:"config"`
		HasSecret bool           `json:"has_secret"`
		Type      string         `json:"type"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/connections", map[string]any{
		"name": "本机 MySQL", "type": "mysql",
		"host": "127.0.0.1", "port": 13306, "username": "studio",
		"password": "studio-dev-only", "database": "etl_studio_test",
	}, 201, &conn)
	if conn.ID == "" || !conn.HasSecret {
		t.Fatalf("connection: %+v", conn)
	}
	raw, _ := json.Marshal(conn)
	if strings.Contains(string(raw), "studio-dev-only") {
		t.Fatalf("password leaked in create response: %s", raw)
	}
	if _, ok := conn.Config["password"]; ok {
		t.Fatal("password field must be stripped from config")
	}

	c.json("GET", "/api/v1/connections/"+conn.ID, nil, 200, &conn)
	raw, _ = json.Marshal(conn)
	if strings.Contains(string(raw), "studio-dev-only") {
		t.Fatalf("password leaked in get: %s", raw)
	}

	var testRes struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	c.json("POST", "/api/v1/connections/"+conn.ID+"/test", nil, 200, &testRes)
	if !testRes.OK {
		t.Fatalf("mysql test should succeed against local Studio MySQL: %s", testRes.Message)
	}

	// Seed a table for preview.
	dsn := config.TestDSN()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, _ = db.Exec(`DROP TABLE IF EXISTS m8_orders`)
	if _, err := db.Exec(`CREATE TABLE m8_orders (order_id INT, sku VARCHAR(32), amount DECIMAL(18,4), PRIMARY KEY (order_id))`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m8_orders (order_id, sku, amount) VALUES (1,'A',10.5000),(2,'B',3.2500)`); err != nil {
		t.Fatal(err)
	}

	var res struct {
		Items []struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		} `json:"items"`
	}
	c.json("GET", "/api/v1/connections/"+conn.ID+"/resources", nil, 200, &res)
	found := false
	for _, it := range res.Items {
		if it.Name == "m8_orders" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected m8_orders in resources, got %+v", res.Items)
	}

	var ds struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/datasets", map[string]any{
		"name": "MySQL 订单", "type": "mysql.table", "connection_id": conn.ID,
		"resource_spec": map[string]any{"table": "m8_orders", "database": "etl_studio_test"},
	}, 201, &ds)
	var pv struct {
		Rows   []map[string]any `json:"rows"`
		Schema struct {
			Fields []struct {
				Name string `json:"name"`
			} `json:"fields"`
		} `json:"schema"`
		Source string `json:"source"`
	}
	c.json("POST", "/api/v1/datasets/"+ds.ID+"/preview", map[string]any{"limit": 10}, 200, &pv)
	if len(pv.Rows) != 2 {
		t.Fatalf("mysql preview rows=%d", len(pv.Rows))
	}
	if pv.Source != "live_source" {
		t.Fatalf("source=%s", pv.Source)
	}

	// Mongo / Feishu without credentials: honest failure, never ok=true.
	var mongo struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/connections", map[string]any{
		"name": "未配置的 Mongo", "type": "mongodb",
		"host": "127.0.0.1", "port": 1, "database": "etl",
	}, 201, &mongo)
	c.json("POST", "/api/v1/connections/"+mongo.ID+"/test", nil, 200, &testRes)
	if testRes.OK {
		t.Fatal("mongo test must not report success without a real server/credentials")
	}
	if testRes.Message == "" {
		t.Fatal("failure message should be present")
	}

	var feishu struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/connections", map[string]any{
		"name": "未配置的飞书", "type": "feishu",
		"app_id": "cli_dummy", "app_secret": "not-a-real-secret",
	}, 201, &feishu)
	var feishuGet struct {
		Config    map[string]any `json:"config"`
		HasSecret bool           `json:"has_secret"`
	}
	c.json("GET", "/api/v1/connections/"+feishu.ID, nil, 200, &feishuGet)
	if _, ok := feishuGet.Config["app_secret"]; ok {
		t.Fatal("app_secret must not be returned")
	}
	if !feishuGet.HasSecret {
		t.Fatal("has_secret should be true")
	}
	c.json("POST", "/api/v1/connections/"+feishu.ID+"/test", nil, 200, &testRes)
	if testRes.OK {
		t.Fatal("feishu test must not report success with dummy credentials")
	}

	var mongoDS struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/datasets", map[string]any{
		"name": "Mongo 集合", "type": "mongodb.collection", "connection_id": mongo.ID,
		"resource_spec": map[string]any{"collection": "orders"},
	}, 201, &mongoDS)
	resp := c.do("POST", "/api/v1/datasets/"+mongoDS.ID+"/preview", map[string]any{"limit": 5}, nil)
	defer resp.Body.Close()
	if resp.StatusCode == 200 {
		t.Fatal("mongo preview must not return HTTP 200 success when integration is unverified")
	}
}

func TestConnectionTypesCatalog(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	var out struct {
		Items []struct {
			Type    string `json:"type"`
			TitleZH string `json:"title_zh"`
		} `json:"items"`
	}
	c.json("GET", "/api/v1/connection-types", nil, 200, &out)
	got := map[string]string{}
	for _, it := range out.Items {
		got[it.Type] = it.TitleZH
	}
	for _, typ := range []string{"mysql", "mongodb", "feishu", "clickhouse", "s3"} {
		if got[typ] == "" {
			t.Fatalf("missing type %s", typ)
		}
	}
	var ds struct {
		Items []struct {
			Type string `json:"type"`
		} `json:"items"`
	}
	c.json("GET", "/api/v1/dataset-types", nil, 200, &ds)
	if len(ds.Items) < 8 {
		t.Fatalf("expected default dataset types, got %d", len(ds.Items))
	}
}
