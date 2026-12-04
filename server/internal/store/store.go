package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type Store struct {
	DB *sql.DB
}

func Open(dsn string) (*Store, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("连接 MySQL 失败：%w", err)
	}
	if err := Migrate(db); err != nil {
		return nil, err
	}
	return &Store{DB: db}, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.DB.PingContext(ctx) }

// --- users / sessions ---

type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

func (s *Store) EnsureUser(ctx context.Context, username, password string) (*User, error) {
	if existing, err := s.UserByName(ctx, username); err == nil {
		if err := s.SetPassword(ctx, existing.ID, password); err != nil {
			return nil, err
		}
		return existing, nil
	}
	return s.CreateUser(ctx, username, password)
}

func (s *Store) SetPassword(ctx context.Context, userID, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE users SET password_hash=? WHERE id=?`, string(hash), userID)
	return err
}

func (s *Store) CreateUser(ctx context.Context, username, password string) (*User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		return nil, err
	}
	u := &User{ID: uuid.NewString(), Username: username, PasswordHash: string(hash), CreatedAt: time.Now()}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO users (id, username, password_hash, created_at) VALUES (?,?,?,?)`,
		u.ID, u.Username, u.PasswordHash, u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Store) UserByName(ctx context.Context, username string) (*User, error) {
	var u User
	err := s.DB.QueryRowContext(ctx, `SELECT id, username, password_hash, created_at FROM users WHERE username=?`, username).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) UserByID(ctx context.Context, id string) (*User, error) {
	var u User
	err := s.DB.QueryRowContext(ctx, `SELECT id, username, password_hash, created_at FROM users WHERE id=?`, id).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func CheckPassword(user *User, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) == nil
}

func randomToken() (string, string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", "", err
	}
	token := hex.EncodeToString(b[:])
	sum := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(sum[:]), nil
}

func TokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateSession(ctx context.Context, userID string, ttl time.Duration) (token string, expires time.Time, err error) {
	token, hash, err := randomToken()
	if err != nil {
		return "", time.Time{}, err
	}
	expires = time.Now().Add(ttl)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?,?,?,?)`,
		hash, userID, expires, time.Now())
	return token, expires, err
}

func (s *Store) UserByToken(ctx context.Context, token string) (*User, error) {
	if token == "" {
		return nil, sql.ErrNoRows
	}
	var userID string
	var expires time.Time
	err := s.DB.QueryRowContext(ctx, `SELECT user_id, expires_at FROM sessions WHERE token_hash=?`, TokenHash(token)).
		Scan(&userID, &expires)
	if err != nil {
		return nil, err
	}
	if time.Now().After(expires) {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, TokenHash(token))
		return nil, sql.ErrNoRows
	}
	return s.UserByID(ctx, userID)
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, TokenHash(token))
	return err
}

// --- projects ---

type Project struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	OwnerID   string    `json:"owner_id"`
	Role      string    `json:"role,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) CreateProject(ctx context.Context, name, ownerID string) (*Project, error) {
	p := &Project{ID: uuid.NewString(), Name: name, OwnerID: ownerID, Role: "owner", CreatedAt: time.Now()}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO projects (id, name, owner_id, created_at) VALUES (?,?,?,?)`,
		p.ID, p.Name, p.OwnerID, p.CreatedAt); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO project_members (project_id, user_id, role, created_at) VALUES (?,?,?,?)`,
		p.ID, ownerID, "owner", p.CreatedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Store) ListProjects(ctx context.Context, userID string) ([]Project, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT p.id, p.name, p.owner_id, m.role, p.created_at
		FROM projects p
		JOIN project_members m ON m.project_id=p.id
		WHERE m.user_id=?
		ORDER BY p.created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.OwnerID, &p.Role, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if out == nil {
		out = []Project{}
	}
	return out, rows.Err()
}

func (s *Store) Project(ctx context.Context, id string) (*Project, error) {
	var p Project
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, owner_id, created_at FROM projects WHERE id=?`, id).
		Scan(&p.ID, &p.Name, &p.OwnerID, &p.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) Membership(ctx context.Context, projectID, userID string) (role string, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT role FROM project_members WHERE project_id=? AND user_id=?`, projectID, userID).Scan(&role)
	return role, err
}

