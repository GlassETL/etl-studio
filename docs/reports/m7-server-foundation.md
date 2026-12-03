# Studio M7 验收报告：Server 基础

- 阶段：M7 Server 基础
- 时间：2026-12-03 18:00（Asia/Shanghai）
- 仓库：https://github.com/GlassETL/etl-studio
- 契约：`openapi/openapi.yaml`（先定义，后实现）
- 引擎依赖：本机 `/tmp/etl-engine`（对应 GlassETL/etl-engine `733422b`，M6）

## 验收条件与结果

| 条件 | 结果 | 证据 |
| --- | --- | --- |
| 导入真实引擎工作流并执行 | 通过 | `TestImportPublishRunVersionIsolation` 导入 `examples/sku_sales.json` 与 `data/orders.csv`，校验通过后发布并执行，状态为 `succeeded`，记录真实 `engine_run_id` |
| 版本隔离 | 通过 | 发布 v1 并运行后修改草稿名称再发布 v2；历史运行仍绑定 v1；新的草稿运行生成独立 snapshot 版本 |
| 越权拒绝 | 通过 | 无令牌返回 401（`UNAUTHORIZED` / 中文说明）；用户 Bob 访问 Alice 的项目、工作流、运行均返回 403 |
| 真实事件与产物索引 | 通过 | 从引擎 `events.jsonl` 入库，含 `run_status` 与 `node_status`；从 `manifest.json` 索引产物 URI / checksum / state，而非前端占位 |
| 最小鉴权落地 | 通过 | 用户名密码登录、SHA-256 会话、HttpOnly Cookie 或 Bearer；写接口校验项目成员角色（owner/admin/editor/viewer） |

测试命令与结果（2026-12-03 17:58–18:00 Asia/Shanghai，真实 MySQL 8.0.46 @ 127.0.0.1:13306，库 `etl_studio_test`）：

```
go test ./server/internal/api/ -count=1
ok  	github.com/GlassETL/etl-studio/server/internal/api	1.424s
```

三次关键用例均使用真实引擎进程，没有 Mock 成功状态。

## 实现摘要

- Go + Gin 服务：`server/cmd/studio`，元数据 MySQL 8.0 迁移见 `server/internal/store/sql/001_init.sql`。
- Worker 将冻结的工作流版本写出后调用 `etl run`，轮询引擎工作目录，把事件、报告节点状态、清单产物写入元数据库。元数据库只保存索引，不存放 Parquet 正文。
- 草稿试运行会先生成不可变 `snapshot` 版本再执行；`published` 版本单独编号，互不覆盖。
- 节点目录与校验直接调用 `etl nodes` / `etl validate`，保留引擎中文标题与 UI hints，供后续可视化表单使用。
- 本机专用 mysqld 由 `scripts/start-mysql.sh` 拉起，监听 `127.0.0.1:13306`，不占用其他项目的 3307 实例。

## 未纳入 M7 / 未验证项

- 连接、数据集、Schema 预览页面（M8）。
- 编辑预览与运行中心完整 SSE 页面（M11–M12）；本阶段提供了事件 JSON 快照与基础 SSE 流，未做浏览器验收。
- 调度、发布数据集、细粒度协作与审计查询页面（M13–M15）。
- 生产级 HTTPS、密码策略与外部 IdP 未做。默认引导用户依赖 `STUDIO_BOOTSTRAP_PASSWORD`。
- 示例库密码 `studio-dev-only` 仅用于本机开发与测试，不得用于生产。

## 风险与后续

- Worker 当前为单机进程内 goroutine，崩溃后遗留 `running` 状态的修复放在 M14。
- 运行取消依赖状态标记与进程组 SIGTERM，未在本阶段做完整取消验收。
- 引擎二进制路径由 `STUDIO_ENGINE_BIN` 配置，部署时必须显式指定。
