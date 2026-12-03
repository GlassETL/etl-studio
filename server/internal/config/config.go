package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const Version = "0.1.0-m17"

// Config is the Studio server configuration, loaded from the environment.
type Config struct {
	Listen            string
	MySQLDSN          string
	EngineBin         string
	DataDir           string
	BootstrapUser     string
	BootstrapPassword string
	SessionTTL        time.Duration
	MaxConcurrentRuns int
}

func Load() (Config, error) {
	c := Config{
		Listen:            env("STUDIO_LISTEN", "127.0.0.1:8788"),
		MySQLDSN:          env("STUDIO_MYSQL_DSN", "studio:studio-dev-only@tcp(127.0.0.1:13306)/etl_studio?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4&multiStatements=true"),
		EngineBin:         env("STUDIO_ENGINE_BIN", ""),
		DataDir:           env("STUDIO_DATA_DIR", ""),
		BootstrapUser:     env("STUDIO_BOOTSTRAP_USER", "admin"),
		BootstrapPassword: os.Getenv("STUDIO_BOOTSTRAP_PASSWORD"),
		SessionTTL:        12 * time.Hour,
		MaxConcurrentRuns: envInt("STUDIO_MAX_CONCURRENT_RUNS", 0),
	}
	if c.EngineBin == "" {
		c.EngineBin = discoverEngine()
	}
	if c.DataDir == "" {
		wd, _ := os.Getwd()
		c.DataDir = filepath.Join(wd, ".local", "data")
	}
	if err := os.MkdirAll(c.DataDir, 0o750); err != nil {
		return c, fmt.Errorf("创建数据目录失败：%w", err)
	}
	return c, nil
}

func discoverEngine() string {
	candidates := []string{
		os.Getenv("ETL_ENGINE_BIN"),
		"/tmp/etl-engine",
		"/workspace/etl-engine/bin/etl",
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "..", "..", "etl-engine", "bin", "etl"))
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return "etl"
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// TestDSN is the isolated test database DSN (same instance, different schema).
func TestDSN() string {
	if v := strings.TrimSpace(os.Getenv("STUDIO_TEST_MYSQL_DSN")); v != "" {
		return v
	}
	return "studio:studio-dev-only@tcp(127.0.0.1:13306)/etl_studio_test?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4&multiStatements=true"
}

func envInt(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return def
	}
	return n
}
