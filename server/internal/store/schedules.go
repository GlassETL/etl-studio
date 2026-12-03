package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
)

type Schedule struct {
	ID               string        `json:"id"`
	ProjectID        string        `json:"project_id"`
	WorkflowID       string        `json:"workflow_id"`
	Name             string        `json:"name"`
	CronExpr         string        `json:"cron_expr"`
	Timezone         string        `json:"timezone"`
	Enabled          bool          `json:"enabled"`
	VersionPolicy    string        `json:"version_policy"`
	MisfirePolicy    string        `json:"misfire_policy"`
	OverlapPolicy    string        `json:"overlap_policy"`
	ConcurrencyLimit int           `json:"concurrency_limit"`
	TimeoutSeconds   int           `json:"timeout_seconds"`
	NextRunAt        *time.Time    `json:"next_run_at"`
	LastSlot         *string       `json:"last_slot,omitempty"`
	LastSkipReason   *string       `json:"last_skip_reason,omitempty"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
	Dependencies     []ScheduleDep `json:"dependencies,omitempty"`
}

type ScheduleDep struct {
	ID            string    `json:"id"`
	ScheduleID    string    `json:"schedule_id"`
	DependsOnType string    `json:"depends_on_type"`
	DependsOnID   string    `json:"depends_on_id"`
	CreatedAt     time.Time `json:"created_at"`
}

func (s *Store) CreateSchedule(ctx context.Context, sch *Schedule) error {
	if sch.ID == "" {
		sch.ID = uuid.NewString()
	}
	now := time.Now()
	if sch.CreatedAt.IsZero() {
		sch.CreatedAt = now
	}
	sch.UpdatedAt = now
	if sch.Timezone == "" {
		sch.Timezone = "Asia/Shanghai"
	}
	if sch.VersionPolicy == "" {
		sch.VersionPolicy = "published"
	}
	if sch.MisfirePolicy == "" {
		sch.MisfirePolicy = "skip"
	}
	if sch.OverlapPolicy == "" {
		sch.OverlapPolicy = "skip"
	}
	if sch.ConcurrencyLimit <= 0 {
		sch.ConcurrencyLimit = 1
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO schedules
		(id, project_id, workflow_id, name, cron_expr, timezone, enabled, version_policy, misfire_policy, overlap_policy, concurrency_limit, timeout_seconds, next_run_at, last_slot, last_skip_reason, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		sch.ID, sch.ProjectID, sch.WorkflowID, sch.Name, sch.CronExpr, sch.Timezone, boolToInt(sch.Enabled),
		sch.VersionPolicy, sch.MisfirePolicy, sch.OverlapPolicy, sch.ConcurrencyLimit, sch.TimeoutSeconds,
		sch.NextRunAt, sch.LastSlot, sch.LastSkipReason, sch.CreatedAt, sch.UpdatedAt)
	return err
}

func (s *Store) UpdateSchedule(ctx context.Context, id string, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	fields["updated_at"] = time.Now()
	var sets []string
	var args []any
	for k, v := range fields {
		sets = append(sets, k+"=?")
		args = append(args, v)
	}
	args = append(args, id)
	_, err := s.DB.ExecContext(ctx, `UPDATE schedules SET `+joinSets(sets)+` WHERE id=?`, args...)
	return err
}

func joinSets(sets []string) string {
	out := ""
	for i, s := range sets {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

func (s *Store) DeleteSchedule(ctx context.Context, id string) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM schedule_dependencies WHERE schedule_id=?`, id); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM schedules WHERE id=?`, id)
	return err
}

func (s *Store) Schedule(ctx context.Context, id string) (*Schedule, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, project_id, workflow_id, name, cron_expr, timezone, enabled, version_policy, misfire_policy, overlap_policy, concurrency_limit, timeout_seconds, next_run_at, last_slot, last_skip_reason, created_at, updated_at FROM schedules WHERE id=?`, id)
	sch, err := scanSchedule(row)
	if err != nil {
		return nil, err
	}
	deps, err := s.ListScheduleDeps(ctx, sch.ID)
	if err == nil {
		sch.Dependencies = deps
	}
	return sch, nil
}

