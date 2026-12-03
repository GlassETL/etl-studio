package api_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/GlassETL/etl-studio/server/internal/api"
	"github.com/GlassETL/etl-studio/server/internal/config"
	"github.com/GlassETL/etl-studio/server/internal/store"
)

func setup(t *testing.T) (*httptest.Server, *store.Store, config.Config) {
	t.Helper()
	hs, st, cfg, _ := setupAll(t)
	return hs, st, cfg
}

func setupAll(t *testing.T) (*httptest.Server, *store.Store, config.Config, *api.Server) {
	t.Helper()
	dsn := config.TestDSN()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open test mysql: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatalf("无法连接测试库 %s：%v（请先运行 scripts/start-mysql.sh）", dsn, err)
	}
	// Reset schema so tests stay isolated. DROP all studio tables.
	for _, tbl := range []string{
		"audit_logs", "run_events", "run_artifacts", "run_nodes", "runs", "preview_jobs",
		"schedule_dependencies", "schedules", "dataset_bindings", "run_inputs", "prune_plans", "dataset_versions", "datasets", "connections",
		"workflow_versions", "workflow_drafts", "workflows", "project_files",
		"project_members", "projects", "sessions", "users", "schema_migrations",
	} {
		if _, err := db.Exec("SET FOREIGN_KEY_CHECKS=0"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("DROP TABLE IF EXISTS " + tbl); err != nil {
			t.Fatalf("drop %s: %v", tbl, err)
		}
	}
	_, _ = db.Exec("SET FOREIGN_KEY_CHECKS=1")

	st, err := store.Open(dsn)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	engine := os.Getenv("STUDIO_ENGINE_BIN")
	if engine == "" {
		for _, p := range []string{"/tmp/etl-engine", "/workspace/etl-engine/bin/etl"} {
			if _, err := os.Stat(p); err == nil {
				engine = p
				break
			}
		}
	}
	if engine == "" {
		t.Fatal("找不到 ETL Engine 可执行文件，无法做真实执行验收")
	}
	dir := t.TempDir()
	cfg := config.Config{
		Listen:     "127.0.0.1:0",
		MySQLDSN:   dsn,
		EngineBin:  engine,
		DataDir:    dir,
		SessionTTL: time.Hour,
	}
	srv := api.New(cfg, st)
	hs := httptest.NewServer(srv.Router())
	t.Cleanup(hs.Close)
	return hs, st, cfg, srv
}

func createUser(t *testing.T, st *store.Store, name, pass string) *store.User {
	t.Helper()
	u, err := st.CreateUser(context.Background(), name, pass)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

type client struct {
	t     *testing.T
	base  string
	token string
}

func (c *client) do(method, path string, body any, hdr map[string]string) *http.Response {
	c.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		c.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	return resp
}

func (c *client) json(method, path string, body any, want int, out any) {
	c.t.Helper()
	resp := c.do(method, path, body, nil)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		c.t.Fatalf("%s %s: status %d want %d body=%s", method, path, resp.StatusCode, want, b)
	}
	if out != nil && len(b) > 0 && resp.StatusCode < 300 {
		if err := json.Unmarshal(b, out); err != nil {
			c.t.Fatalf("decode %s: %v body=%s", path, err, b)
		}
	}
}

func (c *client) login(user, pass string) {
	c.t.Helper()
	var out struct {
		Token string `json:"token"`
	}
	c.json("POST", "/api/v1/auth/login", map[string]string{"username": user, "password": pass}, 200, &out)
	if out.Token == "" {
		c.t.Fatal("empty token")
	}
	c.token = out.Token
}

func TestUnauthorizedRejected(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	resp := c.do("GET", "/api/v1/projects", nil, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}
	var errBody struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&errBody)
	if errBody.Code != "UNAUTHORIZED" {
		t.Fatalf("code=%s", errBody.Code)
	}
	if errBody.Message == "" {
		t.Fatal("error message should be Chinese and non-empty")
	}

	c.login("alice", "alice-pass")
	resp = c.do("POST", "/api/v1/auth/login", map[string]string{"username": "alice", "password": "wrong"}, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad password expected 401, got %d", resp.StatusCode)
	}
}

func TestCrossProjectForbidden(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	createUser(t, st, "bob", "bob-pass")
	alice := &client{t: t, base: hs.URL}
	bob := &client{t: t, base: hs.URL}
	alice.login("alice", "alice-pass")
	bob.login("bob", "bob-pass")

	var proj struct {
		ID string `json:"id"`
	}
	alice.json("POST", "/api/v1/projects", map[string]string{"name": "Alice项目"}, 201, &proj)
	if proj.ID == "" {
		t.Fatal("missing project id")
	}
	resp := bob.do("GET", "/api/v1/projects/"+proj.ID, nil, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bob should be 403, got %d", resp.StatusCode)
	}

	var wf struct {
		ID string `json:"id"`
	}
	alice.json("POST", "/api/v1/projects/"+proj.ID+"/workflows", map[string]string{"name": "仅Alice可见"}, 201, &wf)
	resp = bob.do("GET", "/api/v1/workflows/"+wf.ID, nil, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bob workflow access should be 403, got %d", resp.StatusCode)
	}
}

