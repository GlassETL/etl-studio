package api

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/GlassETL/etl-studio/server/internal/config"
	"github.com/GlassETL/etl-studio/server/internal/enginecli"
	"github.com/GlassETL/etl-studio/server/internal/store"
	"github.com/GlassETL/etl-studio/server/internal/vault"
	"github.com/GlassETL/etl-studio/server/internal/worker"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const cookieName = "studio_session"

type Server struct {
	Cfg            config.Config
	Store          *store.Store
	Engine         *enginecli.Client
	Worker         *worker.Runner
	Vault          *vault.Store
	EngineOK       error
	previewCancels sync.Map
}

func New(cfg config.Config, st *store.Store) *Server {
	eng := &enginecli.Client{Bin: cfg.EngineBin}
	s := &Server{Cfg: cfg, Store: st, Engine: eng}
	s.EngineOK = func() error {
		if _, err := os.Stat(cfg.EngineBin); err != nil {
			return err
		}
		return nil
	}()
	v, err := vault.New(filepath.Join(cfg.DataDir, "secrets"))
	if err != nil {
		panic("初始化密钥目录失败: " + err.Error())
	}
	s.Vault = v
	s.Worker = &worker.Runner{
		Store:   st,
		Engine:  eng,
		DataDir: cfg.DataDir,
		FilesRoot: func(projectID string) string {
			return filepath.Join(cfg.DataDir, "files", projectID)
		},
	}
	return s
}

func (s *Server) Router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), s.requestID, s.cors, s.securityHeaders)
	_ = r.SetTrustedProxies(nil)

	v1 := r.Group("/api/v1")
	v1.GET("/health", s.health)
	v1.POST("/auth/login", s.login)

	auth := v1.Group("")
	auth.Use(s.requireAuth)
	auth.POST("/auth/logout", s.logout)
	auth.GET("/auth/me", s.me)
	auth.GET("/nodes", s.listNodes)
	auth.GET("/nodes/:type/versions/:version", s.getNode)
	auth.GET("/projects", s.listProjects)
	auth.POST("/projects", s.createProject)
	auth.GET("/projects/:projectId", s.getProject)
	auth.GET("/projects/:projectId/files", s.listFiles)
	auth.POST("/projects/:projectId/files", s.putFile)
	auth.GET("/connection-types", s.listConnectionTypes)
	auth.GET("/dataset-types", s.listDatasetTypes)
	auth.GET("/projects/:projectId/connections", s.listConnections)
	auth.POST("/projects/:projectId/connections", s.createConnection)
	auth.GET("/connections/:connectionId", s.getConnection)
	auth.PUT("/connections/:connectionId", s.updateConnection)
	auth.POST("/connections/:connectionId/test", s.testConnection)
	auth.GET("/connections/:connectionId/resources", s.listResources)
	auth.GET("/projects/:projectId/datasets", s.listDatasets)
	auth.POST("/projects/:projectId/datasets", s.createDataset)
	auth.GET("/datasets/:datasetId", s.getDataset)
	auth.GET("/datasets/:datasetId/schema", s.datasetSchema)
	auth.POST("/datasets/:datasetId/preview", s.datasetPreview)
	auth.GET("/datasets/:datasetId/versions", s.listDatasetVersions)
	auth.POST("/datasets/:datasetId/publish", s.publishDatasetVersion)
	auth.GET("/workflows/:workflowId/bindings", s.listBindings)
	auth.POST("/workflows/:workflowId/bindings", s.upsertBinding)
	auth.POST("/bindings/:bindingId/resolve", s.resolveBinding)
	auth.POST("/projects/:projectId/artifacts/prune/plan", s.createPrunePlan)
	auth.POST("/projects/:projectId/artifacts/prune", s.applyPrunePlan)
	auth.GET("/projects/:projectId/members", s.listMembers)
	auth.POST("/projects/:projectId/members", s.addMember)
	auth.PATCH("/projects/:projectId/members/:userId", s.updateMember)
	auth.DELETE("/projects/:projectId/members/:userId", s.removeMember)
	auth.GET("/projects/:projectId/audit", s.listAudit)
	auth.POST("/workflows/:workflowId/versions/:versionId/restore", s.restoreVersionToDraft)
	auth.GET("/projects/:projectId/lineage", s.projectLineage)
	auth.GET("/projects/:projectId/impact", s.assetImpact)
	auth.GET("/integrations/openmetadata", s.openMetadataStatus)
	auth.GET("/projects/:projectId/schedules", s.listSchedules)
	auth.POST("/projects/:projectId/schedules", s.createSchedule)
	auth.GET("/schedules/:scheduleId", s.getSchedule)
	auth.PATCH("/schedules/:scheduleId", s.updateSchedule)
	auth.DELETE("/schedules/:scheduleId", s.deleteSchedule)
	auth.POST("/schedules/:scheduleId/trigger", s.triggerSchedule)
	auth.GET("/projects/:projectId/workflows", s.listWorkflows)
	auth.POST("/projects/:projectId/workflows", s.createWorkflow)
	auth.POST("/projects/:projectId/workflows/import", s.importWorkflow)
	auth.GET("/workflows/:workflowId", s.getWorkflow)
	auth.GET("/workflows/:workflowId/draft", s.getDraft)
	auth.PUT("/workflows/:workflowId/draft", s.putDraft)
	auth.POST("/workflows/:workflowId/validate", s.validateWorkflow)
	auth.POST("/workflows/:workflowId/publish", s.publishWorkflow)
	auth.GET("/workflows/:workflowId/versions", s.listVersions)
	auth.GET("/projects/:projectId/runs", s.listProjectRuns)
	auth.GET("/workflows/:workflowId/runs", s.listWorkflowRuns)
	auth.POST("/workflows/:workflowId/runs", s.createRun)
	auth.POST("/workflows/:workflowId/preview", s.createEditPreview)
	auth.GET("/runs/:runId", s.getRun)
	auth.GET("/runs/:runId/events", s.getEvents)
	auth.GET("/runs/:runId/artifacts", s.listArtifacts)
	auth.POST("/runs/:runId/cancel", s.cancelRun)
	auth.POST("/runs/:runId/pin", s.pinRun)
	auth.DELETE("/runs/:runId/pin", s.unpinRun)
	auth.POST("/runs/:runId/resume", s.resumeRun)
	auth.POST("/runs/:runId/nodes/:nodeId/ports/:port/preview", s.createHistoricalPreview)
	auth.GET("/previews/:previewId", s.getPreview)
	auth.POST("/previews/:previewId/cancel", s.cancelPreview)
	return r
}

