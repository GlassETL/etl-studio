package api

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/GlassETL/etl-studio/server/internal/store"
	"github.com/GlassETL/etl-studio/server/internal/worker"
	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
)

const staleLeaseMessage = "工作进程失联，未自动重放 Sink。如需继续请使用恢复，并确认目标写入协议。"
const timeoutMessage = "已超过调度超时时间，已取消。未自动重放 Sink。"
const leaseTTL = 30 * time.Second

func cronNext(expr, tz string, after time.Time) (time.Time, error) {
	if strings.TrimSpace(tz) == "" {
		tz = "Asia/Shanghai"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, fmt.Errorf("时区无效：%s", tz)
	}
	p := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	sch, err := p.Parse(expr)
	if err != nil {
		return time.Time{}, fmt.Errorf("Cron 表达式无效，请使用标准五段式（分 时 日 月 星期）")
	}
	return sch.Next(after.In(loc)), nil
}

func slotKey(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

func firstFuture(expr, tz string, after time.Time) (time.Time, error) {
	n, err := cronNext(expr, tz, after)
	if err != nil {
		return time.Time{}, err
	}
	for !n.After(after) {
		n2, err := cronNext(expr, tz, n)
		if err != nil {
			return time.Time{}, err
		}
		if !n2.After(n) {
			return time.Time{}, fmt.Errorf("无法计算下次运行时间")
		}
		n = n2
	}
	return n, nil
}

func (s *Server) StartBackground(ctx context.Context) {
	s.RecoverStaleRuns(ctx, time.Now())
	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-tick.C:
				s.Tick(ctx, now)
			}
		}
	}()
}

func (s *Server) RecoverStaleRuns(ctx context.Context, now time.Time) int {
	n, _ := s.Store.RecoverOrphanedRunning(ctx, now, staleLeaseMessage)
	return n
}

func (s *Server) RecoverExpiredLeases(ctx context.Context, now time.Time) int {
	n, _ := s.Store.RecoverExpiredLeases(ctx, now, staleLeaseMessage)
	return n
}

func (s *Server) Tick(ctx context.Context, now time.Time) {
	_, _ = s.Store.RecoverExpiredLeases(ctx, now, staleLeaseMessage)
	s.cancelTimedOut(ctx, now)
	s.fireDueSchedules(ctx, now)
	s.startQueued(ctx)
}

func (s *Server) cancelTimedOut(ctx context.Context, now time.Time) {
	items, err := s.Store.RunsTimedOut(ctx, now)
	if err != nil {
		return
	}
	for _, it := range items {
		_ = s.Store.UpdateRun(ctx, it.Run.ID, map[string]any{"status": "canceled", "finished_at": now, "error": timeoutMessage})
	}
}

func (s *Server) fireDueSchedules(ctx context.Context, now time.Time) {
	items, err := s.Store.AllEnabledSchedules(ctx)
	if err != nil {
		return
	}
	for i := range items {
		sch := items[i]
		slot, next, skip, err := dueSlot(sch, now)
		if err != nil {
			reason := err.Error()
			_ = s.Store.UpdateSchedule(ctx, sch.ID, map[string]any{"last_skip_reason": reason})
			continue
		}
		if next.IsZero() {
			continue
		}
		if slot != nil {
			_, _, _ = s.dispatchSchedule(ctx, sch, "schedule", slotKey(*slot), now)
		} else if skip != "" {
			_ = s.Store.UpdateSchedule(ctx, sch.ID, map[string]any{"last_skip_reason": skip, "next_run_at": next})
			continue
		}
		_ = s.Store.UpdateSchedule(ctx, sch.ID, map[string]any{"next_run_at": next})
	}
}

// dueSlot returns the slot to fire (if any), the next pointer, and a misfire skip reason.
func dueSlot(sch store.Schedule, now time.Time) (slot *time.Time, next time.Time, skip string, err error) {
	if sch.NextRunAt == nil {
		n, err := firstFuture(sch.CronExpr, sch.Timezone, now)
		return nil, n, "", err
	}
	if sch.NextRunAt.After(now) {
		return nil, *sch.NextRunAt, "", nil
	}
	slotTime := *sch.NextRunAt
	following, err := firstFuture(sch.CronExpr, sch.Timezone, slotTime)
	if err != nil {
		return nil, time.Time{}, "", err
	}
	if !following.After(now) && sch.MisfirePolicy == "skip" {
		n, err := firstFuture(sch.CronExpr, sch.Timezone, now)
		return nil, n, "错过的调度窗口已跳过（misfire=skip），不会补跑历史次数", err
	}
	// run_once or a single due window: fire this slot, then jump to the next future after now
	n, err := firstFuture(sch.CronExpr, sch.Timezone, now)
	if err != nil {
		n = following
	}
	return &slotTime, n, "", nil
}

