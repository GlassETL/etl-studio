package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type DatasetVersion struct {
	ID           string          `json:"id"`
	DatasetID    string          `json:"dataset_id"`
	Version      int             `json:"version"`
	Schema       json.RawMessage `json:"schema,omitempty"`
	StorageRef   *string         `json:"storage_ref,omitempty"`
	SourceRunID  *string         `json:"source_run_id,omitempty"`
	SourceNodeID *string         `json:"source_node_id,omitempty"`
	SourcePort   *string         `json:"source_port,omitempty"`
	Checksum     *string         `json:"checksum,omitempty"`
	RowCount     *int64          `json:"row_count,omitempty"`
	Status       string          `json:"status"`
	Error        *string         `json:"error,omitempty"`
	Protected    bool            `json:"protected"`
	CreatedAt    time.Time       `json:"created_at"`
}

type DatasetBinding struct {
	ID                    string    `json:"id"`
	ProjectID             string    `json:"project_id"`
	WorkflowID            string    `json:"workflow_id"`
	DatasetID             string    `json:"dataset_id"`
	Mode                  string    `json:"mode"` // fixed | latest
	FixedVersionID        *string   `json:"fixed_version_id,omitempty"`
	LastResolvedVersionID *string   `json:"last_resolved_version_id,omitempty"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

type RunInput struct {
	RunID              string    `json:"run_id"`
	DatasetID          string    `json:"dataset_id"`
	Mode               string    `json:"mode"`
	RequestedVersionID *string   `json:"requested_version_id,omitempty"`
	ResolvedVersionID  string    `json:"resolved_version_id"`
	ResolvedAt         time.Time `json:"resolved_at"`
}

type PrunePlan struct {
	ID        string          `json:"id"`
	ProjectID string          `json:"project_id"`
	CreatedBy string          `json:"created_by"`
	Plan      json.RawMessage `json:"plan"`
	Applied   bool            `json:"applied"`
	CreatedAt time.Time       `json:"created_at"`
	AppliedAt *time.Time      `json:"applied_at,omitempty"`
}

func (s *Store) NextDatasetVersionNum(ctx context.Context, datasetID string) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT IFNULL(MAX(version),0) FROM dataset_versions WHERE dataset_id=?`, datasetID).Scan(&n)
	return n + 1, err
}

