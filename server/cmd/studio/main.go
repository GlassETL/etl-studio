package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	_ "github.com/go-sql-driver/mysql"

	"github.com/GlassETL/etl-studio/server/internal/api"
	"github.com/GlassETL/etl-studio/server/internal/config"
	"github.com/GlassETL/etl-studio/server/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败：%v", err)
	}
	st, err := store.Open(cfg.MySQLDSN)
	if err != nil {
		log.Fatalf("打开元数据库失败：%v", err)
	}
	defer st.Close()
	if strings.TrimSpace(cfg.BootstrapPassword) != "" {
		if _, err := st.EnsureUser(context.Background(), cfg.BootstrapUser, cfg.BootstrapPassword); err != nil {
			log.Fatalf("初始化管理员失败：%v", err)
		}
	} else {
		log.Printf("未设置 STUDIO_BOOTSTRAP_PASSWORD，跳过管理员引导；请先创建用户后再登录")
	}
	srv := api.New(cfg, st)
	bg, stop := context.WithCancel(context.Background())
	defer stop()
	srv.StartBackground(bg)
	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
		<-ch
		stop()
	}()
	log.Printf("ETL Studio %s 监听 %s（引擎 %s）", config.Version, cfg.Listen, cfg.EngineBin)
	if err := http.ListenAndServe(cfg.Listen, srv.Router()); err != nil {
		log.Printf("服务退出：%v", err)
		os.Exit(1)
	}
}