func (s *Server) requestID(c *gin.Context) {
	id := c.GetHeader("X-Request-Id")
	if id == "" {
		id = uuid.NewString()
	}
	c.Set("request_id", id)
	c.Header("X-Request-Id", id)
	c.Next()
}

func (s *Server) cors(c *gin.Context) {
	origin := c.GetHeader("Origin")
	if origin == "http://127.0.0.1:5173" || origin == "http://localhost:5173" || origin == "http://127.0.0.1:4173" || origin == "http://localhost:4173" {
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, X-Request-Id")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	}
	if c.Request.Method == http.MethodOptions {
		c.AbortWithStatus(http.StatusNoContent)
		return
	}
	c.Next()
}

func (s *Server) securityHeaders(c *gin.Context) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("X-Frame-Options", "DENY")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Cache-Control", "no-store")
	c.Next()
}

func rid(c *gin.Context) string {
	if v, ok := c.Get("request_id"); ok {
		return v.(string)
	}
	return ""
}

func (s *Server) fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": message, "request_id": rid(c)})
}

func tokenFrom(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	if ck, err := c.Cookie(cookieName); err == nil {
		return ck
	}
	return ""
}

func (s *Server) requireAuth(c *gin.Context) {
	tok := tokenFrom(c)
	u, err := s.Store.UserByToken(c.Request.Context(), tok)
	if err != nil || u == nil {
		s.fail(c, http.StatusUnauthorized, "UNAUTHORIZED", "未登录或会话已过期")
		return
	}
	c.Set("user", u)
	c.Set("token", tok)
	c.Next()
}