func (s *Store) InsertDatasetVersion(ctx context.Context, v *DatasetVersion) error {
	if v.ID == "" {
		v.ID = uuid.NewString()
	}
	if v.CreatedAt.IsZero() {
		v.CreatedAt = time.Now()
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO dataset_versions (
		id, dataset_id, version, schema_json, storage_ref, source_run_id, source_node_id, source_port,
		checksum, row_count, status, error, protected, created_at
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		v.ID, v.DatasetID, v.Version, nullJSON(v.Schema), v.StorageRef, v.SourceRunID, v.SourceNodeID, v.SourcePort,
		v.Checksum, v.RowCount, v.Status, v.Error, boolToInt(v.Protected), v.CreatedAt)
	return err
}

func (s *Store) UpdateDatasetVersion(ctx context.Context, id string, fields map[string]any) error {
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
	_, err := s.DB.ExecContext(ctx, `UPDATE dataset_versions SET `+joinSQL(sets)+` WHERE id=?`, args...)
	return err
}

func joinSQL(sets []string) string {
	out := ""
	for i, s := range sets {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

func (s *Store) SetCurrentDatasetVersion(ctx context.Context, datasetID, versionID string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE datasets SET current_version_id=?, updated_at=? WHERE id=?`, versionID, time.Now(), datasetID)
	return err
}

func (s *Store) DatasetVersion(ctx context.Context, id string) (*DatasetVersion, error) {
	return s.scanDatasetVersion(s.DB.QueryRowContext(ctx, datasetVersionSelect+` WHERE id=?`, id))
}

func (s *Store) ListDatasetVersions(ctx context.Context, datasetID string) ([]DatasetVersion, error) {
	rows, err := s.DB.QueryContext(ctx, datasetVersionSelect+` WHERE dataset_id=? ORDER BY version DESC`, datasetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DatasetVersion{}
	for rows.Next() {
		v, err := scanDatasetVersionRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

func (s *Store) ProtectedStorageRefs(ctx context.Context, projectID string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT v.storage_ref FROM dataset_versions v
		JOIN datasets d ON d.id=v.dataset_id
		WHERE d.project_id=? AND v.protected=1 AND v.storage_ref IS NOT NULL AND v.storage_ref<>''`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

const datasetVersionSelect = `SELECT id, dataset_id, version, schema_json, storage_ref, source_run_id, source_node_id, source_port, checksum, row_count, status, error, protected, created_at FROM dataset_versions`

func (s *Store) scanDatasetVersion(row *sql.Row) (*DatasetVersion, error) {
	v := &DatasetVersion{}
	var schema, storage, runID, nodeID, port, checksum, errMsg sql.NullString
	var rowCount sql.NullInt64
	var prot int
	if err := row.Scan(&v.ID, &v.DatasetID, &v.Version, &schema, &storage, &runID, &nodeID, &port, &checksum, &rowCount, &v.Status, &errMsg, &prot, &v.CreatedAt); err != nil {
		return nil, err
	}
	fillDatasetVersion(v, schema, storage, runID, nodeID, port, checksum, errMsg, rowCount, prot)
	return v, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDatasetVersionRow(rows *sql.Rows) (*DatasetVersion, error) {
	v := &DatasetVersion{}
	var schema, storage, runID, nodeID, port, checksum, errMsg sql.NullString
	var rowCount sql.NullInt64
	var prot int
	if err := rows.Scan(&v.ID, &v.DatasetID, &v.Version, &schema, &storage, &runID, &nodeID, &port, &checksum, &rowCount, &v.Status, &errMsg, &prot, &v.CreatedAt); err != nil {
		return nil, err
	}
	fillDatasetVersion(v, schema, storage, runID, nodeID, port, checksum, errMsg, rowCount, prot)
	return v, nil
}

func fillDatasetVersion(v *DatasetVersion, schema, storage, runID, nodeID, port, checksum, errMsg sql.NullString, rowCount sql.NullInt64, prot int) {
	if schema.Valid {
		v.Schema = json.RawMessage(schema.String)
	}
	if storage.Valid {
		v.StorageRef = &storage.String
	}
	if runID.Valid {
		v.SourceRunID = &runID.String
	}
	if nodeID.Valid {
		v.SourceNodeID = &nodeID.String
	}
	if port.Valid {
		v.SourcePort = &port.String
	}
	if checksum.Valid {
		v.Checksum = &checksum.String
	}
	if rowCount.Valid {
		n := rowCount.Int64
		v.RowCount = &n
	}
	if errMsg.Valid {
		v.Error = &errMsg.String
	}
	v.Protected = prot != 0
}

func (s *Store) UpsertBinding(ctx context.Context, b *DatasetBinding) error {
	if b.ID == "" {
		b.ID = uuid.NewString()
	}
	now := time.Now()
	if b.CreatedAt.IsZero() {
		b.CreatedAt, b.UpdatedAt = now, now
	} else {
		b.UpdatedAt = now
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO dataset_bindings (
		id, project_id, workflow_id, dataset_id, mode, fixed_version_id, last_resolved_version_id, created_at, updated_at
	) VALUES (?,?,?,?,?,?,?,?,?)
	ON DUPLICATE KEY UPDATE mode=VALUES(mode), fixed_version_id=VALUES(fixed_version_id), updated_at=VALUES(updated_at)`,
		b.ID, b.ProjectID, b.WorkflowID, b.DatasetID, b.Mode, b.FixedVersionID, b.LastResolvedVersionID, b.CreatedAt, b.UpdatedAt)
	return err
}

func (s *Store) ListBindings(ctx context.Context, workflowID string) ([]DatasetBinding, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, project_id, workflow_id, dataset_id, mode, fixed_version_id, last_resolved_version_id, created_at, updated_at FROM dataset_bindings WHERE workflow_id=?`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DatasetBinding{}
	for rows.Next() {
		var b DatasetBinding
		var fixed, last sql.NullString
		if err := rows.Scan(&b.ID, &b.ProjectID, &b.WorkflowID, &b.DatasetID, &b.Mode, &fixed, &last, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		if fixed.Valid {
			b.FixedVersionID = &fixed.String
		}
		if last.Valid {
			b.LastResolvedVersionID = &last.String
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) Binding(ctx context.Context, id string) (*DatasetBinding, error) {
	var b DatasetBinding
	var fixed, last sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id, project_id, workflow_id, dataset_id, mode, fixed_version_id, last_resolved_version_id, created_at, updated_at FROM dataset_bindings WHERE id=?`, id).
		Scan(&b.ID, &b.ProjectID, &b.WorkflowID, &b.DatasetID, &b.Mode, &fixed, &last, &b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if fixed.Valid {
		b.FixedVersionID = &fixed.String
	}
	if last.Valid {
		b.LastResolvedVersionID = &last.String
	}
	return &b, nil
}

func (s *Store) SetBindingResolved(ctx context.Context, id, versionID string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE dataset_bindings SET last_resolved_version_id=?, updated_at=? WHERE id=?`, versionID, time.Now(), id)
	return err
}

func (s *Store) InsertRunInput(ctx context.Context, in RunInput) error {
	if in.ResolvedAt.IsZero() {
		in.ResolvedAt = time.Now()
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO run_inputs (run_id, dataset_id, mode, requested_version_id, resolved_version_id, resolved_at) VALUES (?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE mode=VALUES(mode), requested_version_id=VALUES(requested_version_id), resolved_version_id=VALUES(resolved_version_id), resolved_at=VALUES(resolved_at)`,
		in.RunID, in.DatasetID, in.Mode, in.RequestedVersionID, in.ResolvedVersionID, in.ResolvedAt)
	return err
}

func (s *Store) RunInputs(ctx context.Context, runID string) ([]RunInput, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT run_id, dataset_id, mode, requested_version_id, resolved_version_id, resolved_at FROM run_inputs WHERE run_id=?`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RunInput{}
	for rows.Next() {
		var in RunInput
		var req sql.NullString
		if err := rows.Scan(&in.RunID, &in.DatasetID, &in.Mode, &req, &in.ResolvedVersionID, &in.ResolvedAt); err != nil {
			return nil, err
		}
		if req.Valid {
			in.RequestedVersionID = &req.String
		}
		out = append(out, in)
	}
	return out, rows.Err()
}

func (s *Store) CreatePrunePlan(ctx context.Context, p *PrunePlan) error {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now()
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO prune_plans (id, project_id, created_by, plan_json, applied, created_at) VALUES (?,?,?,?,?,?)`,
		p.ID, p.ProjectID, p.CreatedBy, []byte(p.Plan), boolToInt(p.Applied), p.CreatedAt)
	return err
}

func (s *Store) PrunePlan(ctx context.Context, id string) (*PrunePlan, error) {
	var p PrunePlan
	var raw []byte
	var applied int
	err := s.DB.QueryRowContext(ctx, `SELECT id, project_id, created_by, plan_json, applied, created_at, applied_at FROM prune_plans WHERE id=?`, id).
		Scan(&p.ID, &p.ProjectID, &p.CreatedBy, &raw, &applied, &p.CreatedAt, &p.AppliedAt)
	if err != nil {
		return nil, err
	}
	p.Plan = raw
	p.Applied = applied != 0
	return &p, nil
}

func (s *Store) MarkPruneApplied(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE prune_plans SET applied=1, applied_at=? WHERE id=?`, time.Now(), id)
	return err
}

func (s *Store) PinnedRunIDs(ctx context.Context, projectID string) (map[string]bool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM runs WHERE project_id=? AND pinned=1`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Store) ListProjectRunWorkspaces(ctx context.Context, projectID string) ([]Run, error) {
	return s.ListRuns(ctx, projectID, "", 200)
}
