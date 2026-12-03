package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/GlassETL/etl-studio/server/internal/store"
	"github.com/gin-gonic/gin"
)

func (s *Server) listSchedules(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "read"); !ok {
		return
	}
	items, err := s.Store.ListSchedules(c.Request.Context(), pid)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "列出调度失败")
		return
	}
	if items == nil {
		items = []store.Schedule{}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type scheduleReq struct {
	WorkflowID       string `json:"workflow_id"`
	Name             string `json:"name"`
	CronExpr         string `json:"cron_expr"`
	Timezone         string `json:"timezone"`
	Enabled          *bool  `json:"enabled"`
	VersionPolicy    string `json:"version_policy"`
	MisfirePolicy    string `json:"misfire_policy"`
	OverlapPolicy    string `json:"overlap_policy"`
	ConcurrencyLimit int    `json:"concurrency_limit"`
	TimeoutSeconds   int    `json:"timeout_seconds"`
	Dependencies     []struct {
		DependsOnType string `json:"depends_on_type"`
		DependsOnID   string `json:"depends_on_id"`
	} `json:"dependencies"`
}

func (s *Server) parseDeps(req scheduleReq) []store.ScheduleDep {
	var deps []store.ScheduleDep
	for _, d := range req.Dependencies {
		typ := strings.TrimSpace(d.DependsOnType)
		id := strings.TrimSpace(d.DependsOnID)
		if typ == "" || id == "" {
			continue
		}
		if typ != "dataset" && typ != "schedule" {
			continue
		}
		deps = append(deps, store.ScheduleDep{DependsOnType: typ, DependsOnID: id})
	}
	return deps
}

func (s *Server) createSchedule(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "write"); !ok {
		return
	}
	var req scheduleReq
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.WorkflowID) == "" || strings.TrimSpace(req.CronExpr) == "" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请填写名称、工作流和 Cron 表达式")
		return
	}
	wf, err := s.Store.Workflow(c.Request.Context(), req.WorkflowID)
	if err != nil || wf.ProjectID != pid {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "找不到工作流或不属于本项目")
		return
	}
	tz := strings.TrimSpace(req.Timezone)
	if tz == "" {
		tz = "Asia/Shanghai"
	}
	if _, err := cronNext(req.CronExpr, tz, time.Now()); err != nil {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	mf := req.MisfirePolicy
	if mf != "run_once" {
		mf = "skip"
	}
	ov := req.OverlapPolicy
	if ov != "queue" {
		ov = "skip"
	}
	next, err := firstFuture(req.CronExpr, tz, time.Now())
	if err != nil {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	sch := &store.Schedule{
		ProjectID: pid, WorkflowID: wf.ID, Name: strings.TrimSpace(req.Name),
		CronExpr: strings.TrimSpace(req.CronExpr), Timezone: tz, Enabled: enabled,
		VersionPolicy: "published", MisfirePolicy: mf, OverlapPolicy: ov,
		ConcurrencyLimit: req.ConcurrencyLimit, TimeoutSeconds: req.TimeoutSeconds,
		NextRunAt: &next,
	}
	deps := s.parseDeps(req)
	if err := s.Store.CreateSchedule(c.Request.Context(), sch); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建调度失败")
		return
	}
	if err := s.wouldCreateCycle(c.Request.Context(), sch.ID, deps); err != nil {
		_ = s.Store.DeleteSchedule(c.Request.Context(), sch.ID)
		s.fail(c, http.StatusBadRequest, "CYCLE_DETECTED", err.Error())
		return
	}
	_ = s.Store.ReplaceScheduleDeps(c.Request.Context(), sch.ID, deps)
	out, _ := s.Store.Schedule(c.Request.Context(), sch.ID)
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, pid, "schedule.create", sch.ID, "ok", rid(c))
	c.JSON(http.StatusCreated, out)
}