func (s *Store) ListSchedules(ctx context.Context, projectID string) ([]Schedule, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, project_id, workflow_id, name, cron_expr, timezone, enabled, version_policy, misfire_policy, overlap_policy, concurrency_limit, timeout_seconds, next_run_at, last_slot, last_skip_reason, created_at, updated_at FROM schedules WHERE project_id=? ORDER BY created_at`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Schedule
	for rows.Next() {
		sch, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		deps, _ := s.ListScheduleDeps(ctx, sch.ID)
		sch.Dependencies = deps
		out = append(out, *sch)
	}
	return out, rows.Err()
}

func (s *Store) DueSchedules(ctx context.Context, now time.Time) ([]Schedule, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, project_id, workflow_id, name, cron_expr, timezone, enabled, version_policy, misfire_policy, overlap_policy, concurrency_limit, timeout_seconds, next_run_at, last_slot, last_skip_reason, created_at, updated_at FROM schedules WHERE enabled=1 AND (next_run_at IS NULL OR next_run_at<=?)`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Schedule
	for rows.Next() {
		sch, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sch)
	}
	return out, rows.Err()
}

func (s *Store) AllEnabledSchedules(ctx context.Context) ([]Schedule, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, project_id, workflow_id, name, cron_expr, timezone, enabled, version_policy, misfire_policy, overlap_policy, concurrency_limit, timeout_seconds, next_run_at, last_slot, last_skip_reason, created_at, updated_at FROM schedules WHERE enabled=1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Schedule
	for rows.Next() {
		sch, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sch)
	}
	return out, rows.Err()
}

type scheduleScanner interface {
	Scan(dest ...any) error
}

func scanSchedule(row scheduleScanner) (*Schedule, error) {
	var sch Schedule
	var enabled int
	var next sql.NullTime
	var lastSlot, skip sql.NullString
	if err := row.Scan(&sch.ID, &sch.ProjectID, &sch.WorkflowID, &sch.Name, &sch.CronExpr, &sch.Timezone, &enabled,
		&sch.VersionPolicy, &sch.MisfirePolicy, &sch.OverlapPolicy, &sch.ConcurrencyLimit, &sch.TimeoutSeconds,
		&next, &lastSlot, &skip, &sch.CreatedAt, &sch.UpdatedAt); err != nil {
		return nil, err
	}
	sch.Enabled = enabled != 0
	if next.Valid {
		t := next.Time
		sch.NextRunAt = &t
	}
	if lastSlot.Valid {
		v := lastSlot.String
		sch.LastSlot = &v
	}
	if skip.Valid {
		v := skip.String
		sch.LastSkipReason = &v
	}
	return &sch, nil
}

func (s *Store) ReplaceScheduleDeps(ctx context.Context, scheduleID string, deps []ScheduleDep) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM schedule_dependencies WHERE schedule_id=?`, scheduleID); err != nil {
		return err
	}
	now := time.Now()
	for i := range deps {
		d := &deps[i]
		if d.ID == "" {
			d.ID = uuid.NewString()
		}
		d.ScheduleID = scheduleID
		d.CreatedAt = now
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO schedule_dependencies (id, schedule_id, depends_on_type, depends_on_id, created_at) VALUES (?,?,?,?,?)`,
			d.ID, d.ScheduleID, d.DependsOnType, d.DependsOnID, d.CreatedAt); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ListScheduleDeps(ctx context.Context, scheduleID string) ([]ScheduleDep, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, schedule_id, depends_on_type, depends_on_id, created_at FROM schedule_dependencies WHERE schedule_id=?`, scheduleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ScheduleDep
	for rows.Next() {
		var d ScheduleDep
		if err := rows.Scan(&d.ID, &d.ScheduleID, &d.DependsOnType, &d.DependsOnID, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if out == nil {
		out = []ScheduleDep{}
	}
	return out, rows.Err()
}

func (s *Store) SchedulesDependingOn(ctx context.Context, typ, id string) ([]Schedule, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT s.id, s.project_id, s.workflow_id, s.name, s.cron_expr, s.timezone, s.enabled, s.version_policy, s.misfire_policy, s.overlap_policy, s.concurrency_limit, s.timeout_seconds, s.next_run_at, s.last_slot, s.last_skip_reason, s.created_at, s.updated_at
		FROM schedules s JOIN schedule_dependencies d ON d.schedule_id=s.id
		WHERE d.depends_on_type=? AND d.depends_on_id=? AND s.enabled=1`, typ, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Schedule
	for rows.Next() {
		sch, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sch)
	}
	return out, rows.Err()
}

