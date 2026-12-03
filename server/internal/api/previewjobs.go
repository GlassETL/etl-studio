package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/GlassETL/etl-studio/server/internal/store"
	"github.com/gin-gonic/gin"
)

const (
	previewSampleLimit = 100
	previewFullLimit   = 1000
	previewDefaultTO   = 30 * time.Second
)

func previewModeMeta(mode string) (label, warning string) {
	if mode == "full" {
		return "完整预览", "完整预览可能扫描全部输入，已限制执行时间、内存与返回行数。关联与聚合以本次快照为准。"
	}
	return "样例预览", "这是样例预览，只取部分行。关联与聚合结果可能与完整数据不一致，不能当作最终结果。"
}

func normalizePreviewMode(mode string) string {
	if strings.EqualFold(mode, "full") || mode == "完整" || mode == "完整预览" {
		return "full"
	}
	return "sample"
}

func previewCap(mode string, want int) int {
	max := previewSampleLimit
	if mode == "full" {
		max = previewFullLimit
	}
	if want <= 0 {
		return max
	}
	if want > max {
		return max
	}
	return want
}

func (s *Server) createEditPreview(c *gin.Context) {
	wf, ok := s.workflowAccess(c, c.Param("workflowId"), "read")
	if !ok {
		return
	}
	var req struct {
		NodeID    string `json:"node_id"`
		Port      string `json:"port"`
		Mode      string `json:"mode"`
		Limit     int    `json:"limit"`
		TimeoutMs int    `json:"timeout_ms"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.NodeID) == "" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请指定要预览的节点")
		return
	}
	d, err := s.Store.Draft(c.Request.Context(), wf.ID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取草稿失败")
		return
	}
	mode := normalizePreviewMode(req.Mode)
	limit := previewCap(mode, req.Limit)
	job := &store.PreviewJob{
		ProjectID:   wf.ProjectID,
		WorkflowID:  &wf.ID,
		Kind:        "edit",
		NodeID:      req.NodeID,
		Port:        strings.TrimSpace(req.Port),
		Mode:        mode,
		Status:      "queued",
		ResultLimit: limit,
		CreatedBy:   currentUser(c).ID,
	}
	if job.Port == "" {
		job.Port = "out"
	}
	if err := s.Store.CreatePreview(c.Request.Context(), job); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建预览任务失败")
		return
	}
	to := previewDefaultTO
	if req.TimeoutMs > 0 {
		to = time.Duration(req.TimeoutMs) * time.Millisecond
	}
	go s.runEditPreview(job.ID, wf.ProjectID, d.Definition, to)
	c.JSON(http.StatusAccepted, s.previewJSON(job, 0, 0, nil))
}

func (s *Server) createHistoricalPreview(c *gin.Context) {
	run, ok := s.runAccess(c, "read")
	if !ok {
		return
	}
	var req struct {
		Mode      string `json:"mode"`
		Limit     int    `json:"limit"`
		TimeoutMs int    `json:"timeout_ms"`
	}
	_ = c.ShouldBindJSON(&req)
	mode := normalizePreviewMode(req.Mode)
	limit := previewCap(mode, req.Limit)
	nodeID := c.Param("nodeId")
	port := c.Param("port")
	if port == "" {
		port = "out"
	}
	job := &store.PreviewJob{
		ProjectID:   run.ProjectID,
		WorkflowID:  &run.WorkflowID,
		RunID:       &run.ID,
		Kind:        "historical",
		NodeID:      nodeID,
		Port:        port,
		Mode:        mode,
		Status:      "queued",
		ResultLimit: limit,
		CreatedBy:   currentUser(c).ID,
	}
	if err := s.Store.CreatePreview(c.Request.Context(), job); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建历史预览任务失败")
		return
	}
	to := previewDefaultTO
	if req.TimeoutMs > 0 {
		to = time.Duration(req.TimeoutMs) * time.Millisecond
	}
	go s.runHistoricalPreview(job.ID, run.ID, to)
	c.JSON(http.StatusAccepted, s.previewJSON(job, 0, 0, nil))
}

func (s *Server) getPreview(c *gin.Context) {
	job, ok := s.previewAccess(c, c.Param("previewId"), "read")
	if !ok {
		return
	}
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "0"))
	if limit <= 0 {
		limit = job.ResultLimit
	}
	if limit > previewFullLimit {
		limit = previewFullLimit
	}
	if offset < 0 {
		offset = 0
	}
	page, total := pageRows(job.Rows, offset, limit)
	c.JSON(http.StatusOK, s.previewJSON(job, offset, limit, page))
	_ = total
}

func (s *Server) cancelPreview(c *gin.Context) {
	job, ok := s.previewAccess(c, c.Param("previewId"), "write")
	if !ok {
		return
	}
	if job.Status == "succeeded" || job.Status == "failed" || job.Status == "canceled" {
		c.JSON(http.StatusOK, s.previewJSON(job, 0, 0, nil))
		return
	}
	if v, ok := s.previewCancels.Load(job.ID); ok {
		if cancel, ok := v.(context.CancelFunc); ok {
			cancel()
		}
	}
	msg := "预览已取消"
	now := time.Now()
	_ = s.Store.UpdatePreview(c.Request.Context(), job.ID, map[string]any{"status": "canceled", "error": msg, "finished_at": now})
	job.Status = "canceled"
	job.Error = &msg
	job.FinishedAt = &now
	c.JSON(http.StatusOK, s.previewJSON(job, 0, 0, nil))
}

func (s *Server) previewAccess(c *gin.Context, id, need string) (*store.PreviewJob, bool) {
	job, err := s.Store.Preview(c.Request.Context(), id)
	if err != nil || job == nil {
		s.fail(c, http.StatusNotFound, "NOT_FOUND", "找不到预览任务")
		return nil, false
	}
	if _, ok := s.member(c, job.ProjectID, need); !ok {
		return nil, false
	}
	return job, true
}

func (s *Server) previewJSON(job *store.PreviewJob, offset, limit int, rows []map[string]any) gin.H {
	label, warning := previewModeMeta(job.Mode)
	out := gin.H{
		"id":              job.ID,
		"kind":            job.Kind,
		"status":          job.Status,
		"mode":            job.Mode,
		"mode_label":      label,
		"warning":         warning,
		"node_id":         job.NodeID,
		"port":            job.Port,
		"row_count":       job.RowCount,
		"truncated":       job.Truncated,
		"offset":          offset,
		"limit":           limit,
		"result_limit":    job.ResultLimit,
		"schema":          nil,
		"rows":            rows,
		"error":           job.Error,
		"created_at":      job.CreatedAt,
		"started_at":      job.StartedAt,
		"finished_at":     job.FinishedAt,
		"source":          sourceOf(job.Kind),
		"pagination":      "snapshot",
		"pagination_note": "分页读取本次预览快照，不会重新查询实时数据源。无额外稳定排序时按引擎返回顺序切片。",
	}
	if len(job.Schema) > 0 {
		var sch any
		if json.Unmarshal(job.Schema, &sch) == nil {
			out["schema"] = sch
		}
	}
	if rows == nil {
		out["rows"] = []any{}
	}
	return out
}

func sourceOf(kind string) string {
	if kind == "historical" {
		return "run_artifact"
	}
	return "edit_preview"
}

func pageRows(raw json.RawMessage, offset, limit int) ([]map[string]any, int) {
	var all []map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &all)
	}
	total := len(all)
	if offset > total {
		return []map[string]any{}, total
	}
	end := offset + limit
	if limit <= 0 || end > total {
		end = total
	}
	if offset < 0 {
		offset = 0
	}
	return all[offset:end], total
}

func (s *Server) runEditPreview(jobID, projectID string, definition json.RawMessage, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	s.previewCancels.Store(jobID, cancel)
	defer func() {
		cancel()
		s.previewCancels.Delete(jobID)
	}()
	now := time.Now()
	_ = s.Store.UpdatePreview(ctx, jobID, map[string]any{"status": "running", "started_at": now})
	if err := unsupportedLiveSources(definition); err != nil {
		s.failPreview(jobID, err.Error())
		return
	}
	if err := ctx.Err(); err != nil {
		s.finishPreviewCancel(jobID, err)
		return
	}
	dir := filepath.Join(s.Cfg.DataDir, "previews", jobID)
	src := filepath.Join(dir, "src")
	ws := filepath.Join(dir, "workspace")
	_ = os.MkdirAll(src, 0o750)
	_ = os.MkdirAll(ws, 0o750)
	if root := s.filesDir(projectID); root != "" {
		_ = copyDir(root, src)
	}
	wfPath := filepath.Join(src, "workflow.json")
	if err := os.WriteFile(wfPath, append(append([]byte{}, definition...), '\n'), 0o640); err != nil {
		s.failPreview(jobID, "写入预览工作流失败："+err.Error())
		return
	}
	job, err := s.Store.Preview(ctx, jobID)
	if err != nil {
		s.failPreview(jobID, "读取预览任务失败")
		return
	}
	raw, msg, err := s.Engine.Preview(ctx, wfPath, job.NodeID, job.Port, job.ResultLimit, ws, []string{src, ws}, nil)
	if ctx.Err() != nil {
		s.finishPreviewCancel(jobID, ctx.Err())
		return
	}
	if err != nil {
		if msg == "" {
			msg = err.Error()
		}
		s.failPreview(jobID, msg)
		return
	}
	s.saveEnginePreview(jobID, raw, "edit_preview")
}

func (s *Server) runHistoricalPreview(jobID, studioRunID string, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	s.previewCancels.Store(jobID, cancel)
	defer func() {
		cancel()
		s.previewCancels.Delete(jobID)
	}()
	now := time.Now()
	_ = s.Store.UpdatePreview(ctx, jobID, map[string]any{"status": "running", "started_at": now})
	run, err := s.Store.Run(ctx, studioRunID)
	if err != nil || run == nil {
		s.failPreview(jobID, "找不到运行，无法做历史预览")
		return
	}
	if run.EngineRunID == nil || *run.EngineRunID == "" {
		s.failPreview(jobID, "该运行还没有引擎运行编号，无法读取历史产物")
		return
	}
	if run.WorkspacePath == nil || *run.WorkspacePath == "" {
		s.failPreview(jobID, "该运行没有工作目录，无法读取历史产物，不会重新查询实时数据源")
		return
	}
	ver, err := s.Store.Version(ctx, run.WorkflowVersionID)
	if err != nil {
		s.failPreview(jobID, "读取运行绑定的工作流版本失败")
		return
	}
	var peek struct {
		WorkflowID string `json:"workflow_id"`
	}
	_ = json.Unmarshal(ver.Definition, &peek)
	job, err := s.Store.Preview(ctx, jobID)
	if err != nil {
		s.failPreview(jobID, "读取预览任务失败")
		return
	}
	raw, msg, err := s.Engine.RunsPreview(ctx, *run.EngineRunID, peek.WorkflowID, job.NodeID, job.Port, job.ResultLimit, *run.WorkspacePath)
	if ctx.Err() != nil {
		s.finishPreviewCancel(jobID, ctx.Err())
		return
	}
	if err != nil {
		if msg == "" {
			msg = err.Error()
		}
		if !strings.Contains(msg, "不会重新查询") {
			msg = msg + "。历史预览只读取已提交产物，不会重新查询实时数据源。"
		}
		s.failPreview(jobID, msg)
		return
	}
	s.saveEnginePreview(jobID, raw, "run_artifact")
}

func (s *Server) saveEnginePreview(jobID string, raw json.RawMessage, _ string) {
	var parsed struct {
		Schema    json.RawMessage `json:"schema"`
		Rows      json.RawMessage `json:"rows"`
		RowCount  *int64          `json:"row_count"`
		Truncated bool            `json:"truncated"`
		Limit     int             `json:"limit"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		s.failPreview(jobID, "引擎预览结果无法解析")
		return
	}
	now := time.Now()
	fields := map[string]any{
		"status":      "succeeded",
		"schema_json": []byte(parsed.Schema),
		"rows_json":   []byte(parsed.Rows),
		"truncated":   boolToInt(parsed.Truncated),
		"finished_at": now,
	}
	if parsed.RowCount != nil {
		fields["row_count"] = *parsed.RowCount
	} else if len(parsed.Rows) > 0 {
		var rows []any
		if json.Unmarshal(parsed.Rows, &rows) == nil {
			fields["row_count"] = int64(len(rows))
		}
	}
	_ = s.Store.UpdatePreview(context.Background(), jobID, fields)
}