func currentUser(c *gin.Context) *store.User {
	v, _ := c.Get("user")
	u, _ := v.(*store.User)
	return u
}

func (s *Server) member(c *gin.Context, projectID, need string) (role string, ok bool) {
	u := currentUser(c)
	p, err := s.Store.Project(c.Request.Context(), projectID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.fail(c, http.StatusNotFound, "NOT_FOUND", "项目不存在")
			return "", false
		}
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取项目失败")
		return "", false
	}
	_ = p
	role, err = s.Store.Membership(c.Request.Context(), projectID, u.ID)
	if err != nil {
		s.fail(c, http.StatusForbidden, "FORBIDDEN", "无权访问该项目")
		return "", false
	}
	switch need {
	case "write":
		if !store.CanWrite(role) {
			s.fail(c, http.StatusForbidden, "FORBIDDEN", "当前角色无权修改该项目")
			return role, false
		}
	case "admin":
		if !store.CanAdmin(role) {
			s.fail(c, http.StatusForbidden, "FORBIDDEN", "当前角色无权管理成员或执行清理")
			return role, false
		}
	default:
		if !store.CanRead(role) {
			s.fail(c, http.StatusForbidden, "FORBIDDEN", "无权访问该项目")
			return role, false
		}
	}
	return role, true
}

func (s *Server) workflowAccess(c *gin.Context, workflowID, need string) (*store.Workflow, bool) {
	wf, err := s.Store.Workflow(c.Request.Context(), workflowID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.fail(c, http.StatusNotFound, "NOT_FOUND", "工作流不存在")
			return nil, false
		}
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取工作流失败")
		return nil, false
	}
	if _, ok := s.member(c, wf.ProjectID, need); !ok {
		return nil, false
	}
	return wf, true
}

func (s *Server) health(c *gin.Context) {
	mysql := "ok"
	if err := s.Store.Ping(c.Request.Context()); err != nil {
		mysql = "error: " + err.Error()
	}
	engine := enginecli.Ping(s.Cfg.EngineBin)
	c.JSON(http.StatusOK, gin.H{"status": "ok", "version": config.Version, "mysql": mysql, "engine": engine, "max_concurrent_runs": s.Cfg.MaxConcurrentRuns})
}

func (s *Server) login(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Username) == "" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请提供用户名和密码")
		return
	}
	u, err := s.Store.UserByName(c.Request.Context(), req.Username)
	if err != nil || !store.CheckPassword(u, req.Password) {
		s.Store.Audit(c.Request.Context(), "", "", "auth.login", req.Username, "denied", rid(c))
		s.fail(c, http.StatusUnauthorized, "UNAUTHORIZED", "用户名或密码不正确")
		return
	}
	tok, exp, err := s.Store.CreateSession(c.Request.Context(), u.ID, s.Cfg.SessionTTL)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建会话失败")
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     cookieName,
		Value:    tok,
		Path:     "/",
		Expires:  exp,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	s.Store.Audit(c.Request.Context(), u.ID, "", "auth.login", u.ID, "ok", rid(c))
	c.JSON(http.StatusOK, gin.H{"token": tok, "user": gin.H{"id": u.ID, "username": u.Username}})
}