func (s *Store) AllScheduleDeps(ctx context.Context) ([]ScheduleDep, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, schedule_id, depends_on_type, depends_on_id, created_at FROM schedule_dependencies`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ScheduleDep
	for rows.Next() {
		var d ScheduleDep
		if err := rows.Scan(&d.ID, &d.ScheduleID, &d.DependsOnType, &d.DependsOnID, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) CountActiveRuns(ctx context.Context, workflowID string, runningOnly bool) (int, error) {
	q := `SELECT COUNT(*) FROM runs WHERE workflow_id=? AND status IN ('pending','queued','running','validating','compiling','compiled','materializing')`
	if runningOnly {
		q = `SELECT COUNT(*) FROM runs WHERE workflow_id=? AND status IN ('running','validating','compiling','compiled','materializing')`
	}
	var n int
	err := s.DB.QueryRowContext(ctx, q, workflowID).Scan(&n)
	return n, err
}

func (s *Store) ListQueuedRuns(ctx context.Context) ([]Run, error) {
	rows, err := s.DB.QueryContext(ctx, runSelect+` WHERE status='queued' ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		r, err := scanRunRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

func (s *Store) RecoverExpiredLeases(ctx context.Context, now time.Time, msg string) (int, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE runs SET status='failed', error=?, finished_at=?
		WHERE status IN ('running','validating','compiling','compiled','materializing')
		AND lease_until IS NOT NULL AND lease_until<?`, msg, now, now)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (s *Store) RecoverOrphanedRunning(ctx context.Context, now time.Time, msg string) (int, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE runs SET status='failed', error=?, finished_at=?
		WHERE status IN ('running','validating','compiling','compiled','materializing')`, msg, now)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func scanRunRow(rows *sql.Rows) (*Run, error) {
	var r Run
	var pinned int
	if err := rows.Scan(&r.ID, &r.EngineRunID, &r.WorkflowID, &r.WorkflowVersionID, &r.ParentRunID, &r.ProjectID, &r.Status, &r.Error, &pinned, &r.IdempotencyKey, &r.WorkspacePath, &r.StartedAt, &r.FinishedAt, &r.CreatedAt); err != nil {
		return nil, err
	}
	r.Pinned = pinned != 0
	return &r, nil
}

func (s *Store) SetRunLease(ctx context.Context, id, owner string, until time.Time) error {
	return s.UpdateRun(ctx, id, map[string]any{"lease_owner": owner, "lease_until": until})
}

func (s *Store) RunsTimedOut(ctx context.Context, now time.Time) ([]struct {
	Run      Run
	TimeoutS int
}, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+runSelectCols+`, s.timeout_seconds FROM runs
		JOIN schedules s ON runs.schedule_id=s.id
		WHERE runs.status IN ('running','pending') AND s.timeout_seconds>0 AND runs.started_at IS NOT NULL
		AND DATE_ADD(runs.started_at, INTERVAL s.timeout_seconds SECOND) < ?`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []struct {
		Run      Run
		TimeoutS int
	}
	for rows.Next() {
		var r Run
		var pinned, timeout int
		if err := rows.Scan(&r.ID, &r.EngineRunID, &r.WorkflowID, &r.WorkflowVersionID, &r.ParentRunID, &r.ProjectID, &r.Status, &r.Error, &pinned, &r.IdempotencyKey, &r.WorkspacePath, &r.StartedAt, &r.FinishedAt, &r.CreatedAt, &timeout); err != nil {
			return nil, err
		}
		r.Pinned = pinned != 0
		out = append(out, struct {
			Run      Run
			TimeoutS int
		}{Run: r, TimeoutS: timeout})
	}
	return out, rows.Err()
}

const runSelectCols = `runs.id, runs.engine_run_id, runs.workflow_id, runs.workflow_version_id, runs.parent_run_id, runs.project_id, runs.status, runs.error, runs.pinned, runs.idempotency_key, runs.workspace_path, runs.started_at, runs.finished_at, runs.created_at`
