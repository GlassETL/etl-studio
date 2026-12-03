package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/GlassETL/etl-studio/server/internal/store"
	"github.com/GlassETL/etl-studio/server/internal/worker"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func artifactStateLabel(state string) string {
	switch state {
	case "available":
		return "可用"
	case "pending":
		return "生成中"
	case "partial":
		return "部分可用"
	case "expired":
		return "已过期"
	case "not_retained":
		return "未保留"
	case "archive_failed":
		return "归档失败"
	case "deleting":
		return "删除中"
	case "missing":
		return "缺失"
	default:
		if state == "" {
			return "未知"
		}
		return state
	}
}

func artifactStateNote(state string) string {
	switch state {
	case "expired":
		return "产物已过期，不会重新查询实时数据源来冒充历史结果"
	case "archive_failed":
		return "产物归档失败，当前结果不可用，不会重新查询实时数据源"
	case "missing", "not_retained", "deleting":
		return "产物不可用（状态：" + artifactStateLabel(state) + "），不会重新查询实时数据源"
	default:
		return ""
	}
}

func (s *Server) listProjectRuns(c *gin.Context) {
	if _, ok := s.member(c, c.Param("projectId"), "read"); !ok {
		return
	}
	items, err := s.Store.ListRuns(c.Request.Context(), c.Param("projectId"), "", 50)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "列出运行失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) listWorkflowRuns(c *gin.Context) {
	wf, ok := s.workflowAccess(c, c.Param("workflowId"), "read")
	if !ok {
		return
	}
	items, err := s.Store.ListRuns(c.Request.Context(), wf.ProjectID, wf.ID, 50)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "列出运行失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) pinRun(c *gin.Context) {
	s.setRunPin(c, true)
}

func (s *Server) unpinRun(c *gin.Context) {
	s.setRunPin(c, false)
}

func (s *Server) setRunPin(c *gin.Context, pinned bool) {
	run, ok := s.runAccess(c, "write")
	if !ok {
		return
	}
	if run.EngineRunID != nil && *run.EngineRunID != "" && run.WorkspacePath != nil && *run.WorkspacePath != "" {
		ver, err := s.Store.Version(c.Request.Context(), run.WorkflowVersionID)
		wfID := ""
		if err == nil {
			var peek struct {
				WorkflowID string `json:"workflow_id"`
			}
			_ = json.Unmarshal(ver.Definition, &peek)
			wfID = peek.WorkflowID
		}
		if err := s.Engine.RunsPin(c.Request.Context(), *run.EngineRunID, wfID, *run.WorkspacePath, pinned); err != nil {
			s.fail(c, http.StatusBadGateway, "PIN_FAILED", "引擎锁定失败："+err.Error())
			return
		}
	}
	if err := s.Store.SetPinned(c.Request.Context(), run.ID, pinned); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "保存锁定状态失败")
		return
	}
	run, _ = s.Store.Run(c.Request.Context(), run.ID)
	c.JSON(http.StatusOK, run)
}

func (s *Server) resumeRun(c *gin.Context) {
	parent, ok := s.runAccess(c, "write")
	if !ok {
		return
	}
	var req struct {
		FromNode string `json:"from_node"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.FromNode) == "" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请指定要从哪个节点恢复")
		return
	}
	if parent.EngineRunID == nil || parent.WorkspacePath == nil {
		s.fail(c, http.StatusBadRequest, "NO_CHECKPOINT", "父运行没有可用检查点，无法恢复")
		return
	}
	for _, n := range parent.Nodes {
		if n.Type != nil && strings.HasPrefix(*n.Type, "sink.") && n.Status == "succeeded" {
			s.fail(c, http.StatusConflict, "SINK_ALREADY_WRITTEN", "已有输出节点写入成功，不会自动重放外部 Sink。请按目标写入协议确认后再处理，而不是盲目重跑。")
			return
		}
	}
	ver, err := s.Store.Version(c.Request.Context(), parent.WorkflowVersionID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取工作流版本失败")
		return
	}
	run := &store.Run{
		ID: uuid.NewString(), WorkflowID: parent.WorkflowID, WorkflowVersionID: parent.WorkflowVersionID,
		ParentRunID: &parent.ID, ProjectID: parent.ProjectID, Status: "queued", CreatedAt: time.Now(),
	}
	if err := s.Store.CreateRun(c.Request.Context(), run); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建恢复运行失败")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, parent.ProjectID, "run.resume", run.ID, "ok", rid(c))
	s.Worker.StartResume(worker.ResumeJob{
		RunID: run.ID, ProjectID: parent.ProjectID, Definition: ver.Definition,
		FromNode: req.FromNode, ParentEngineRunID: *parent.EngineRunID, ParentWorkspace: *parent.WorkspacePath,
	})
	c.JSON(http.StatusCreated, run)
}