func (s *Server) logout(c *gin.Context) {
	if tok, _ := c.Get("token"); tok != nil {
		_ = s.Store.DeleteSession(c.Request.Context(), tok.(string))
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	c.Status(http.StatusNoContent)
}

func (s *Server) me(c *gin.Context) {
	u := currentUser(c)
	c.JSON(http.StatusOK, gin.H{"id": u.ID, "username": u.Username})
}

func (s *Server) listNodes(c *gin.Context) {
	raw, err := s.Engine.NodesList(c.Request.Context())
	if err != nil {
		s.fail(c, http.StatusBadGateway, "ENGINE_UNAVAILABLE", "无法读取引擎节点目录："+err.Error())
		return
	}
	// The engine may return an array or an object; wrap as {items: ...} when it's an array.
	var items any
	if err := json.Unmarshal(raw, &items); err != nil {
		s.fail(c, http.StatusBadGateway, "ENGINE_UNAVAILABLE", "引擎节点目录格式无效")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) getNode(c *gin.Context) {
	ver, err := strconv.Atoi(c.Param("version"))
	if err != nil || ver < 1 {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "版本号无效")
		return
	}
	raw, err := s.Engine.NodesDescribe(c.Request.Context(), c.Param("type"), ver)
	if err != nil {
		s.fail(c, http.StatusNotFound, "NOT_FOUND", "找不到该节点定义")
		return
	}
	c.Data(http.StatusOK, "application/json", raw)
}

func (s *Server) listProjects(c *gin.Context) {
	items, err := s.Store.ListProjects(c.Request.Context(), currentUser(c).ID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "列出项目失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) createProject(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请提供项目名称")
		return
	}
	p, err := s.Store.CreateProject(c.Request.Context(), strings.TrimSpace(req.Name), currentUser(c).ID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建项目失败")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, p.ID, "project.create", p.ID, "ok", rid(c))
	c.JSON(http.StatusCreated, p)
}

func (s *Server) getProject(c *gin.Context) {
	id := c.Param("projectId")
	role, ok := s.member(c, id, "read")
	if !ok {
		return
	}
	p, err := s.Store.Project(c.Request.Context(), id)
	if err != nil {
		s.fail(c, http.StatusNotFound, "NOT_FOUND", "项目不存在")
		return
	}
	p.Role = role
	c.JSON(http.StatusOK, p)
}

func safeRelPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "" || strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("路径无效")
	}
	clean := pathClean(p)
	if clean == "." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return "", fmt.Errorf("路径无效")
	}
	return clean, nil
}

func pathClean(p string) string {
	return strings.TrimPrefix(filepath.ToSlash(filepath.Clean(p)), "/")
}

func (s *Server) filesDir(projectID string) string {
	return filepath.Join(s.Cfg.DataDir, "files", projectID)
}

func (s *Server) listFiles(c *gin.Context) {
	id := c.Param("projectId")
	if _, ok := s.member(c, id, "read"); !ok {
		return
	}
	items, err := s.Store.ListFiles(c.Request.Context(), id)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "列出文件失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) putFile(c *gin.Context) {
	id := c.Param("projectId")
	if _, ok := s.member(c, id, "write"); !ok {
		return
	}
	var req struct {
		Path     string `json:"path"`
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Path == "" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请提供文件路径和内容")
		return
	}
	rel, err := safeRelPath(req.Path)
	if err != nil {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "文件路径不合法，禁止绝对路径或上级目录")
		return
	}
	var body []byte
	if strings.EqualFold(req.Encoding, "base64") {
		body, err = base64.StdEncoding.DecodeString(req.Content)
		if err != nil {
			s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "Base64 内容无法解码")
			return
		}
	} else {
		body = []byte(req.Content)
	}
	dst := filepath.Join(s.filesDir(id), filepath.FromSlash(rel))
	if !strings.HasPrefix(dst, s.filesDir(id)+string(os.PathSeparator)) && dst != s.filesDir(id) {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "文件路径不合法")
		return
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建目录失败")
		return
	}
	if err := os.WriteFile(dst, body, 0o640); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "写入文件失败")
		return
	}
	sum := storeHash(body)
	if err := s.Store.UpsertFile(c.Request.Context(), id, rel, int64(len(body)), sum); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "记录文件失败")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, id, "file.put", rel, "ok", rid(c))
	c.JSON(http.StatusCreated, store.FileItem{Path: rel, Size: int64(len(body)), SHA256: sum, UpdatedAt: time.Now()})
}

func storeHash(b []byte) string {
	return fmt.Sprintf("%x", sha256Sum(b))
}

func sha256Sum(b []byte) [32]byte {
	// local wrapper to avoid cluttering imports at top — see hash.go-less inline in same file
	return sha256Of(b)
}

