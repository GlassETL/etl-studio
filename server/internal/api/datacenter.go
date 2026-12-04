package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/GlassETL/etl-studio/server/internal/catalog"
	"github.com/GlassETL/etl-studio/server/internal/preview"
	"github.com/GlassETL/etl-studio/server/internal/store"
	"github.com/gin-gonic/gin"
)

func (s *Server) listConnectionTypes(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"items": catalog.ConnectionTypes()})
}

func (s *Server) listDatasetTypes(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"items": catalog.DatasetTypes()})
}

func (s *Server) listConnections(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "read"); !ok {
		return
	}
	items, err := s.Store.ListConnections(c.Request.Context(), pid)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "列出连接失败")
		return
	}
	out := make([]gin.H, 0, len(items))
	for i := range items {
		out = append(out, redactedConn(&items[i]))
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

func (s *Server) createConnection(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "write"); !ok {
		return
	}
	cfg, typ, name, secrets, err := bindConnection(c)
	if err != nil {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	body, _ := json.Marshal(cfg)
	conn := &store.Connection{ProjectID: pid, Type: typ, Name: name, Config: body, HasSecret: len(secrets) > 0}
	if err := s.Store.CreateConnection(c.Request.Context(), conn); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建连接失败")
		return
	}
	if len(secrets) > 0 {
		if err := s.Vault.Put(conn.ID, secrets); err != nil {
			s.fail(c, http.StatusInternalServerError, "INTERNAL", "保存密钥失败")
			return
		}
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, pid, "connection.create", conn.ID, "ok", rid(c))
	c.JSON(http.StatusCreated, redactedConn(conn))
}

func (s *Server) getConnection(c *gin.Context) {
	conn, ok := s.connAccess(c, "read")
	if !ok {
		return
	}
	c.JSON(http.StatusOK, redactedConn(conn))
}

func (s *Server) updateConnection(c *gin.Context) {
	conn, ok := s.connAccess(c, "write")
	if !ok {
		return
	}
	cfg, typ, name, secrets, err := bindConnection(c)
	if err != nil {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	if typ != "" && typ != conn.Type {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "不能更改连接类型")
		return
	}
	if name != "" {
		conn.Name = name
	}
	body, _ := json.Marshal(cfg)
	conn.Config = body
	if len(secrets) > 0 {
		if err := s.Vault.Put(conn.ID, secrets); err != nil {
			s.fail(c, http.StatusInternalServerError, "INTERNAL", "保存密钥失败")
			return
		}
		conn.HasSecret = true
	}
	if err := s.Store.UpdateConnection(c.Request.Context(), conn); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "更新连接失败")
		return
	}
	c.JSON(http.StatusOK, redactedConn(conn))
}

func (s *Server) testConnection(c *gin.Context) {
	conn, ok := s.connAccess(c, "write")
	if !ok {
		return
	}
	okTest, message, err := s.runConnectionTest(c, conn)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": okTest, "message": message})
}

func (s *Server) runConnectionTest(c *gin.Context, conn *store.Connection) (bool, string, error) {
	body, env, err := s.engineConnFile(conn)
	if err != nil {
		return false, "", err
	}
	dir, err := os.MkdirTemp(s.Cfg.DataDir, "conn-test-*")
	if err != nil {
		return false, "", fmt.Errorf("创建临时目录失败")
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "connections.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		return false, "", err
	}
	ok, msg := s.Engine.TestConnection(c.Request.Context(), path, conn.ID, env)
	return ok, msg, nil
}