func (s *Server) scheduleAccess(c *gin.Context, need string) (*store.Schedule, bool) {
	sch, err := s.Store.Schedule(c.Request.Context(), c.Param("scheduleId"))
	if err != nil {
		s.fail(c, http.StatusNotFound, "NOT_FOUND", "找不到调度")
		return nil, false
	}
	if _, ok := s.member(c, sch.ProjectID, need); !ok {
		return nil, false
	}
	return sch, true
}

func (s *Server) getSchedule(c *gin.Context) {
	sch, ok := s.scheduleAccess(c, "read")
	if !ok {
		return
	}
	c.JSON(http.StatusOK, sch)
}

func (s *Server) updateSchedule(c *gin.Context) {
	sch, ok := s.scheduleAccess(c, "write")
	if !ok {
		return
	}
	var req scheduleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请求无效")
		return
	}
	fields := map[string]any{}
	if strings.TrimSpace(req.Name) != "" {
		fields["name"] = strings.TrimSpace(req.Name)
	}
	tz := sch.Timezone
	expr := sch.CronExpr
	if strings.TrimSpace(req.Timezone) != "" {
		tz = strings.TrimSpace(req.Timezone)
		fields["timezone"] = tz
	}
	if strings.TrimSpace(req.CronExpr) != "" {
		expr = strings.TrimSpace(req.CronExpr)
		fields["cron_expr"] = expr
	}
	if _, err := cronNext(expr, tz, time.Now()); err != nil {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	if req.Enabled != nil {
		fields["enabled"] = boolToInt(*req.Enabled)
	}
	if req.MisfirePolicy == "skip" || req.MisfirePolicy == "run_once" {
		fields["misfire_policy"] = req.MisfirePolicy
	}
	if req.OverlapPolicy == "skip" || req.OverlapPolicy == "queue" {
		fields["overlap_policy"] = req.OverlapPolicy
	}
	if req.ConcurrencyLimit > 0 {
		fields["concurrency_limit"] = req.ConcurrencyLimit
	}
	if req.TimeoutSeconds >= 0 && req.TimeoutSeconds != sch.TimeoutSeconds {
		fields["timeout_seconds"] = req.TimeoutSeconds
	}
	if strings.TrimSpace(req.CronExpr) != "" || strings.TrimSpace(req.Timezone) != "" {
		next, err := firstFuture(expr, tz, time.Now())
		if err != nil {
			s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
			return
		}
		fields["next_run_at"] = next
	}
	if err := s.Store.UpdateSchedule(c.Request.Context(), sch.ID, fields); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "更新调度失败")
		return
	}
	if req.Dependencies != nil {
		deps := s.parseDeps(req)
		if err := s.wouldCreateCycle(c.Request.Context(), sch.ID, deps); err != nil {
			s.fail(c, http.StatusBadRequest, "CYCLE_DETECTED", err.Error())
			return
		}
		_ = s.Store.ReplaceScheduleDeps(c.Request.Context(), sch.ID, deps)
	}
	out, _ := s.Store.Schedule(c.Request.Context(), sch.ID)
	c.JSON(http.StatusOK, out)
}

func (s *Server) deleteSchedule(c *gin.Context) {
	sch, ok := s.scheduleAccess(c, "write")
	if !ok {
		return
	}
	_ = s.Store.DeleteSchedule(c.Request.Context(), sch.ID)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) triggerSchedule(c *gin.Context) {
	sch, ok := s.scheduleAccess(c, "write")
	if !ok {
		return
	}
	now := time.Now()
	run, reason, err := s.dispatchSchedule(c.Request.Context(), *sch, "manual", "manual:"+now.UTC().Format("2006-01-02T15:04:05.000Z"), now)
	if err != nil {
		s.fail(c, http.StatusBadRequest, "TRIGGER_FAILED", err.Error())
		return
	}
	if run == nil {
		s.fail(c, http.StatusConflict, "OVERLAP", "已有运行未结束，按重叠策略跳过本次手动触发")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"run": run, "reason": reason})
}
