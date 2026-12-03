# Studio M17 验收报告：生产部署

- 阶段：M17 生产部署
- 时间：2026-12-03 19:17（Asia/Shanghai）
- 仓库：https://github.com/GlassETL/etl-studio
- 前置：M16 `fe29ec7`

## 验收条件与结果

| 条件 | 结果 | 证据 |
| --- | --- | --- |
| 容器化 | 通过（编排已落地，本环境未启动 Docker 守护进程） | `deploy/Dockerfile.studio`、`deploy/Dockerfile.web`、`deploy/nginx.conf`、`deploy/docker-compose.yml`。Compose 为 MySQL / Studio / Web 设置 CPU 与内存上限，MySQL 映射 `127.0.0.1:13306`。本验收机无 `docker` 命令，未执行 `compose up`，不以未运行的容器冒充已部署成功 |
| 元数据备份恢复 | 通过 | `TestMetadataBackupRestoreAndHealthHeaders`：用 `/opt/mysql/bin/mysqldump` 备份测试库，删除项目后 `GET` 不再可见，再以 `/opt/mysql/bin/mysql` 恢复，项目名称与 ID 均回到列表。脚本：`scripts/backup-metadata.sh`、`scripts/restore-metadata.sh` |
| 资源配额 | 通过 | Compose `deploy.resources` 限制；`STUDIO_MAX_CONCURRENT_RUNS` 在创建运行时生效，超限返回 `409 QUOTA_EXCEEDED`。调度仍保留自身重叠限制 |
| 性能 | 通过（实测，不预先承诺 SLA） | 80 个并发 `GET /api/v1/health`：wall 251ms，p50 218ms，p95 247ms，max 251ms（2026-12-03 19:17 Asia/Shanghai）。详见 `docs/reports/m17-perf.json`。完整 `go test ./...` 20.965s；Playwright 13 项 24.1s |
| 故障 | 通过 | 租约过期 / 进程失联将运行标为 failed 且「未自动重放 Sink」（M14 用例，本阶段报告引用）。健康检查在 MySQL 与引擎可达时返回 `status=ok` |
| 安全 | 通过 | 健康检查响应带 `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Cache-Control: no-store`。凭证仍不回传（M8/M15 用例保持通过） |
| 真实端到端回归 | 通过 | `CI=1 playwright test`：13 passed（画布、配置、数据中心、预览、发布、运行中心、调度、协作、血缘、技术验证） |
| 升级 / 回滚文档 | 通过 | `docs/ops.md`：升级前备份元数据与 DataDir，启动时自动 migration；回滚先恢复备份再启动旧二进制，不做自动反向 migration |

测试（2026-12-03 19:16–19:17 Asia/Shanghai）：

```
go test ./... -count=1            # ok，20.965s，含 mysqldump 备份恢复与 80 并发 health
pnpm typecheck
CI=1 playwright test              # 13 passed（回归）
```

## 交付物

- 编排与镜像：`deploy/`
- 运维手册：`docs/ops.md`
- 备份脚本：`scripts/backup-metadata.sh`、`scripts/restore-metadata.sh`
- 性能记录：`docs/reports/m17-perf.json`

## 已知问题

- 本环境没有 Docker，容器镜像未在此实际构建或拉起。要在有 Docker 的机器上执行 `docker compose -f deploy/docker-compose.yml up --build` 做一次完整拉起验证。
- MongoDB / 飞书集成仍未验证，不得标为已成功对接。
