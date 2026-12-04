package preview

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"github.com/GlassETL/etl-studio/server/internal/enginecli"
	"github.com/google/uuid"
)

type Request struct {
	SourceType  string // source.csv / source.parquet / ...
	Config      map[string]any
	AllowedDir  string
	Connections json.RawMessage // engine connections file body, optional
	ExtraEnv    []string
	Limit       int
	WorkDir     string
}

type Result struct {
	Schema    any              `json:"schema"`
	Rows      []map[string]any `json:"rows"`
	RowCount  any              `json:"row_count"`
	Truncated bool             `json:"truncated"`
	Limit     int              `json:"limit"`
	Source    string           `json:"source"`
	Mode      string           `json:"mode"`
	Message   string           `json:"message,omitempty"`
}

func (r Request) normalizedLimit() int {
	if r.Limit <= 0 {
		return 100
	}
	if r.Limit > 1000 {
		return 1000
	}
	return r.Limit
}

func Run(ctx context.Context, eng *enginecli.Client, req Request) (*Result, error) {
	limit := req.normalizedLimit()
	dir := req.WorkDir
	if dir == "" {
		var err error
		dir, err = os.MkdirTemp("", "studio-preview-*")
		if err != nil {
			return nil, fmt.Errorf("创建预览目录失败：%w", err)
		}
		defer os.RemoveAll(dir)
	} else if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	cfgJSON, err := json.Marshal(req.Config)
	if err != nil {
		return nil, err
	}
	body := []byte(fmt.Sprintf(`{
		"version": 1,
		"workflow_id": "studio_preview",
		"name": "Studio preview",
		"resources": {"threads": 1, "memory_limit": "1GB", "max_temp_directory_size": "4GB", "timeout_seconds": 120},
		"execution": {"mode": "debug", "materialization": "auto"},
		"retention": {
			"success": {"keep_runs": 1, "keep_results": "all_completed"},
			"failure": {"keep_runs": 1, "keep_results": "all_completed"},
			"canceled": {"keep_runs": 1, "keep_results": "all_completed"},
			"storage": {"type": "local", "format": "parquet", "compression": "zstd"},
			"preview": {"enabled": true, "max_rows": %d},
			"protect_pinned": true,
			"protect_referenced": true
		},
		"parameters": {},
		"nodes": [{"id": "src", "type": %s, "version": 1, "config": %s}],
		"edges": []
	}`, limit, mustJSON(req.SourceType), cfgJSON))
	if !json.Valid(body) {
		return nil, fmt.Errorf("预览工作流 JSON 无效")
	}
	wfPath := filepath.Join(dir, "workflow.json")
	if err := os.WriteFile(wfPath, body, 0o640); err != nil {
		return nil, err
	}
	// Engine resolves relative source paths against the workflow file directory.
	if req.AllowedDir != "" {
		if path, ok := req.Config["path"].(string); ok && path != "" {
			src := filepath.Join(req.AllowedDir, filepath.FromSlash(path))
			dst := filepath.Join(dir, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
				return nil, err
			}
			if err := copyFile(src, dst); err != nil {
				return nil, fmt.Errorf("无法准备预览文件 %s：%w", path, err)
			}
		}
	}
	var allowed []string
	if req.AllowedDir != "" {
		allowed = append(allowed, req.AllowedDir, dir)
	}
	if len(req.Connections) > 0 {
		cp := filepath.Join(dir, "connections.json")
		if err := os.WriteFile(cp, req.Connections, 0o600); err != nil {
			return nil, err
		}
		// source nodes reference connection id; engine reads --connections on preview?
		// preview flags may not include --connections. Put a default next to workflow or set via env.
		// We'll also copy connections path using extra CLI if supported later. For preview, write connections
		// into allowed dir and pass after we add flag. Check: preview --help had no --connections.
		// Engine source.mysql uses env.Connections from executor, which comes from --connections on run.
		// If preview doesn't support --connections, MySQL preview would fail.
	}
	ws := filepath.Join(dir, "workspace")
	raw, msg, err := eng.Preview(ctx, wfPath, "src", "out", limit, ws, allowed, req.ExtraEnv)
	if err != nil {
		return nil, fmt.Errorf("%s", or(msg, err.Error()))
	}
	return normalize(raw, limit)
}

func mustJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func or(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func normalize(raw json.RawMessage, limit int) (*Result, error) {
	var src struct {
		Schema    any              `json:"schema"`
		Rows      []map[string]any `json:"rows"`
		RowCount  any              `json:"row_count"`
		Truncated bool             `json:"truncated"`
		Limit     int              `json:"limit"`
		Source    string           `json:"source"`
	}
	if err := json.Unmarshal(raw, &src); err != nil {
		return nil, fmt.Errorf("解析预览结果失败")
	}
	rows := make([]map[string]any, 0, len(src.Rows))
	for _, r := range src.Rows {
		rows = append(rows, normalizeRow(r))
	}
	out := &Result{
		Schema: src.Schema, Rows: rows, RowCount: src.RowCount,
		Truncated: src.Truncated, Limit: src.Limit, Source: src.Source, Mode: "full_file_or_query",
	}
	if out.Limit == 0 {
		out.Limit = limit
	}
	if out.Source == "edit_preview" {
		out.Source = "live_source"
	}
	return out, nil
}

func normalizeRow(row map[string]any) map[string]any {
	out := make(map[string]any, len(row))
	for k, v := range row {
		out[k] = normalizeValue(v)
	}
	return out
}

func normalizeValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		if dec, ok := decimalString(t); ok {
			return dec
		}
		m := make(map[string]any, len(t))
		for k, xv := range t {
			m[k] = normalizeValue(xv)
		}
		return m
	case []any:
		arr := make([]any, len(t))
		for i, xv := range t {
			arr[i] = normalizeValue(xv)
		}
		return arr
	default:
		return v
	}
}

func decimalString(m map[string]any) (string, bool) {
	_, hasW := m["Width"]
	scale, hasS := m["Scale"]
	val, hasV := m["Value"]
	if !hasW || !hasS || !hasV {
		return "", false
	}
	sc, ok := asInt(scale)
	if !ok {
		return "", false
	}
	switch n := val.(type) {
	case float64:
		return formatScaled(int64(n), sc), true
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return "", false
		}
		return formatScaled(i, sc), true
	case string:
		return formatScaledStr(n, sc), true
	default:
		return fmt.Sprint(val), true
	}
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	default:
		return 0, false
	}
}

func formatScaled(units int64, scale int) string {
	if scale <= 0 {
		return fmt.Sprintf("%d", units)
	}
	neg := ""
	if units < 0 {
		neg = "-"
		units = -units
	}
	pow := int64(1)
	for i := 0; i < scale; i++ {
		pow *= 10
	}
	ip := units / pow
	fp := units % pow
	return fmt.Sprintf("%s%d.%0*d", neg, ip, scale, fp)
}

func formatScaledStr(n string, scale int) string {
	if scale <= 0 {
		return n
	}
	z := new(big.Int)
	if _, ok := z.SetString(n, 10); !ok {
		return n
	}
	return formatScaled(z.Int64(), scale)
}

// ConnectionFile builds an engine connections document from a single redacted-free record.
func ConnectionFile(id, typ string, cfg map[string]any, secrets map[string]string) ([]byte, []string, error) {
	envKey := "STUDIO_CONN_" + strings.ReplaceAll(id, "-", "")
	passEnv := envKey + "_PASSWORD"
	secretEnv := envKey + "_SECRET"
	entry := map[string]any{"type": typ}
	for k, v := range cfg {
		if k == "password" || k == "app_secret" || k == "access_key" || k == "secret_key" || (k == "uri" && looksSecret(fmt.Sprint(v))) {
			continue
		}
		entry[k] = v
	}
	var env []string
	if typ == "s3" || typ == "rustfs" {
		if ak := secrets["access_key"]; ak != "" {
			entry["access_key_env"] = envKey + "_ACCESS"
			env = append(env, envKey+"_ACCESS="+ak)
		}
		if sk := secrets["secret_key"]; sk != "" {
			entry["secret_key_env"] = envKey + "_SECRETKEY"
			env = append(env, envKey+"_SECRETKEY="+sk)
		}
	}
	if typ == "mongodb" {
		if uri := secrets["uri"]; uri != "" {
			entry["uri_env"] = envKey + "_URI"
			env = append(env, envKey+"_URI="+uri)
		}
	}
	if typ == "feishu" {
		if s := secrets["app_secret"]; s != "" {
			entry["app_secret_env"] = secretEnv
			env = append(env, secretEnv+"="+s)
		}
	} else if pw := secrets["password"]; pw != "" {
		entry["password_env"] = passEnv
		env = append(env, passEnv+"="+pw)
	}
	doc := map[string]any{"connections": map[string]any{id: entry}}
	b, err := json.Marshal(doc)
	return b, env, err
}

func looksSecret(s string) bool {
	return strings.Contains(s, "@") && (strings.HasPrefix(s, "mongodb://") || strings.HasPrefix(s, "mysql://"))
}

var _ = uuid.NewString

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