func (s *Server) listWorkflows(c *gin.Context) {
	id := c.Param("projectId")
	if _, ok := s.member(c, id, "read"); !ok {
		return
	}
	items, err := s.Store.ListWorkflows(c.Request.Context(), id)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "列出工作流失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) createWorkflow(c *gin.Context) {
	id := c.Param("projectId")
	if _, ok := s.member(c, id, "write"); !ok {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请提供工作流名称")
		return
	}
	wf, err := s.Store.CreateWorkflow(c.Request.Context(), id, strings.TrimSpace(req.Name), nil, nil)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建工作流失败")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, id, "workflow.create", wf.ID, "ok", rid(c))
	c.JSON(http.StatusCreated, wf)
}

func (s *Server) importWorkflow(c *gin.Context) {
	id := c.Param("projectId")
	if _, ok := s.member(c, id, "write"); !ok {
		return
	}
	var req struct {
		Name       string          `json:"name"`
		Definition json.RawMessage `json:"definition"`
		Layout     json.RawMessage `json:"layout"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Definition) == 0 || !json.Valid(req.Definition) {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请提供合法的引擎工作流 JSON")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		var peek struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(req.Definition, &peek)
		name = peek.Name
	}
	if name == "" {
		name = "未命名工作流"
	}
	wf, err := s.Store.CreateWorkflow(c.Request.Context(), id, name, req.Definition, req.Layout)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "导入工作流失败")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, id, "workflow.import", wf.ID, "ok", rid(c))
	c.JSON(http.StatusCreated, wf)
}

func (s *Server) getWorkflow(c *gin.Context) {
	wf, ok := s.workflowAccess(c, c.Param("workflowId"), "read")
	if !ok {
		return
	}
	c.JSON(http.StatusOK, wf)
}

func (s *Server) getDraft(c *gin.Context) {
	wf, ok := s.workflowAccess(c, c.Param("workflowId"), "read")
	if !ok {
		return
	}
	d, err := s.Store.Draft(c.Request.Context(), wf.ID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取草稿失败")
		return
	}
	c.JSON(http.StatusOK, d)
}

func (s *Server) putDraft(c *gin.Context) {
	wf, ok := s.workflowAccess(c, c.Param("workflowId"), "write")
	if !ok {
		return
	}
	var req struct {
		Revision   int             `json:"revision"`
		Definition json.RawMessage `json:"definition"`
		Layout     json.RawMessage `json:"layout"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Definition) == 0 || !json.Valid(req.Definition) {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请提供 revision 和合法的 definition")
		return
	}
	var peek struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(req.Definition, &peek)
	d, err := s.Store.UpdateDraft(c.Request.Context(), wf.ID, req.Revision, req.Definition, req.Layout, peek.Name)
	if errors.Is(err, store.ErrConflict) {
		s.fail(c, http.StatusConflict, "REVISION_CONFLICT", "草稿已被他人更新，请重新加载后再保存")
		return
	}
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "保存草稿失败")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, wf.ProjectID, "workflow.draft.save", wf.ID, "ok", rid(c))
	c.JSON(http.StatusOK, d)
}

func (s *Server) validateWorkflow(c *gin.Context) {
	wf, ok := s.workflowAccess(c, c.Param("workflowId"), "read")
	if !ok {
		return
	}
	d, err := s.Store.Draft(c.Request.Context(), wf.ID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取草稿失败")
		return
	}
	dir, err := os.MkdirTemp(s.Cfg.DataDir, "validate-*")
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建临时目录失败")
		return
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "workflow.json")
	if err := os.WriteFile(path, d.Definition, 0o640); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "写入临时工作流失败")
		return
	}
	res := s.Engine.Validate(c.Request.Context(), path, s.filesDir(wf.ProjectID))
	c.JSON(http.StatusOK, gin.H{"ok": res.OK, "message": res.Message})
}

