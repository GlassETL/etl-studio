# Studio M12 验收报告：运行中心

- 阶段：M12 运行中心
- 时间：2026-12-03 18:46（Asia/Shanghai）
- 仓库：https://github.com/GlassETL/etl-studio
- 前置：M11 `b112345`

## 验收条件与结果

| 条件 | 结果 | 证据 |
| --- | --- | --- |
| 注入中间节点失败 | 通过 | `TestMidNodeFailureBlockedSinkAndSSEResume` 在 `filter` 之后插入 `transform.sql`（运行未加 `--allow-sql`，用于注入失败）。运行状态为 `failed`；`orders`/`valid` 为 `succeeded`，`boom` 为 `failed`，下游 `sink.csv` 为 `blocked` 或 `skipped`，不会把上游也标成失败 |
| 失败/阻塞准确 | 通过 | 同上。运行中心详情页用中文显示「失败」「阻塞/跳过」「成功」。Playwright `runs.spec.ts` 断言 `boom=失败`、`out=阻塞|跳过`、`orders=成功` |
| 断线重连不丢状态 | 通过 | 事件接口支持 `Last-Event-ID` 与 `after_sequence`。从中间序号续传时不会重放已收到的 sequence。详情页 SSE 使用 Bearer + Last-Event-ID，断线后重连并保留已收事件；同时以运行快照补齐节点状态。验证页既有 SSE 夹具重连用例仍通过 |
| 过期/归档失败明确 | 通过 | 产物列表返回 `state_label`（已过期、归档失败）与 `state_note`（「不会重新查询实时数据源」）。测试写入 `expired`/`archive_failed` 后断言中文说明出现 |
| 运行列表、锁定、恢复入口 | 通过 | `GET /projects/{id}/runs`、`GET /workflows/{id}/runs`。`POST/DELETE /runs/{id}/pin` 调用引擎 `runs pin/unpin` 并保存 `pinned`。`POST /runs/{id}/resume` 在已有 Sink 写入成功时返回 `409 SINK_ALREADY_WRITTEN`，不会自动重放外部 Sink |

测试（2026-12-03 18:45–18:46 Asia/Shanghai）：

```
go test ./server/internal/api/ -count=1    # ok，15.867s，含中途失败、SSE 续传、归档失败说明、Sink 已写入拒绝恢复
pnpm typecheck
pnpm test:unit                             # 22 passed
CI=1 playwright test                       # 9 passed，含 runs.spec.ts
```

## 实现摘要

- 运行中心页面：`/runs` 列表，`/runs/:id` 详情（节点、产物、SSE、锁定、取消、恢复）。
- 恢复创建新 run（`parent_run_id`），且默认不向引擎传递 `--replay-sinks`。
- 中途失败用例仅用于验收注入，不是产品主路径；主路径仍是可视化节点，不必写 SQL。

## 未纳入 / 限制

- 数据集版本化发布属于 M13。
- 调度、协作、治理、部署分属 M14–M17。
- 恢复在 Sink 已写入时拒绝自动重放，需按目标写入协议另行确认。
