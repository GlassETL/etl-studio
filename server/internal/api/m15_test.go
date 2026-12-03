package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCollabConflictCrossProjectMaskingAndAudit(t *testing.T) {
	hs, st, _ := setup(t)
	createUser(t, st, "alice", "alice-pass")
	createUser(t, st, "bob", "bob-pass")
	createUser(t, st, "carol", "carol-pass")
	createUser(t, st, "dave", "dave-pass")
	alice := &client{t: t, base: hs.URL}
	bob := &client{t: t, base: hs.URL}
	carol := &client{t: t, base: hs.URL}
	dave := &client{t: t, base: hs.URL}
	alice.login("alice", "alice-pass")
	bob.login("bob", "bob-pass")
	carol.login("carol", "carol-pass")
	dave.login("dave", "dave-pass")

	var p1 struct {
		ID string `json:"id"`
	}
	alice.json("POST", "/api/v1/projects", map[string]string{"name": "协作项目A"}, 201, &p1)
	var p2 struct {
		ID string `json:"id"`
	}
	carol.json("POST", "/api/v1/projects", map[string]string{"name": "协作项目B"}, 201, &p2)

	// Cross-project: carol cannot read alice's project.
	resp := carol.do("GET", "/api/v1/projects/"+p1.ID+"/datasets", nil, nil)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-project should be 403, got %d %s", resp.StatusCode, b)
	}

	// Viewer cannot add members; owner can add editor and viewer.
	resp = alice.do("POST", "/api/v1/projects/"+p1.ID+"/members", map[string]string{"username": "bob", "role": "editor"}, nil)
	if resp.StatusCode != http.StatusCreated {
		bb, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("add bob: %d %s", resp.StatusCode, bb)
	}
	resp.Body.Close()
	alice.json("POST", "/api/v1/projects/"+p1.ID+"/members", map[string]string{"username": "dave", "role": "viewer"}, 201, nil)

	// dave (viewer) cannot add members or prune.
	resp = dave.do("POST", "/api/v1/projects/"+p1.ID+"/members", map[string]string{"username": "carol", "role": "viewer"}, nil)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer add member should be 403, got %d %s", resp.StatusCode, b)
	}
	resp = dave.do("POST", "/api/v1/projects/"+p1.ID+"/artifacts/prune/plan", map[string]any{}, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer prune should be 403, got %d", resp.StatusCode)
	}

	var wf struct {
		ID string `json:"id"`
	}
	alice.json("POST", "/api/v1/projects/"+p1.ID+"/workflows", map[string]string{"name": "协作草稿"}, 201, &wf)
	var draft struct {
		Revision   int             `json:"revision"`
		Definition json.RawMessage `json:"definition"`
		Layout     json.RawMessage `json:"layout"`
	}
	alice.json("GET", "/api/v1/workflows/"+wf.ID+"/draft", nil, 200, &draft)
	startRev := draft.Revision

	aliceDef := json.RawMessage(`{"version":1,"name":"alice-edit","nodes":[],"edges":[]}`)
	bobDef := json.RawMessage(`{"version":1,"name":"bob-edit","nodes":[],"edges":[]}`)
	alice.json("PUT", "/api/v1/workflows/"+wf.ID+"/draft", map[string]any{
		"revision": startRev, "definition": json.RawMessage(aliceDef), "layout": map[string]any{"nodes": []any{}},
	}, 200, &draft)
	if draft.Revision != startRev+1 {
		t.Fatalf("alice save should bump revision, got %d", draft.Revision)
	}
	// Bob still has the old revision — conflict, alice content kept.
	resp = bob.do("PUT", "/api/v1/workflows/"+wf.ID+"/draft", map[string]any{
		"revision": startRev, "definition": json.RawMessage(bobDef), "layout": map[string]any{"nodes": []any{}},
	}, nil)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(b), "已被他人更新") {
		t.Fatalf("expected 409 conflict, got %d %s", resp.StatusCode, b)
	}
	var after struct {
		Revision   int             `json:"revision"`
		Definition json.RawMessage `json:"definition"`
	}
	alice.json("GET", "/api/v1/workflows/"+wf.ID+"/draft", nil, 200, &after)
	if after.Revision != startRev+1 || !strings.Contains(string(after.Definition), "alice-edit") {
		t.Fatalf("conflict must not overwrite alice draft: rev=%d def=%s", after.Revision, after.Definition)
	}

	// Viewer cannot save draft.
	resp = dave.do("PUT", "/api/v1/workflows/"+wf.ID+"/draft", map[string]any{
		"revision": after.Revision, "definition": json.RawMessage(aliceDef), "layout": map[string]any{"nodes": []any{}},
	}, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer save draft should be 403, got %d", resp.StatusCode)
	}

	// Secret must not be echoed on the connection or in the audit log.
	secret := "super-secret-pass-m15"
	var conn map[string]any
	alice.json("POST", "/api/v1/projects/"+p1.ID+"/connections", map[string]any{
		"name": "脱敏连接", "type": "mysql",
		"config": map[string]any{"host": "127.0.0.1", "port": 13306, "username": "studio", "password": secret, "database": "etl_studio"},
	}, 201, &conn)
	raw, _ := json.Marshal(conn)
	if strings.Contains(string(raw), secret) {
		t.Fatalf("connection response leaked password: %s", raw)
	}
	if conn["has_secret"] != true && conn["has_secret"] != 1 && conn["has_secret"] != float64(1) {
		// has_secret may be bool
		if hs, ok := conn["has_secret"].(bool); !ok || !hs {
			t.Fatalf("expected has_secret, got %v", conn["has_secret"])
		}
	}
	var audit struct {
		Items []map[string]any `json:"items"`
	}
	alice.json("GET", "/api/v1/projects/"+p1.ID+"/audit", nil, 200, &audit)
	ab, _ := json.Marshal(audit)
	if strings.Contains(string(ab), secret) {
		t.Fatal("audit log leaked the connection password")
	}
	seen := map[string]bool{}
	for _, it := range audit.Items {
		if a, ok := it["action"].(string); ok {
			seen[a] = true
		}
	}
	for _, want := range []string{"project.create", "member.add", "workflow.create", "workflow.draft.save", "connection.create"} {
		if !seen[want] {
			t.Fatalf("audit missing %s, got %s", want, ab)
		}
	}

	// Restore historical version into draft as a new revision, history stays intact.
	ver, err := st.CreateVersion(context.Background(), wf.ID, "published", after.Definition, json.RawMessage(`{"nodes":[]}`), true)
	if err != nil {
		t.Fatal(err)
	}
	alice.json("PUT", "/api/v1/workflows/"+wf.ID+"/draft", map[string]any{
		"revision": after.Revision, "definition": json.RawMessage(`{"version":1,"name":"later","nodes":[],"edges":[]}`), "layout": map[string]any{"nodes": []any{}},
	}, 200, &after)
	alice.json("GET", "/api/v1/workflows/"+wf.ID+"/draft", nil, 200, &after)
	var restored struct {
		Draft struct {
			Revision   int             `json:"revision"`
			Definition json.RawMessage `json:"definition"`
		} `json:"draft"`
	}
	alice.json("POST", "/api/v1/workflows/"+wf.ID+"/versions/"+ver.ID+"/restore", map[string]any{"revision": after.Revision}, 200, &restored)
	if !strings.Contains(string(restored.Draft.Definition), "alice-edit") {
		t.Fatalf("restore should copy published definition into a new draft revision: %s", restored.Draft.Definition)
	}
	var vers struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	alice.json("GET", "/api/v1/workflows/"+wf.ID+"/versions", nil, 200, &vers)
	found := false
	for _, it := range vers.Items {
		if it.ID == ver.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("restore must not delete the historical published version")
	}
}
