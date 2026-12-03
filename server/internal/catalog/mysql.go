package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

type Resource struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
}

type Preview struct {
	Schema    Schema           `json:"schema"`
	Rows      []map[string]any `json:"rows"`
	RowCount  *int64           `json:"row_count"`
	Truncated bool             `json:"truncated"`
	Limit     int              `json:"limit"`
	Source    string           `json:"source"`
	Mode      string           `json:"mode"`
}

type Schema struct {
	Fields []FieldDef `json:"fields"`
}

type FieldDef struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
}

func mysqlDSN(host string, port int, user, pass, db string) string {
	if port == 0 {
		port = 3306
	}
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true&charset=utf8mb4&timeout=8s&readTimeout=8s",
		user, pass, host, port, db)
}

func OpenMySQL(ctx context.Context, host string, port int, user, pass, db string) (*sql.DB, error) {
	dbx, err := sql.Open("mysql", mysqlDSN(host, port, user, pass, db))
	if err != nil {
		return nil, fmt.Errorf("无法打开 MySQL 连接：%w", err)
	}
	c, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := dbx.PingContext(c); err != nil {
		_ = dbx.Close()
		return nil, fmt.Errorf("无法连接 MySQL：%v", err)
	}
	return dbx, nil
}

func ListMySQL(ctx context.Context, host string, port int, user, pass, db string) ([]Resource, error) {
	dbx, err := OpenMySQL(ctx, host, port, user, pass, db)
	if err != nil {
		return nil, err
	}
	defer dbx.Close()
	out := []Resource{}
	if db == "" {
		rows, err := dbx.QueryContext(ctx, `SHOW DATABASES`)
		if err != nil {
			return nil, fmt.Errorf("列出数据库失败：%v", err)
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			if name == "information_schema" || name == "mysql" || name == "performance_schema" || name == "sys" {
				continue
			}
			out = append(out, Resource{Kind: "database", Name: name})
		}
		return out, rows.Err()
	}
	rows, err := dbx.QueryContext(ctx, `SHOW TABLES`)
	if err != nil {
		return nil, fmt.Errorf("列出数据表失败：%v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, Resource{Kind: "table", Name: name, Parent: db})
	}
	return out, rows.Err()
}

func PreviewMySQL(ctx context.Context, host string, port int, user, pass, db, table string, limit int) (*Preview, error) {
	if table == "" || strings.ContainsAny(table, "`") {
		return nil, fmt.Errorf("请选择要预览的数据表")
	}
	if db != "" && strings.ContainsAny(db, "`") {
		return nil, fmt.Errorf("数据库名称不合法")
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	dbx, err := OpenMySQL(ctx, host, port, user, pass, db)
	if err != nil {
		return nil, err
	}
	defer dbx.Close()
	ident := quoteMySQL(table)
	if db != "" {
		ident = quoteMySQL(db) + "." + ident
	}
	var total sql.NullInt64
	_ = dbx.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+ident).Scan(&total)
	rows, err := dbx.QueryContext(ctx, "SELECT * FROM "+ident+" LIMIT "+strconv.Itoa(limit+1))
	if err != nil {
		return nil, fmt.Errorf("预览失败：%v", err)
	}
	defer rows.Close()
	cols, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	schema := Schema{}
	for _, c := range cols {
		nullable, _ := c.Nullable()
		schema.Fields = append(schema.Fields, FieldDef{Name: c.Name(), Type: mysqlType(c), Nullable: nullable})
	}
	out := []map[string]any{}
	for rows.Next() {
		holders := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range holders {
			ptrs[i] = &holders[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		rec := map[string]any{}
		for i, c := range cols {
			rec[c.Name()] = cellValue(holders[i])
		}
		out = append(out, rec)
	}
	truncated := len(out) > limit
	if truncated {
		out = out[:limit]
	}
	pv := &Preview{Schema: schema, Rows: out, Truncated: truncated, Limit: limit, Source: "live_source", Mode: "sample"}
	if total.Valid {
		n := total.Int64
		pv.RowCount = &n
	}
	return pv, rows.Err()
}

func quoteMySQL(id string) string { return "`" + strings.ReplaceAll(id, "`", "``") + "`" }

func mysqlType(c *sql.ColumnType) string {
	if d := c.DatabaseTypeName(); d != "" {
		return d
	}
	if c.ScanType() != nil {
		return c.ScanType().String()
	}
	return "UNKNOWN"
}

func cellValue(v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case []byte:
		return string(t)
	case time.Time:
		return t.Format(time.RFC3339)
	default:
		return t
	}
}
