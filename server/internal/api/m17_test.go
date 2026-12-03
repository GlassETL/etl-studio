package api_test

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"
)

func TestMetadataBackupRestoreAndHealthHeaders(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	c := &client{t: t, base: hs.URL}
	c.login("alice", "alice-pass")
	var proj struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	c.json("POST", "/api/v1/projects", map[string]string{"name": "备份恢复项目"}, 201, &proj)

	dumpBin := "/opt/mysql/bin/mysqldump"
	mysqlBin := "/opt/mysql/bin/mysql"
	if _, err := os.Stat(dumpBin); err != nil {
		t.Fatalf("需要 mysqldump 做真实备份验收：%v", err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "meta.sql")
	dump := exec.Command(dumpBin, "--host=127.0.0.1", "--port=13306", "--user=studio", "--password=studio-dev-only",
		"--single-transaction", "--no-tablespaces", "--default-character-set=utf8mb4", "etl_studio_test")
	out, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	dump.Stdout = out
	dump.Stderr = os.Stderr
	if err := dump.Run(); err != nil {
		out.Close()
		t.Fatalf("mysqldump failed: %v", err)
	}
	out.Close()
	st2, err := os.Stat(file)
	if err != nil || st2.Size() < 100 {
		t.Fatalf("dump too small: %v", st2)
	}

	if _, err := st.DB.Exec(`DELETE FROM project_members WHERE project_id=?`, proj.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`DELETE FROM projects WHERE id=?`, proj.ID); err != nil {
		t.Fatal(err)
	}
	resp := c.do("GET", "/api/v1/projects/"+proj.ID+"/datasets", nil, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusNotFound {
		t.Fatalf("after delete expected missing project, got %d", resp.StatusCode)
	}

	rest := exec.Command(mysqlBin, "--host=127.0.0.1", "--port=13306", "--user=studio", "--password=studio-dev-only",
		"--default-character-set=utf8mb4", "etl_studio_test")
	in, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	rest.Stdin = in
	rest.Stderr = os.Stderr
	if err := rest.Run(); err != nil {
		in.Close()
		t.Fatalf("mysql restore failed: %v", err)
	}
	in.Close()

	var list struct {
		Items []struct {
			ID, Name string
		} `json:"items"`
	}
	c.json("GET", "/api/v1/projects", nil, 200, &list)
	found := false
	for _, it := range list.Items {
		if it.ID == proj.ID && it.Name == "备份恢复项目" {
			found = true
		}
	}
	if !found {
		t.Fatalf("project should be restored, got %+v", list.Items)
	}

	req, _ := http.NewRequest(http.MethodGet, hs.URL+"/api/v1/health", nil)
	hresp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer hresp.Body.Close()
	if hresp.Header.Get("X-Content-Type-Options") != "nosniff" || hresp.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers: %v", hresp.Header)
	}
	var health struct {
		Status  string `json:"status"`
		Version string `json:"version"`
		MySQL   string `json:"mysql"`
	}
	if err := json.NewDecoder(hresp.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	if health.Status != "ok" || health.MySQL != "ok" || health.Version == "" {
		t.Fatalf("health: %+v", health)
	}
}

func TestHealthLatencyUnderLoad(t *testing.T) {
	hs, _, _ := setup(t)
	const n = 80
	lat := make([]time.Duration, n)
	var wg sync.WaitGroup
	wg.Add(n)
	start := time.Now()
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			t0 := time.Now()
			resp, err := http.Get(hs.URL + "/api/v1/health")
			if err != nil {
				t.Errorf("health: %v", err)
				return
			}
			resp.Body.Close()
			if resp.StatusCode != 200 {
				t.Errorf("status %d", resp.StatusCode)
			}
			lat[i] = time.Since(t0)
		}(i)
	}
	wg.Wait()
	elapsed := time.Since(start)
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	p50 := lat[len(lat)*50/100]
	p95 := lat[len(lat)*95/100]
	t.Logf("80 concurrent /health: wall=%s p50=%s p95=%s max=%s", elapsed, p50, p95, lat[len(lat)-1])
	if p95 > 2*time.Second {
		t.Fatalf("health p95 too high: %s", p95)
	}
	report := map[string]any{
		"at":                   time.Now().Format(time.RFC3339),
		"zone":                 "Asia/Shanghai",
		"concurrent_health":    n,
		"wall_ms":              elapsed.Milliseconds(),
		"p50_ms":               p50.Milliseconds(),
		"p95_ms":               p95.Milliseconds(),
		"max_ms":               lat[len(lat)-1].Milliseconds(),
		"fault_lease_recovery": "covered by TestScheduleIdempotencyOverlapCancelLeaseAndDeps（租约过期标 failed，不重放 Sink）",
	}
	dir := "/workspace/etl-studio/docs/reports"
	_ = os.MkdirAll(dir, 0o755)
	b, _ := json.MarshalIndent(report, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "m17-perf.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}
