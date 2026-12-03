package store

import (
	"context"
	"fmt"
)

func (s *Store) ListRuns(ctx context.Context, projectID, workflowID string, limit int) ([]Run, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := runSelect + ` WHERE project_id=?`
	args := []any{projectID}
	if workflowID != "" {
		q += ` AND workflow_id=?`
		args = append(args, workflowID)
	}
	q += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		var r Run
		var pinned int
		if err := rows.Scan(&r.ID, &r.EngineRunID, &r.WorkflowID, &r.WorkflowVersionID, &r.ParentRunID, &r.ProjectID, &r.Status, &r.Error, &pinned, &r.IdempotencyKey, &r.WorkspacePath, &r.StartedAt, &r.FinishedAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Pinned = pinned != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) SetPinned(ctx context.Context, id string, pinned bool) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE runs SET pinned=? WHERE id=?`, boolToInt(pinned), id)
	if err != nil {
		return fmt.Errorf("更新锁定状态失败：%w", err)
	}
	return nil
}