func (s *Server) publishWorkflow(c *gin.Context) {
	wf, ok := s.workflowAccess(c, c.Param("workflowId"), "write")
	if !ok {
		return
	}
	d, err := s.Store.Draft(c.Request.Context(), wf.ID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取草稿失败")
		return
	}
	if msg := definitionEmptyConfigMessage(d.Definition); msg != "" {
		s.fail(c, http.StatusBadRequest, "EMPTY_CONFIG", msg)
		return
	}
	// Validate before publish: a published version must be a legal engine workflow.
	dir, err := os.MkdirTemp(s.Cfg.DataDir, "validate-*")
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建临时目录失败")
		return
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "workflow.json")
	_ = os.WriteFile(path, d.Definition, 0o640)
	res := s.Engine.Validate(c.Request.Context(), path, s.filesDir(wf.ProjectID))
	if !res.OK {
		s.fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "工作流未通过引擎校验，无法发布："+res.Message)
		return
	}
	v, err := s.Store.CreateVersion(c.Request.Context(), wf.ID, "published", d.Definition, d.Layout, true)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "发布版本失败")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, wf.ProjectID, "workflow.publish", v.ID, "ok", rid(c))
	// omit bulky definition in list-style response? include hash is enough; keep definition out to stay small
	v.Definition = nil
	v.Layout = nil
	c.JSON(http.StatusCreated, v)
}

func (s *Server) listVersions(c *gin.Context) {
	wf, ok := s.workflowAccess(c, c.Param("workflowId"), "read")
	if !ok {
		return
	}
	items, err := s.Store.ListVersions(c.Request.Context(), wf.ID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "列出版本失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) createRun(c *gin.Context) {
	wf, ok := s.workflowAccess(c, c.Param("workflowId"), "write")
	if !ok {
		return
	}
	var req struct {
		VersionID string `json:"version_id"`
		FromDraft *bool  `json:"from_draft"`
	}
	_ = c.ShouldBindJSON(&req)
	idem := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idem != "" {
		if existing, err := s.Store.RunByIdempotency(c.Request.Context(), wf.ID, idem); err == nil {
			c.JSON(http.StatusCreated, existing)
			return
		}
	}

	var ver *store.Version
	var err error
	if req.VersionID != "" {
		ver, err = s.Store.Version(c.Request.Context(), req.VersionID)
		if err != nil || ver.WorkflowID != wf.ID {
			s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "指定的工作流版本不存在")
			return
		}
	} else {
		fromDraft := true
		if req.FromDraft != nil {
			fromDraft = *req.FromDraft
		}
		if !fromDraft && wf.PublishedVersionID != nil {
			ver, err = s.Store.Version(c.Request.Context(), *wf.PublishedVersionID)
			if err != nil {
				s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "没有可执行的已发布版本")
				return
			}
		} else {
			d, derr := s.Store.Draft(c.Request.Context(), wf.ID)
			if derr != nil {
				s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取草稿失败")
				return
			}
			ver, err = s.Store.CreateVersion(c.Request.Context(), wf.ID, "snapshot", d.Definition, d.Layout, false)
			if err != nil {
				s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建执行快照失败")
				return
			}
		}
	}

	if s.Cfg.MaxConcurrentRuns > 0 {
		n, err := s.Store.CountActiveRuns(c.Request.Context(), wf.ID, false)
		if err == nil && n >= s.Cfg.MaxConcurrentRuns {
			s.fail(c, http.StatusConflict, "QUOTA_EXCEEDED", "已达到该工作流的并发运行上限")
			return
		}
	}
	run := &store.Run{
		ID:                uuid.NewString(),
		WorkflowID:        wf.ID,
		WorkflowVersionID: ver.ID,
		ProjectID:         wf.ProjectID,
		Status:            "pending",
		CreatedAt:         time.Now(),
	}
	if idem != "" {
		run.IdempotencyKey = &idem
	}
	if err := s.Store.CreateRun(c.Request.Context(), run); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建运行失败")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, wf.ProjectID, "run.create", run.ID, "ok", rid(c))
	s.recordRunInputs(c.Request.Context(), run)
	s.Worker.Start(worker.Job{RunID: run.ID, ProjectID: wf.ProjectID, Definition: ver.Definition})
	c.JSON(http.StatusCreated, run)
}