func (s *Server) dispatchSchedule(ctx context.Context, sch store.Schedule, source, slot string, now time.Time) (*store.Run, string, error) {
	key := "schedule:" + sch.ID + ":" + slot
	if existing, err := s.Store.RunByIdempotency(ctx, sch.WorkflowID, key); err == nil && existing != nil {
		return existing, "duplicate", nil
	}
	active, err := s.Store.CountActiveRuns(ctx, sch.WorkflowID, false)
	if err != nil {
		return nil, "", err
	}
	if active >= sch.ConcurrencyLimit && sch.OverlapPolicy != "queue" {
		_ = s.Store.UpdateSchedule(ctx, sch.ID, map[string]any{"last_slot": slot, "last_skip_reason": "已有运行未结束，按重叠策略跳过本次"})
		return nil, "overlap", nil
	}
	wf, err := s.Store.Workflow(ctx, sch.WorkflowID)
	if err != nil {
		return nil, "", fmt.Errorf("找不到工作流")
	}
	if wf.PublishedVersionID == nil {
		_ = s.Store.UpdateSchedule(ctx, sch.ID, map[string]any{"last_skip_reason": "工作流还没有已发布版本，不会执行草稿"})
		return nil, "no_version", fmt.Errorf("工作流还没有已发布版本")
	}
	ver, err := s.Store.Version(ctx, *wf.PublishedVersionID)
	if err != nil {
		return nil, "", err
	}
	status := "pending"
	if active >= sch.ConcurrencyLimit && sch.OverlapPolicy == "queue" {
		status = "queued"
	}
	run := &store.Run{
		ID:                uuid.NewString(),
		WorkflowID:        wf.ID,
		WorkflowVersionID: ver.ID,
		ProjectID:         wf.ProjectID,
		Status:            status,
		CreatedAt:         now,
	}
	run.IdempotencyKey = &key
	if err := s.Store.CreateRun(ctx, run); err != nil {
		if existing, e2 := s.Store.RunByIdempotency(ctx, sch.WorkflowID, key); e2 == nil && existing != nil {
			return existing, "duplicate", nil
		}
		return nil, "", err
	}
	_ = s.Store.UpdateRun(ctx, run.ID, map[string]any{"trigger_source": source, "schedule_id": sch.ID, "scheduled_slot": slot})
	_ = s.Store.UpdateSchedule(ctx, sch.ID, map[string]any{"last_slot": slot, "last_skip_reason": nil})
	s.recordRunInputs(ctx, run)
	if status != "queued" {
		s.startRun(ctx, run, ver.Definition, now)
	}
	return run, status, nil
}

func (s *Server) startRun(ctx context.Context, run *store.Run, def []byte, now time.Time) {
	until := now.Add(leaseTTL)
	_ = s.Store.SetRunLease(ctx, run.ID, "studio-worker", until)
	if run.Status == "queued" {
		_ = s.Store.UpdateRun(ctx, run.ID, map[string]any{"status": "pending"})
	}
	s.Worker.Start(worker.Job{RunID: run.ID, ProjectID: run.ProjectID, Definition: def})
}

func (s *Server) startQueued(ctx context.Context) {
	items, err := s.Store.ListQueuedRuns(ctx)
	if err != nil {
		return
	}
	for i := range items {
		run := items[i]
		running, err := s.Store.CountActiveRuns(ctx, run.WorkflowID, true)
		if err != nil {
			continue
		}
		limit := 1
		// best-effort: if this queued run has a schedule, honor its limit
		// CountActiveRuns(runningOnly) must be < limit
		if running >= limit {
			continue
		}
		ver, err := s.Store.Version(ctx, run.WorkflowVersionID)
		if err != nil {
			continue
		}
		s.startRun(ctx, &run, ver.Definition, time.Now())
	}
}

func (s *Server) onDatasetPublished(ctx context.Context, datasetID, versionID string) {
	items, err := s.Store.SchedulesDependingOn(ctx, "dataset", datasetID)
	if err != nil {
		return
	}
	now := time.Now()
	for _, sch := range items {
		_, _, _ = s.dispatchSchedule(ctx, sch, "dependency", "publish:"+versionID, now)
	}
}

func (s *Server) wouldCreateCycle(ctx context.Context, scheduleID string, deps []store.ScheduleDep) error {
	// graph: schedule -> schedule dependencies
	all, _ := s.Store.AllScheduleDeps(ctx)
	adj := map[string][]string{}
	for _, d := range all {
		if d.DependsOnType == "schedule" && d.ScheduleID != scheduleID {
			adj[d.ScheduleID] = append(adj[d.ScheduleID], d.DependsOnID)
		}
	}
	for _, d := range deps {
		if d.DependsOnType != "schedule" {
			continue
		}
		if d.DependsOnID == scheduleID {
			return fmt.Errorf("不能把调度依赖到自身")
		}
		adj[scheduleID] = append(adj[scheduleID], d.DependsOnID)
	}
	var walk func(id string, seen map[string]bool) bool
	walk = func(id string, seen map[string]bool) bool {
		if seen[id] {
			return id == scheduleID
		}
		seen[id] = true
		for _, n := range adj[id] {
			if n == scheduleID || walk(n, seen) {
				return true
			}
		}
		return false
	}
	if walk(scheduleID, map[string]bool{}) {
		return fmt.Errorf("检测到循环依赖，已拒绝保存")
	}
	return nil
}
