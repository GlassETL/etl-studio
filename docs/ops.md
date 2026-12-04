# ETL Studio 运维手册

适用版本：Studio 0.1.0-m17。时区默认 Asia/Shanghai。

## 组成

- **studio**：Go API 与 Worker（同一进程，`server/cmd/studio`）。调用本机或挂载的 `etl` 引擎二进制。
- **web**：Vue 静态资源，经 Nginx 反代 `/api/`。
- **MySQL 8.0.46**：仅本栈使用的元数据库。不要复用共享实例（例如 3307）。
- **DataDir**：运行工作区、发布副本、密钥保险库（`secrets/`，权限 0600）。备份元数据时请另行备份该目录。

## 容器化

编排见 `deploy/docker-compose.yml`，镜像定义见 `deploy/Dockerfile.studio` 与 `deploy/Dockerfile.web`。

```bash
export STUDIO_MYSQL_PASSWORD=... STUDIO_BOOTSTRAP_PASSWORD=... MYSQL_ROOT_PASSWORD=...
export ETL_ENGINE_BIN=/绝对路径/etl
docker compose -f deploy/docker-compose.yml up --build -d
```

Compose 为 MySQL / Studio / Web 设置了 CPU 与内存上限。应用层可通过 `STUDIO_MAX_CONCURRENT_RUNS` 限制同一工作流并发运行数（0 表示不额外限制，调度自身仍有重叠策略）。

注意：

- 默认把主机 `127.0.0.1:13306` 映射到容器内 MySQL、`127.0.0.1:8080` 映射到 Nginx。若本机这两个端口已被占用，请直接修改 compose 中的 published 端口；用第二个 compose 文件追加 `ports` 时 Docker Compose 会合并而不是替换，仍会尝试绑定原来的 13306/8080。
- 首次启动时入口脚本会把 `STUDIO_DATA_DIR` 的属主改为 `studio`（uid 999），避免空数据卷为 root 所有导致无法创建 `secrets/`。
- 挂载的 `etl` 引擎含 CGO/DuckDB，必须与运行镜像的 glibc/libstdc++ 匹配。`Dockerfile.studio` 运行阶段使用 Debian Trixie 并安装 `libstdc++6`。在较新主机上编译的引擎不要挂进旧版 Bookworm 容器。
- ClickHouse 不是默认或唯一落库方式。发布数据集、本地 Parquet/CSV、S3 兼容对象存储（如 RustFS）与可选的 ClickHouse 是并列路径。

## 备份与恢复

元数据：

```bash
scripts/backup-metadata.sh /path/to/backups
# 输出 etl_studio-YYYYMMDD-HHMMSS.sql
scripts/restore-metadata.sh /path/to/backups/etl_studio-....sql
```

恢复会覆盖目标库中的同名表，执行前必须再做一份新备份。密钥目录与 `DataDir/published`、运行产物需与数据库备份一起归档，否则已发布指针可能找不到文件。

升级前：先备份元数据和 DataDir，再替换二进制/镜像并启动（进程启动时自动执行 migrations）。回滚：恢复升级前的备份，再启动旧版二进制。不要对已执行的 migration 做自动反向操作。

## 故障

- Worker 租约过期或进程重启后，遗留 `running` 运行会被标为失败，错误说明「未自动重放 Sink」。需人工确认写入协议后使用恢复入口。
- 调度错过多个窗口且 `misfire=skip` 时不补跑历史次数。
- `/api/v1/health` 报告 MySQL 与引擎可达性。

## 安全

- 会话 Cookie `studio_session` 为 HttpOnly；前端也可用 Bearer。不要把令牌放进 URL。
- 连接密码、飞书密钥只进保险箱，接口只返回 `has_secret`，审计日志不记录密钥。
- API 增加 `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Cache-Control: no-store`。
- 生产必须设置强 `STUDIO_BOOTSTRAP_PASSWORD`，并限制 MySQL 仅监听必要地址。

## OpenMetadata

可选。未设置 `STUDIO_OPENMETADATA_URL` 时，项目内血缘与影响分析仍然可用。
