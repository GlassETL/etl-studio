package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

type PreviewJob struct {
	ID            string          `json:"id"`
	ProjectID     string          `json:"project_id"`
	WorkflowID    *string         `json:"workflow_id,omitempty"`
	RunID         *string         `json:"run_id,omitempty"`
	Kind          string          `json:"kind"`
	NodeID        string          `json:"node_id"`
	Port          string          `json:"port"`
	Mode          string          `json:"mode"`
	Status        string          `json:"status"`
	Error         *string         `json:"error,omitempty"`
	Schema        json.RawMessage `json:"schema,omitempty"`
	Rows          json.RawMessage `json:"-"`
	RowCount      *int64          `json:"row_count"`
	Truncated     bool            `json:"truncated"`
	ResultLimit   int             `json:"result_limit"`
	WorkspacePath *string         `json:"-"`
	CreatedBy     string          `json:"created_by"`
	CreatedAt     time.Time       `json:"created_at"`
	StartedAt     *time.Time      `json:"started_at,omitempty"`
	FinishedAt    *time.Time      `json:"finished_at,omitempty"`
}

func (s *Store) CreatePreview(ctx context.Context, j *PreviewJob) error {
	if j.ID == "" {
		j.ID = uuid.NewString()
	}
	if j.CreatedAt.IsZero() {
		j.CreatedAt = time.Now()
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO preview_jobs (
		id, project_id, workflow_id, run_id, kind, node_id, port, mode, status, error,
		schema_json, rows_json, row_count, truncated, result_limit, workspace_path, created_by, created_at, started_at, finished_at
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		j.ID, j.ProjectID, j.WorkflowID, j.RunID, j.Kind, j.NodeID, j.Port, j.Mode, j.Status, j.Error,
		nullJSON(j.Schema), nullJSON(j.Rows), j.RowCount, boolToInt(j.Truncated), j.ResultLimit, j.WorkspacePath, j.CreatedBy, j.CreatedAt, j.StartedAt, j.FinishedAt,
	)
	return err
}

func nullJSON(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	return []byte(b)
}

func (s *Store) Preview(ctx context.Context, id string) (*PreviewJob, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, project_id, workflow_id, run_id, kind, node_id, port, mode, status, error,
		schema_json, rows_json, row_count, truncated, result_limit, workspace_path, created_by, created_at, started_at, finished_at
		FROM preview_jobs WHERE id=?`, id)
	j := &PreviewJob{}
	var schema, rows sql.NullString
	var errMsg, ws, wf, run sql.NullString
	var rowCount sql.NullInt64
	var truncated int
	if err := row.Scan(&j.ID, &j.ProjectID, &wf, &run, &j.Kind, &j.NodeID, &j.Port, &j.Mode, &j.Status, &errMsg,
		&schema, &rows, &rowCount, &truncated, &j.ResultLimit, &ws, &j.CreatedBy, &j.CreatedAt, &j.StartedAt, &j.FinishedAt); err != nil {
		return nil, err
	}
	if wf.Valid {
		j.WorkflowID = &wf.String
	}
	if run.Valid {
		j.RunID = &run.String
	}
	if errMsg.Valid {
		j.Error = &errMsg.String
	}
	if schema.Valid {
		j.Schema = json.RawMessage(schema.String)
	}
	if rows.Valid {
		j.Rows = json.RawMessage(rows.String)
	}
	if rowCount.Valid {
		v := rowCount.Int64
		j.RowCount = &v
	}
	j.Truncated = truncated != 0
	if ws.Valid {
		j.WorkspacePath = &ws.String
	}
	return j, nil
}

func (s *Store) UpdatePreview(ctx context.Context, id string, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	cols := make([]string, 0, len(fields))
	args := make([]any, 0, len(fields)+1)
	for k, v := range fields {
		cols = append(cols, k+"=?")
		args = append(args, v)
	}
	args = append(args, id)
	q := "UPDATE preview_jobs SET " + strings.Join(cols, ", ") + " WHERE id=?"
	_, err := s.DB.ExecContext(ctx, q, args...)
	return err
}