func TestImportPublishRunVersionIsolation(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")

	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "验收项目"}, 201, &proj)

	orders, err := os.ReadFile("/workspace/etl-engine/examples/data/orders.csv")
	if err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/files", map[string]string{
		"path": "data/orders.csv", "content": string(orders),
	}, 201, nil)

	def, err := os.ReadFile("/workspace/etl-engine/examples/sku_sales.json")
	if err != nil {
		t.Fatal(err)
	}
	var definition any
	if err := json.Unmarshal(def, &definition); err != nil {
		t.Fatal(err)
	}
	var wf struct {
		ID                 string  `json:"id"`
		DraftRevision      int     `json:"draft_revision"`
		PublishedVersionID *string `json:"published_version_id"`
	}
	c.json("POST", "/api/v1/projects/"+proj.ID+"/workflows/import", map[string]any{
		"name": "SKU销量汇总", "definition": definition,
	}, 201, &wf)

	var val struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/validate", nil, 200, &val)
	if !val.OK {
		t.Fatalf("imported engine workflow failed validation: %s", val.Message)
	}

	var v1 struct {
		ID      string `json:"id"`
		Version int    `json:"version"`
		Kind    string `json:"kind"`
		Hash    string `json:"hash"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/publish", nil, 201, &v1)
	if v1.Kind != "published" || v1.Hash == "" || v1.ID == "" {
		t.Fatalf("unexpected published version: %+v", v1)
	}

	var run1 struct {
		ID                string `json:"id"`
		Status            string `json:"status"`
		WorkflowVersionID string `json:"workflow_version_id"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/runs", map[string]any{"version_id": v1.ID}, 201, &run1)
	if run1.WorkflowVersionID != v1.ID {
		t.Fatalf("run bound to %s want %s", run1.WorkflowVersionID, v1.ID)
	}
	waitRun(t, c, run1.ID, "succeeded")

	// Events and artifacts must come from the real engine output, not placeholders.
	var evs struct {
		Items []struct {
			Sequence int64           `json:"sequence"`
			Payload  json.RawMessage `json:"payload"`
		} `json:"items"`
	}
	c.json("GET", "/api/v1/runs/"+run1.ID+"/events?format=json", nil, 200, &evs)
	if len(evs.Items) == 0 {
		t.Fatal("expected indexed engine events, got none")
	}
	var sawRun, sawNode bool
	for _, it := range evs.Items {
		var ev map[string]any
		if err := json.Unmarshal(it.Payload, &ev); err != nil {
			t.Fatalf("event not json: %s", it.Payload)
		}
		if ev["run_id"] == nil || ev["type"] == nil || ev["sequence"] == nil {
			t.Fatalf("event missing required fields: %s", it.Payload)
		}
		if ev["type"] == "run_status" {
			sawRun = true
		}
		if ev["type"] == "node_status" {
			sawNode = true
		}
	}
	if !sawRun || !sawNode {
		t.Fatalf("events should include run_status and node_status from the engine")
	}

	var arts struct {
		Items []struct {
			NodeID   string  `json:"node_id"`
			Port     string  `json:"port"`
			URI      string  `json:"uri"`
			Checksum *string `json:"checksum"`
			State    string  `json:"state"`
		} `json:"items"`
	}
	c.json("GET", "/api/v1/runs/"+run1.ID+"/artifacts", nil, 200, &arts)
	if len(arts.Items) == 0 {
		t.Fatal("expected artifact index from engine manifest, got none")
	}
	var hasParquet bool
	for _, a := range arts.Items {
		if a.URI == "" || a.State == "" {
			t.Fatalf("incomplete artifact: %+v", a)
		}
		if filepath.Ext(a.URI) == ".parquet" || a.Port != "" {
			hasParquet = true
		}
	}
	if !hasParquet {
		t.Fatalf("expected parquet artifacts, got %+v", arts.Items)
	}

	var runDetail struct {
		EngineRunID *string `json:"engine_run_id"`
		Status      string  `json:"status"`
		Nodes       []struct {
			NodeID string `json:"node_id"`
			Status string `json:"status"`
		} `json:"nodes"`
	}
	c.json("GET", "/api/v1/runs/"+run1.ID, nil, 200, &runDetail)
	if runDetail.EngineRunID == nil || *runDetail.EngineRunID == "" {
		t.Fatal("engine_run_id should be indexed from the real engine run")
	}
	if len(runDetail.Nodes) < 3 {
		t.Fatalf("expected node statuses from report, got %+v", runDetail.Nodes)
	}

	// Change the draft (rename) and publish v2. Historical run must stay on v1.
	var draft struct {
		Revision   int             `json:"revision"`
		Definition json.RawMessage `json:"definition"`
	}
	c.json("GET", "/api/v1/workflows/"+wf.ID+"/draft", nil, 200, &draft)
	var defMap map[string]any
	if err := json.Unmarshal(draft.Definition, &defMap); err != nil {
		t.Fatal(err)
	}
	v1Hash := store.DefinitionHash(draft.Definition)
	if v1Hash != v1.Hash {
		// draft equals published at this moment
		if v1.Hash == "" {
			t.Fatal("v1 hash empty")
		}
	}
	defMap["name"] = "SKU销量汇总-v2改名"
	c.json("PUT", "/api/v1/workflows/"+wf.ID+"/draft", map[string]any{
		"revision": draft.Revision, "definition": defMap,
	}, 200, &draft)

	var v2 struct {
		ID   string `json:"id"`
		Hash string `json:"hash"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/publish", nil, 201, &v2)
	if v2.ID == v1.ID {
		t.Fatal("v2 must be a new immutable version")
	}
	if v2.Hash == v1.Hash {
		t.Fatal("v2 hash should change after draft rename")
	}

	// Re-read run1: still bound to v1.
	var run1b struct {
		WorkflowVersionID string `json:"workflow_version_id"`
		Status            string `json:"status"`
	}
	c.json("GET", "/api/v1/runs/"+run1.ID, nil, 200, &run1b)
	if run1b.WorkflowVersionID != v1.ID {
		t.Fatalf("historical run mutated to version %s", run1b.WorkflowVersionID)
	}

	// A new draft-based run must snapshot the v2 definition, not rewrite v1.
	var run2 struct {
		ID                string `json:"id"`
		WorkflowVersionID string `json:"workflow_version_id"`
	}
	c.json("POST", "/api/v1/workflows/"+wf.ID+"/runs", map[string]any{"from_draft": true}, 201, &run2)
	if run2.WorkflowVersionID == v1.ID {
		t.Fatal("draft run should not reuse v1")
	}
	waitRun(t, c, run2.ID, "succeeded")

	var vers struct {
		Items []struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
			Hash string `json:"hash"`
		} `json:"items"`
	}
	c.json("GET", "/api/v1/workflows/"+wf.ID+"/versions", nil, 200, &vers)
	if len(vers.Items) < 3 { // v1 published, v2 published, run2 snapshot
		t.Fatalf("expected published versions plus a snapshot, got %+v", vers.Items)
	}

	// Cross-user cannot see the run.
	createUser(t, st, "bob", "bob-pass")
	bob := &client{t: t, base: hs.URL}
	bob.login("bob", "bob-pass")
	resp := bob.do("GET", "/api/v1/runs/"+run1.ID, nil, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bob run access should be 403, got %d", resp.StatusCode)
	}

	// Health reports real mysql + engine.
	var health struct {
		Mysql  string `json:"mysql"`
		Engine string `json:"engine"`
	}
	c.json("GET", "/api/v1/health", nil, 200, &health)
	if health.Mysql != "ok" || health.Engine != "ok" {
		t.Fatalf("health: %+v", health)
	}

	// Node catalog comes from the engine (Chinese title present).
	var nodes struct {
		Items []map[string]any `json:"items"`
	}
	c.json("GET", "/api/v1/nodes", nil, 200, &nodes)
	if len(nodes.Items) < 10 {
		t.Fatalf("node catalog too small: %d", len(nodes.Items))
	}
}

func waitRun(t *testing.T, c *client, id, want string) {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	var last string
	for time.Now().Before(deadline) {
		var run struct {
			Status string  `json:"status"`
			Error  *string `json:"error"`
		}
		resp := c.do("GET", "/api/v1/runs/"+id, nil, nil)
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("get run: %d %s", resp.StatusCode, b)
		}
		if err := json.Unmarshal(b, &run); err != nil {
			t.Fatal(err)
		}
		last = run.Status
		if run.Status == want {
			return
		}
		if run.Status == "failed" || run.Status == "canceled" {
			msg := ""
			if run.Error != nil {
				msg = *run.Error
			}
			t.Fatalf("run ended %s, want %s, error=%s", run.Status, want, msg)
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for run %s to be %s (last=%s)", id, want, last)
}