func CanRead(role string) bool {
	switch role {
	case "owner", "admin", "editor", "viewer":
		return true
	default:
		return false
	}
}

func CanWrite(role string) bool {
	switch role {
	case "owner", "admin", "editor":
		return true
	default:
		return false
	}
}

func CanAdmin(role string) bool {
	return role == "owner" || role == "admin"
}

func (s *Store) Audit(ctx context.Context, actorID, projectID, action, resourceID, result, requestID string) {
	_, _ = s.DB.ExecContext(ctx, `INSERT INTO audit_logs (actor_id, project_id, action, resource_id, result, request_id, created_at) VALUES (?,?,?,?,?,?,?)`,
		nullStr(actorID), nullStr(projectID), action, nullStr(resourceID), result, nullStr(requestID), time.Now())
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// --- files metadata ---

type FileItem struct {
	Path      string    `json:"path"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Store) UpsertFile(ctx context.Context, projectID, path string, size int64, sha string) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO project_files (project_id, path, size, sha256, updated_at) VALUES (?,?,?,?,?)
		ON DUPLICATE KEY UPDATE size=VALUES(size), sha256=VALUES(sha256), updated_at=VALUES(updated_at)`,
		projectID, path, size, sha, time.Now())
	return err
}

func (s *Store) ListFiles(ctx context.Context, projectID string) ([]FileItem, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT path, size, sha256, updated_at FROM project_files WHERE project_id=? ORDER BY path`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FileItem{}
	for rows.Next() {
		var f FileItem
		if err := rows.Scan(&f.Path, &f.Size, &f.SHA256, &f.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// --- workflows ---

type Workflow struct {
	ID                 string    `json:"id"`
	ProjectID          string    `json:"project_id"`
	Name               string    `json:"name"`
	DraftRevision      int       `json:"draft_revision"`
	PublishedVersionID *string   `json:"published_version_id"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type Draft struct {
	WorkflowID string          `json:"workflow_id"`
	Revision   int             `json:"revision"`
	Definition json.RawMessage `json:"definition"`
	Layout     json.RawMessage `json:"layout"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

type Version struct {
	ID         string          `json:"id"`
	WorkflowID string          `json:"workflow_id"`
	Version    int             `json:"version"`
	Kind       string          `json:"kind"`
	Hash       string          `json:"hash"`
	Definition json.RawMessage `json:"definition,omitempty"`
	Layout     json.RawMessage `json:"layout,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

func emptyJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return raw
}

func DefinitionHash(def json.RawMessage) string {
	var v any
	if err := json.Unmarshal(def, &v); err != nil {
		sum := sha256.Sum256(def)
		return hex.EncodeToString(sum[:])
	}
	canonical, err := json.Marshal(v)
	if err != nil {
		sum := sha256.Sum256(def)
		return hex.EncodeToString(sum[:])
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

func defaultDraftDefinition(name string) json.RawMessage {
	b, _ := json.Marshal(map[string]any{
		"version":     1,
		"workflow_id": "draft",
		"name":        name,
		"resources": map[string]any{
			"threads":                 2,
			"memory_limit":            "2GB",
			"max_temp_directory_size": "20GB",
			"timeout_seconds":         1800,
		},
		"execution":  map[string]any{"mode": "debug", "materialization": "auto"},
		"retention":  map[string]any{"success": map[string]any{"keep_runs": 3, "keep_results": "all_completed"}, "failure": map[string]any{"keep_runs": 5, "keep_results": "all_completed"}, "canceled": map[string]any{"keep_runs": 1, "keep_results": "all_completed"}, "storage": map[string]any{"type": "local", "format": "parquet", "compression": "zstd"}, "preview": map[string]any{"enabled": true, "max_rows": 100}, "protect_pinned": true, "protect_referenced": true},
		"parameters": map[string]any{},
		"nodes":      []any{},
		"edges":      []any{},
	})
	return b
}

func (s *Store) CreateWorkflow(ctx context.Context, projectID, name string, def, layout json.RawMessage) (*Workflow, error) {
	if len(def) == 0 {
		def = defaultDraftDefinition(name)
	}
	if len(layout) == 0 {
		layout = json.RawMessage("null")
	}
	now := time.Now()
	wf := &Workflow{ID: uuid.NewString(), ProjectID: projectID, Name: name, DraftRevision: 1, CreatedAt: now, UpdatedAt: now}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO workflows (id, project_id, name, draft_revision, created_at, updated_at) VALUES (?,?,?,?,?,?)`,
		wf.ID, wf.ProjectID, wf.Name, wf.DraftRevision, wf.CreatedAt, wf.UpdatedAt); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO workflow_drafts (workflow_id, revision, definition_json, layout_json, updated_at) VALUES (?,?,?,?,?)`,
		wf.ID, 1, string(def), string(layout), now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return wf, nil
}

func (s *Store) ListWorkflows(ctx context.Context, projectID string) ([]Workflow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, project_id, name, draft_revision, published_version_id, created_at, updated_at FROM workflows WHERE project_id=? ORDER BY updated_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Workflow{}
	for rows.Next() {
		var w Workflow
		if err := rows.Scan(&w.ID, &w.ProjectID, &w.Name, &w.DraftRevision, &w.PublishedVersionID, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) Workflow(ctx context.Context, id string) (*Workflow, error) {
	var w Workflow
	err := s.DB.QueryRowContext(ctx, `SELECT id, project_id, name, draft_revision, published_version_id, created_at, updated_at FROM workflows WHERE id=?`, id).
		Scan(&w.ID, &w.ProjectID, &w.Name, &w.DraftRevision, &w.PublishedVersionID, &w.CreatedAt, &w.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (s *Store) Draft(ctx context.Context, workflowID string) (*Draft, error) {
	var d Draft
	var def, layout []byte
	err := s.DB.QueryRowContext(ctx, `SELECT workflow_id, revision, definition_json, layout_json, updated_at FROM workflow_drafts WHERE workflow_id=?`, workflowID).
		Scan(&d.WorkflowID, &d.Revision, &def, &layout, &d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	d.Definition = def
	d.Layout = emptyJSON(layout)
	return &d, nil
}

func (s *Store) UpdateDraft(ctx context.Context, workflowID string, expectedRev int, def, layout json.RawMessage, name string) (*Draft, error) {
	if len(layout) == 0 {
		layout = json.RawMessage("null")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var cur int
	if err := tx.QueryRowContext(ctx, `SELECT revision FROM workflow_drafts WHERE workflow_id=? FOR UPDATE`, workflowID).Scan(&cur); err != nil {
		return nil, err
	}
	if cur != expectedRev {
		return nil, ErrConflict
	}
	next := cur + 1
	now := time.Now()
	if _, err := tx.ExecContext(ctx, `UPDATE workflow_drafts SET revision=?, definition_json=?, layout_json=?, updated_at=? WHERE workflow_id=?`,
		next, string(def), string(layout), now, workflowID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE workflows SET draft_revision=?, name=IF(?='', name, ?), updated_at=? WHERE id=?`,
		next, name, name, now, workflowID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Draft(ctx, workflowID)
}

var ErrConflict = fmt.Errorf("revision conflict")

func (s *Store) nextVersionNumber(ctx context.Context, tx *sql.Tx, workflowID string) (int, error) {
	var n sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT MAX(version) FROM workflow_versions WHERE workflow_id=?`, workflowID).Scan(&n); err != nil {
		return 0, err
	}
	if !n.Valid {
		return 1, nil
	}
	return int(n.Int64) + 1, nil
}

func (s *Store) CreateVersion(ctx context.Context, workflowID, kind string, def, layout json.RawMessage, setPublished bool) (*Version, error) {
	if len(layout) == 0 {
		layout = json.RawMessage("null")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	num, err := s.nextVersionNumber(ctx, tx, workflowID)
	if err != nil {
		return nil, err
	}
	v := &Version{
		ID: uuid.NewString(), WorkflowID: workflowID, Version: num, Kind: kind,
		Hash: DefinitionHash(def), Definition: def, Layout: emptyJSON(layout), CreatedAt: time.Now(),
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO workflow_versions (id, workflow_id, version, kind, definition_json, layout_json, hash, created_at) VALUES (?,?,?,?,?,?,?,?)`,
		v.ID, v.WorkflowID, v.Version, v.Kind, string(def), string(layout), v.Hash, v.CreatedAt); err != nil {
		return nil, err
	}
	if setPublished {
		if _, err := tx.ExecContext(ctx, `UPDATE workflows SET published_version_id=?, updated_at=? WHERE id=?`, v.ID, time.Now(), workflowID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return v, nil
}

func (s *Store) Version(ctx context.Context, id string) (*Version, error) {
	var v Version
	var def, layout []byte
	err := s.DB.QueryRowContext(ctx, `SELECT id, workflow_id, version, kind, definition_json, layout_json, hash, created_at FROM workflow_versions WHERE id=?`, id).
		Scan(&v.ID, &v.WorkflowID, &v.Version, &v.Kind, &def, &layout, &v.Hash, &v.CreatedAt)
	if err != nil {
		return nil, err
	}
	v.Definition = def
	v.Layout = emptyJSON(layout)
	return &v, nil
}

func (s *Store) ListVersions(ctx context.Context, workflowID string) ([]Version, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, workflow_id, version, kind, hash, created_at FROM workflow_versions WHERE workflow_id=? ORDER BY version`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Version{}
	for rows.Next() {
		var v Version
		if err := rows.Scan(&v.ID, &v.WorkflowID, &v.Version, &v.Kind, &v.Hash, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// --- runs ---

type Run struct {
	ID                string     `json:"id"`
	EngineRunID       *string    `json:"engine_run_id"`
	WorkflowID        string     `json:"workflow_id"`
	WorkflowVersionID string     `json:"workflow_version_id"`
	ParentRunID       *string    `json:"parent_run_id"`
	ProjectID         string     `json:"project_id"`
	Status            string     `json:"status"`
	Error             *string    `json:"error"`
	Pinned            bool       `json:"pinned"`
	IdempotencyKey    *string    `json:"-"`
	WorkspacePath     *string    `json:"-"`
	StartedAt         *time.Time `json:"started_at"`
	FinishedAt        *time.Time `json:"finished_at"`
	CreatedAt         time.Time  `json:"created_at"`
	Nodes             []RunNode  `json:"nodes,omitempty"`
}

type RunNode struct {
	NodeID     string     `json:"node_id"`
	Type       *string    `json:"type"`
	Status     string     `json:"status"`
	RowCount   *int64     `json:"row_count"`
	Error      *string    `json:"error"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

type Artifact struct {
	NodeID   string  `json:"node_id"`
	Port     string  `json:"port"`
	URI      string  `json:"uri"`
	Checksum *string `json:"checksum"`
	State    string  `json:"state"`
	Size     *int64  `json:"size"`
	RowCount *int64  `json:"row_count"`
}

type EventRow struct {
	Sequence  int64           `json:"sequence"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"created_at"`
}

func (s *Store) CreateRun(ctx context.Context, r *Run) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO runs (id, engine_run_id, workflow_id, workflow_version_id, parent_run_id, project_id, status, error, idempotency_key, workspace_path, started_at, finished_at, created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.EngineRunID, r.WorkflowID, r.WorkflowVersionID, r.ParentRunID, r.ProjectID, r.Status, r.Error, r.IdempotencyKey, r.WorkspacePath, r.StartedAt, r.FinishedAt, r.CreatedAt)
	return err
}

func (s *Store) RunByIdempotency(ctx context.Context, workflowID, key string) (*Run, error) {
	if key == "" {
		return nil, sql.ErrNoRows
	}
	return s.scanRun(s.DB.QueryRowContext(ctx, runSelect+` WHERE workflow_id=? AND idempotency_key=?`, workflowID, key))
}

const runSelect = `SELECT id, engine_run_id, workflow_id, workflow_version_id, parent_run_id, project_id, status, error, pinned, idempotency_key, workspace_path, started_at, finished_at, created_at FROM runs`

func (s *Store) scanRun(row *sql.Row) (*Run, error) {
	var r Run
	var pinned int
	err := row.Scan(&r.ID, &r.EngineRunID, &r.WorkflowID, &r.WorkflowVersionID, &r.ParentRunID, &r.ProjectID, &r.Status, &r.Error, &pinned, &r.IdempotencyKey, &r.WorkspacePath, &r.StartedAt, &r.FinishedAt, &r.CreatedAt)
	r.Pinned = pinned != 0
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) Run(ctx context.Context, id string) (*Run, error) {
	r, err := s.scanRun(s.DB.QueryRowContext(ctx, runSelect+` WHERE id=?`, id))
	if err != nil {
		return nil, err
	}
	nodes, err := s.RunNodes(ctx, id)
	if err != nil {
		return nil, err
	}
	r.Nodes = nodes
	return r, nil
}

func (s *Store) RunNodes(ctx context.Context, runID string) ([]RunNode, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT node_id, type, status, row_count, error, started_at, finished_at FROM run_nodes WHERE run_id=? ORDER BY node_id`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RunNode{}
	for rows.Next() {
		var n RunNode
		if err := rows.Scan(&n.NodeID, &n.Type, &n.Status, &n.RowCount, &n.Error, &n.StartedAt, &n.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRun(ctx context.Context, id string, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	var sets []string
	var args []any
	for k, v := range fields {
		sets = append(sets, k+"=?")
		args = append(args, v)
	}
	args = append(args, id)
	_, err := s.DB.ExecContext(ctx, `UPDATE runs SET `+strings.Join(sets, ", ")+` WHERE id=?`, args...)
	return err
}

func (s *Store) UpsertRunNode(ctx context.Context, runID string, n RunNode) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO run_nodes (run_id, node_id, type, status, row_count, error, started_at, finished_at)
		VALUES (?,?,?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE type=VALUES(type), status=VALUES(status), row_count=VALUES(row_count), error=VALUES(error), started_at=VALUES(started_at), finished_at=VALUES(finished_at)`,
		runID, n.NodeID, n.Type, n.Status, n.RowCount, n.Error, n.StartedAt, n.FinishedAt)
	return err
}

func (s *Store) ApplyEngineReport(ctx context.Context, runID string, fields map[string]any, nodes []RunNode) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, n := range nodes {
		if _, err := tx.ExecContext(ctx, `
		INSERT INTO run_nodes (run_id, node_id, type, status, row_count, error, started_at, finished_at)
		VALUES (?,?,?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE type=VALUES(type), status=VALUES(status), row_count=VALUES(row_count), error=VALUES(error), started_at=VALUES(started_at), finished_at=VALUES(finished_at)`,
			runID, n.NodeID, n.Type, n.Status, n.RowCount, n.Error, n.StartedAt, n.FinishedAt); err != nil {
			return err
		}
	}
	if len(fields) > 0 {
		var sets []string
		var args []any
		for k, v := range fields {
			sets = append(sets, k+"=?")
			args = append(args, v)
		}
		args = append(args, runID)
		if _, err := tx.ExecContext(ctx, `UPDATE runs SET `+strings.Join(sets, ", ")+` WHERE id=?`, args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) InsertEvent(ctx context.Context, runID string, seq int64, payload []byte) error {
	_, err := s.DB.ExecContext(ctx, `INSERT IGNORE INTO run_events (run_id, sequence, payload, created_at) VALUES (?,?,?,?)`,
		runID, seq, payload, time.Now())
	return err
}

func (s *Store) EventsAfter(ctx context.Context, runID string, after int64) ([]EventRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT sequence, payload, created_at FROM run_events WHERE run_id=? AND sequence>? ORDER BY sequence`, runID, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EventRow{}
	for rows.Next() {
		var e EventRow
		var payload []byte
		if err := rows.Scan(&e.Sequence, &payload, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Payload = payload
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) UpsertArtifact(ctx context.Context, runID string, a Artifact) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO run_artifacts (run_id, node_id, port, uri, checksum, state, size, row_count)
		VALUES (?,?,?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE uri=VALUES(uri), checksum=VALUES(checksum), state=VALUES(state), size=VALUES(size), row_count=VALUES(row_count)`,
		runID, a.NodeID, a.Port, a.URI, a.Checksum, a.State, a.Size, a.RowCount)
	return err
}

func (s *Store) Artifacts(ctx context.Context, runID string) ([]Artifact, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT node_id, port, uri, checksum, state, size, row_count FROM run_artifacts WHERE run_id=? ORDER BY node_id, port`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Artifact{}
	for rows.Next() {
		var a Artifact
		if err := rows.Scan(&a.NodeID, &a.Port, &a.URI, &a.Checksum, &a.State, &a.Size, &a.RowCount); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) MaxEventSequence(ctx context.Context, runID string) (int64, error) {
	var n sql.NullInt64
	err := s.DB.QueryRowContext(ctx, `SELECT MAX(sequence) FROM run_events WHERE run_id=?`, runID).Scan(&n)
	if err != nil {
		return 0, err
	}
	if !n.Valid {
		return 0, nil
	}
	return n.Int64, nil
}

type Member struct {
	UserID    string    `json:"user_id"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type AuditEntry struct {
	ID         int64     `json:"id"`
	ActorID    *string   `json:"actor_id"`
	ActorName  *string   `json:"actor_name,omitempty"`
	ProjectID  *string   `json:"project_id"`
	Action     string    `json:"action"`
	ResourceID *string   `json:"resource_id"`
	Result     string    `json:"result"`
	RequestID  *string   `json:"request_id"`
	CreatedAt  time.Time `json:"created_at"`
}

func (s *Store) ListMembers(ctx context.Context, projectID string) ([]Member, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.user_id, u.username, m.role, m.created_at
		FROM project_members m JOIN users u ON u.id=m.user_id
		WHERE m.project_id=? ORDER BY m.created_at`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Username, &m.Role, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if out == nil {
		out = []Member{}
	}
	return out, rows.Err()
}

func (s *Store) AddMember(ctx context.Context, projectID, userID, role string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO project_members (project_id, user_id, role, created_at) VALUES (?,?,?,?)
		ON DUPLICATE KEY UPDATE role=VALUES(role)`, projectID, userID, role, time.Now())
	return err
}

func (s *Store) UpdateMemberRole(ctx context.Context, projectID, userID, role string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE project_members SET role=? WHERE project_id=? AND user_id=?`, role, projectID, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) RemoveMember(ctx context.Context, projectID, userID string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM project_members WHERE project_id=? AND user_id=?`, projectID, userID)
	return err
}

func (s *Store) ListAudit(ctx context.Context, projectID string, limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, a.actor_id, u.username, a.project_id, a.action, a.resource_id, a.result, a.request_id, a.created_at
		FROM audit_logs a LEFT JOIN users u ON u.id=a.actor_id
		WHERE a.project_id=? ORDER BY a.id DESC LIMIT ?`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		var actorID, actorName, proj, res, req sql.NullString
		if err := rows.Scan(&e.ID, &actorID, &actorName, &proj, &e.Action, &res, &e.Result, &req, &e.CreatedAt); err != nil {
			return nil, err
		}
		if actorID.Valid {
			v := actorID.String
			e.ActorID = &v
		}
		if actorName.Valid {
			v := actorName.String
			e.ActorName = &v
		}
		if proj.Valid {
			v := proj.String
			e.ProjectID = &v
		}
		if res.Valid {
			v := res.String
			e.ResourceID = &v
		}
		if req.Valid {
			v := req.String
			e.RequestID = &v
		}
		out = append(out, e)
	}
	if out == nil {
		out = []AuditEntry{}
	}
	return out, rows.Err()
}