func (s *Server) listResources(c *gin.Context) {
	conn, ok := s.connAccess(c, "read")
	if !ok {
		return
	}
	cfg := mapCfg(conn.Config)
	secrets, _ := s.Vault.Get(conn.ID)
	switch conn.Type {
	case "mysql":
		items, err := catalog.ListMySQL(c.Request.Context(), str(cfg, "host"), intCfg(cfg, "port", 3306), str(cfg, "username"), secrets["password"], str(cfg, "database"))
		if err != nil {
			s.fail(c, http.StatusBadGateway, "CONNECTION_FAILED", err.Error())
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	default:
		s.fail(c, http.StatusUnprocessableEntity, "NOT_VERIFIED", "当前环境尚未验证该连接器的资源浏览；请先完成连接测试，或稍后再试。类型："+conn.Type)
	}
}

func (s *Server) listDatasets(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "read"); !ok {
		return
	}
	items, err := s.Store.ListDatasets(c.Request.Context(), pid)
	if err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "列出数据集失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) createDataset(c *gin.Context) {
	pid := c.Param("projectId")
	if _, ok := s.member(c, pid, "write"); !ok {
		return
	}
	var req struct {
		Name         string          `json:"name"`
		Type         string          `json:"type"`
		ConnectionID string          `json:"connection_id"`
		ResourceSpec json.RawMessage `json:"resource_spec"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" || req.Type == "" {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "请提供数据集名称和类型")
		return
	}
	if !validDatasetType(req.Type) {
		s.fail(c, http.StatusBadRequest, "INVALID_REQUEST", "不支持的数据集类型")
		return
	}
	if len(req.ResourceSpec) == 0 {
		req.ResourceSpec = json.RawMessage("{}")
	}
	d := &store.Dataset{ProjectID: pid, Name: strings.TrimSpace(req.Name), Type: req.Type, ResourceSpec: req.ResourceSpec, OwnerID: currentUser(c).ID}
	if req.ConnectionID != "" {
		d.ConnectionID = &req.ConnectionID
	}
	if err := s.Store.CreateDataset(c.Request.Context(), d); err != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "创建数据集失败")
		return
	}
	s.Store.Audit(c.Request.Context(), currentUser(c).ID, pid, "dataset.create", d.ID, "ok", rid(c))
	c.JSON(http.StatusCreated, d)
}

func (s *Server) getDataset(c *gin.Context) {
	d, ok := s.datasetAccess(c, "read")
	if !ok {
		return
	}
	c.JSON(http.StatusOK, d)
}

func (s *Server) datasetSchema(c *gin.Context) {
	d, ok := s.datasetAccess(c, "read")
	if !ok {
		return
	}
	res, err := s.previewDataset(c, d, 1, "")
	if err != nil {
		s.fail(c, http.StatusBadGateway, "PREVIEW_FAILED", err.Error())
		return
	}
	if raw, err := json.Marshal(res.Schema); err == nil {
		_, _ = s.Store.SaveDatasetSchema(c.Request.Context(), d.ID, raw)
	}
	c.JSON(http.StatusOK, gin.H{"schema": res.Schema, "source": res.Source, "mode": res.Mode})
}

func (s *Server) datasetPreview(c *gin.Context) {
	d, ok := s.datasetAccess(c, "read")
	if !ok {
		return
	}
	limit := 100
	var req struct {
		Limit     int    `json:"limit"`
		VersionID string `json:"version_id"`
	}
	_ = c.ShouldBindJSON(&req)
	if req.Limit > 0 {
		limit = req.Limit
	}
	if q := c.Query("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil {
			limit = n
		}
	}
	versionID := req.VersionID
	if versionID == "" {
		versionID = c.Query("version_id")
	}
	res, err := s.previewDataset(c, d, limit, versionID)
	if err != nil {
		s.fail(c, http.StatusBadGateway, "PREVIEW_FAILED", err.Error())
		return
	}
	if d.Type != "etl.published" {
		if raw, err := json.Marshal(res.Schema); err == nil {
			_, _ = s.Store.SaveDatasetSchema(c.Request.Context(), d.ID, raw)
		}
	}
	c.JSON(http.StatusOK, res)
}

func (s *Server) previewDataset(c *gin.Context, d *store.Dataset, limit int, versionID string) (*preview.Result, error) {
	spec := mapCfg(d.ResourceSpec)
	switch d.Type {
	case "etl.published":
		return s.previewPublished(c.Request.Context(), d, versionID, limit)
	case "file.csv", "file.parquet", "file.excel", "file.json":
		path := str(spec, "path")
		if path == "" {
			return nil, fmt.Errorf("请先选择文件")
		}
		srcType := map[string]string{
			"file.csv": "source.csv", "file.parquet": "source.parquet",
			"file.excel": "source.excel", "file.json": "source.json",
		}[d.Type]
		cfg := map[string]any{"path": path}
		if d.Type == "file.csv" {
			if _, ok := spec["header"]; !ok {
				cfg["header"] = true
			} else {
				cfg["header"] = spec["header"]
			}
		}
		if sheet := str(spec, "sheet"); sheet != "" {
			cfg["sheet"] = sheet
		}
		files := s.filesDir(d.ProjectID)
		abs := filepath.Join(files, filepath.FromSlash(path))
		if _, err := os.Stat(abs); err != nil {
			return nil, fmt.Errorf("找不到文件 %s，请先在文件管理中上传", path)
		}
		return preview.Run(c.Request.Context(), s.Engine, preview.Request{
			SourceType: srcType, Config: cfg, AllowedDir: files, Limit: limit,
			WorkDir: filepath.Join(s.Cfg.DataDir, "preview", d.ID),
		})
	case "mysql.table":
		if d.ConnectionID == nil {
			return nil, fmt.Errorf("该数据集没有绑定连接")
		}
		conn, err := s.Store.Connection(c.Request.Context(), *d.ConnectionID)
		if err != nil {
			return nil, fmt.Errorf("找不到数据连接")
		}
		cfg := mapCfg(conn.Config)
		secrets, _ := s.Vault.Get(conn.ID)
		db := str(spec, "database")
		if db == "" {
			db = str(cfg, "database")
		}
		pv, err := catalog.PreviewMySQL(c.Request.Context(), str(cfg, "host"), intCfg(cfg, "port", 3306), str(cfg, "username"), secrets["password"], db, str(spec, "table"), limit)
		if err != nil {
			return nil, err
		}
		return &preview.Result{Schema: pv.Schema, Rows: pv.Rows, RowCount: pv.RowCount, Truncated: pv.Truncated, Limit: pv.Limit, Source: pv.Source, Mode: pv.Mode}, nil
	case "mongodb.collection", "feishu.bitable", "feishu.sheet":
		return nil, fmt.Errorf("当前环境尚未提供该数据源的可用凭据，连接器已实现但集成未验证，不能把预览显示为成功")
	default:
		return nil, fmt.Errorf("不支持的数据集类型")
	}
}

func (s *Server) connAccess(c *gin.Context, need string) (*store.Connection, bool) {
	conn, err := s.Store.Connection(c.Request.Context(), c.Param("connectionId"))
	if err != nil {
		s.fail(c, http.StatusNotFound, "NOT_FOUND", "连接不存在")
		return nil, false
	}
	if _, ok := s.member(c, conn.ProjectID, need); !ok {
		return nil, false
	}
	return conn, true
}

func (s *Server) datasetAccess(c *gin.Context, need string) (*store.Dataset, bool) {
	d, err := s.Store.Dataset(c.Request.Context(), c.Param("datasetId"))
	if err != nil {
		s.fail(c, http.StatusNotFound, "NOT_FOUND", "数据集不存在")
		return nil, false
	}
	if _, ok := s.member(c, d.ProjectID, need); !ok {
		return nil, false
	}
	return d, true
}

func (s *Server) engineConnFile(conn *store.Connection) ([]byte, []string, error) {
	cfg := mapCfg(conn.Config)
	secrets, err := s.Vault.Get(conn.ID)
	if err != nil {
		return nil, nil, err
	}
	return preview.ConnectionFile(conn.ID, conn.Type, cfg, secrets)
}

func bindConnection(c *gin.Context) (cfg map[string]any, typ, name string, secrets map[string]string, err error) {
	var req map[string]any
	if err = c.ShouldBindJSON(&req); err != nil {
		return nil, "", "", nil, fmt.Errorf("请提供连接配置")
	}
	typ, _ = req["type"].(string)
	name, _ = req["name"].(string)
	if strings.TrimSpace(name) == "" || typ == "" {
		return nil, "", "", nil, fmt.Errorf("请提供连接名称和类型")
	}
	if !validConnType(typ) {
		return nil, "", "", nil, fmt.Errorf("不支持的连接类型")
	}
	rawCfg, _ := req["config"].(map[string]any)
	if rawCfg == nil {
		rawCfg = map[string]any{}
	}
	// Also accept flattened fields at the top level for simple forms.
	for _, k := range []string{"host", "port", "username", "password", "database", "app_id", "app_secret", "base_url", "uri", "endpoint", "region", "bucket", "access_key", "secret_key", "path_style", "use_tls"} {
		if _, ok := rawCfg[k]; !ok {
			if v, exists := req[k]; exists {
				rawCfg[k] = v
			}
		}
	}
	secrets = map[string]string{}
	cfg = map[string]any{}
	for k, v := range rawCfg {
		if isSecretKey(k) {
			if s, ok := v.(string); ok && s != "" {
				secrets[k] = s
			}
			continue
		}
		cfg[k] = v
	}
	return cfg, typ, strings.TrimSpace(name), secrets, nil
}

func isSecretKey(k string) bool {
	switch k {
	case "password", "app_secret", "uri", "secret", "token", "access_key", "secret_key":
		return true
	default:
		return false
	}
}

func redactedConn(c *store.Connection) gin.H {
	cfg := mapCfg(c.Config)
	for k := range cfg {
		if isSecretKey(k) {
			delete(cfg, k)
		}
	}
	return gin.H{
		"id": c.ID, "project_id": c.ProjectID, "type": c.Type, "name": c.Name,
		"config": cfg, "has_secret": c.HasSecret, "created_at": c.CreatedAt, "updated_at": c.UpdatedAt,
	}
}

func mapCfg(raw json.RawMessage) map[string]any {
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	return m
}

func str(m map[string]any, k string) string {
	if m == nil {
		return ""
	}
	switch v := m[k].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return ""
	}
}

func intCfg(m map[string]any, k string, def int) int {
	if m == nil {
		return def
	}
	switch v := m[k].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		n, err := strconv.Atoi(v)
		if err == nil {
			return n
		}
	}
	return def
}

func validConnType(t string) bool {
	switch t {
	case "mysql", "mongodb", "feishu", "clickhouse", "s3":
		return true
	default:
		return false
	}
}

func validDatasetType(t string) bool {
	switch t {
	case "file.csv", "file.parquet", "file.excel", "file.json", "mysql.table", "mongodb.collection", "feishu.bitable", "feishu.sheet", "s3.object", "etl.published":
		return true
	default:
		return false
	}
}