func (s *Server) failPreview(jobID, msg string) {
	now := time.Now()
	_ = s.Store.UpdatePreview(context.Background(), jobID, map[string]any{"status": "failed", "error": msg, "finished_at": now})
}

func (s *Server) finishPreviewCancel(jobID string, err error) {
	now := time.Now()
	msg := "预览已取消"
	if errors.Is(err, context.DeadlineExceeded) {
		msg = "预览已超时并取消，不会继续查询数据源"
	}
	// If a user cancel already wrote canceled, keep it.
	job, _ := s.Store.Preview(context.Background(), jobID)
	if job != nil && job.Status == "canceled" {
		return
	}
	_ = s.Store.UpdatePreview(context.Background(), jobID, map[string]any{"status": "canceled", "error": msg, "finished_at": now})
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func unsupportedLiveSources(definition json.RawMessage) error {
	var def struct {
		Nodes []struct {
			Type string `json:"type"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(definition, &def); err != nil {
		return errors.New("工作流定义无效")
	}
	for _, n := range def.Nodes {
		switch n.Type {
		case "source.mysql", "source.mongodb", "source.feishu_bitable", "source.feishu_sheet":
			return errors.New("引擎编辑预览暂不支持带连接凭据的 " + n.Type + "（CLI 尚无 --connections），不会伪装成功。请改用文件源预览，或在数据中心查看已验证的连接预览")
		}
	}
	return nil
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}
