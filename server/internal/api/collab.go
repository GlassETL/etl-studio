package api

import (
	"net/http"
	"strings"

	"github.com/GlassETL/etl-studio/server/internal/store"
	"github.com/gin-gonic/gin"
)

func validRole(role string) bool {
	switch role {
	case "admin", "editor", "viewer":
		return true
	default:
		return false
	}
}

func (s *Server) listMembers(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "read"); !ok {
		return
	}
	items, err := s.Store.ListMembers(c.Request.Context(), pid)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "列出成员失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) addMember(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "admin"); !ok {
		return
	}
	var req struct {
		Username string `json:"username"`
		Role     string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Username) == "" || !validRole(req.Role) {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请提供已有用户名，角色须为 admin、editor 或 viewer")
		return
	}
	u, err := s.Store.UserByName(c.Request.Context(), strings.TrimSpace(req.Username))
	if err != nil {
		s.fail(c, http.StatusNotFound, "NOT_FOUND", "找不到该用户，请先让对方注册")
		return
	}
	if u.ID == currentUser(c).ID {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "不能通过此接口修改自己的角色")
		return
	}
	if err := s.Store.AddMember(c.Request.Context(), pid, u.ID, req.Role); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "添加成员失败")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, pid, "member.add", u.ID, "ok", rid(c))
	items, _ := s.Store.ListMembers(c.Request.Context(), pid)
	c.JSON(http.StatusCreated, gin.H{"items": items})
}

func (s *Server) updateMember(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "admin"); !ok {
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !validRole(req.Role) {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "角色须为 admin、editor 或 viewer")
		return
	}
	uid := c.Param("userId")
	proj, _ := s.Store.Project(c.Request.Context(), pid)
	if proj != nil && proj.OwnerID == uid {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "不能更改项目所有者的角色")
		return
	}
	if err := s.Store.UpdateMemberRole(c.Request.Context(), pid, uid, req.Role); err != nil {
		s.fail(c, http.StatusNotFound, "NOT_FOUND", "找不到该成员")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, pid, "member.update", uid, "ok", rid(c))
	items, _ := s.Store.ListMembers(c.Request.Context(), pid)
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) removeMember(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "admin"); !ok {
		return
	}
	uid := c.Param("userId")
	proj, _ := s.Store.Project(c.Request.Context(), pid)
	if proj != nil && proj.OwnerID == uid {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "不能移除项目所有者")
		return
	}
	_ = s.Store.RemoveMember(c.Request.Context(), pid, uid)
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, pid, "member.remove", uid, "ok", rid(c))
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) listAudit(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "read"); !ok {
		return
	}
	items, err := s.Store.ListAudit(c.Request.Context(), pid, 100)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取审计失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) restoreVersionToDraft(c *gin.Context) {
	wf, ok := s.workflowAccess(c, c.Param("workflowId"), "write")
	if !ok {
		return
	}
	var req struct {
		Revision int `json:"revision"`
	}
	_ = c.ShouldBindJSON(&req)
	ver, err := s.Store.Version(c.Request.Context(), c.Param("versionId"))
	if err != nil || ver.WorkflowID != wf.ID {
		s.fail(c, http.StatusNotFound, "NOT_FOUND", "找不到该版本")
		return
	}
	d, err := s.Store.Draft(c.Request.Context(), wf.ID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取草稿失败")
		return
	}
	expected := req.Revision
	if expected == 0 {
		expected = d.Revision
	}
	out, err := s.Store.UpdateDraft(c.Request.Context(), wf.ID, expected, ver.Definition, ver.Layout, "")
	if err != nil {
		if err == store.ErrConflict {
			s.fail(c, http.StatusConflict, "REVISION_CONFLICT", "草稿已被他人更新，请重新加载后再回滚")
			return
		}
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "回滚到草稿失败")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, wf.ProjectID, "workflow.version.restore", ver.ID, "ok", rid(c))
	c.JSON(http.StatusOK, gin.H{"draft": out, "message": "已把该历史版本写入草稿（新修订），已发布版本和历史运行不会被改写"})
}