func (s *Server) getRun(c *gin.Context) {
	run, ok := s.runAccess(c, "read")
	if !ok {
		return
	}
	inputs, _ := s.Store.RunInputs(c.Request.Context(), run.ID)
	c.JSON(http.StatusOK, gin.H{
		"id": run.ID, "engine_run_id": run.EngineRunID, "workflow_id": run.WorkflowID,
		"workflow_version_id": run.WorkflowVersionID, "parent_run_id": run.ParentRunID,
		"project_id": run.ProjectID, "status": run.Status, "error": run.Error, "pinned": run.Pinned,
		"started_at": run.StartedAt, "finished_at": run.FinishedAt, "created_at": run.CreatedAt,
		"nodes": run.Nodes, "inputs": inputs,
	})
}

func (s *Server) runAccess(c *gin.Context, need string) (*store.Run, bool) {
	run, err := s.Store.Run(c.Request.Context(), c.Param("runId"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.fail(c, http.StatusNotFound, "NOT_FOUND", "运行不存在")
			return nil, false
		}
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取运行失败")
		return nil, false
	}
	if _, ok := s.member(c, run.ProjectID, need); !ok {
		return nil, false
	}
	return run, true
}

func (s *Server) getEvents(c *gin.Context) {
	run, ok := s.runAccess(c, "read")
	if !ok {
		return
	}
	after := int64(0)
	if q := c.Query("after_sequence"); q != "" {
		if n, err := strconv.ParseInt(q, 10, 64); err == nil {
			after = n
		}
	} else if hid := c.GetHeader("Last-Event-ID"); hid != "" {
		if n, err := strconv.ParseInt(hid, 10, 64); err == nil {
			after = n
		}
	}
	format := c.DefaultQuery("format", "sse")
	if format == "json" {
		items, err := s.Store.EventsAfter(c.Request.Context(), run.ID, after)
		if err != nil {
			s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取事件失败")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Status(http.StatusOK)
	c.Writer.Flush()
	deadline := time.Now().Add(30 * time.Second)
	for {
		items, err := s.Store.EventsAfter(c.Request.Context(), run.ID, after)
		if err == nil {
			for _, ev := range items {
				fmt.Fprintf(c.Writer, "id: %d\n", ev.Sequence)
				fmt.Fprintf(c.Writer, "data: %s\n\n", ev.Payload)
				after = ev.Sequence
			}
			c.Writer.Flush()
		}
		runNow, _ := s.Store.Run(c.Request.Context(), run.ID)
		if runNow != nil && isTerminal(runNow.Status) && len(items) == 0 {
			fmt.Fprintf(c.Writer, "event: done\ndata: {\"status\":%q}\n\n", runNow.Status)
			c.Writer.Flush()
			return
		}
		if time.Now().After(deadline) {
			fmt.Fprintf(c.Writer, ": heartbeat\n\n")
			c.Writer.Flush()
			return
		}
		select {
		case <-c.Request.Context().Done():
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func isTerminal(st string) bool {
	switch st {
	case "succeeded", "failed", "canceled":
		return true
	default:
		return false
	}
}

func (s *Server) listArtifacts(c *gin.Context) {
	run, ok := s.runAccess(c, "read")
	if !ok {
		return
	}
	items, err := s.Store.Artifacts(c.Request.Context(), run.ID)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "读取产物索引失败")
		return
	}
	items = s.mergeSinkArtifacts(c.Request.Context(), run, items)
	out := make([]gin.H, 0, len(items))
	for _, it := range items {
		out = append(out, gin.H{
			"node_id": it.NodeID, "port": it.Port, "uri": it.URI, "checksum": it.Checksum,
			"state": it.State, "state_label": artifactStateLabel(it.State), "state_note": artifactStateNote(it.State),
			"size": it.Size, "row_count": it.RowCount,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

func (s *Server) cancelRun(c *gin.Context) {
	run, ok := s.runAccess(c, "write")
	if !ok {
		return
	}
	if isTerminal(run.Status) {
		c.JSON(http.StatusOK, run)
		return
	}
	_ = s.Store.UpdateRun(c.Request.Context(), run.ID, map[string]any{"status": "canceled", "finished_at": time.Now(), "error": "用户取消"})
	run, _ = s.Store.Run(c.Request.Context(), run.ID)
	c.JSON(http.StatusOK, run)
}
