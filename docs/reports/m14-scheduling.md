# Studio M14 验收报告：调度

- 阶段：M14 调度
- 时间：2026-12-03 19:07（Asia/Shanghai）
- 仓库：https://github.com/GlassETL/etl-studio
- 前置：M13 `2be0d27`

## 验收条件与结果

| 条件 | 结果 | 证据 |
| --- | --- | --- |
| cron、时区 | 通过 | 调度使用标准五段 Cron，默认时区 `Asia/Shanghai`。无效表达式返回中文错误。页面提供「每分钟 / 每小时 / 每天 08:00 / 工作日 09:00」点选，自定义 Cron 为可折叠高级项 |
| 重复投递防护 | 通过 | 同一 `schedule_id + slot` 写入 `idempotency_key`。`TestScheduleIdempotencyOverlapCancelLeaseAndDeps` 在同一窗口 Tick 两次只产生一条运行 |
| 重叠限制 | 通过 | 默认 `overlap_policy=skip`、`concurrency_limit=1`。已有 `running` 运行时跳过本次并记录「已有运行未结束，按重叠策略跳过本次」。可选 `queue` 等待上一次结束 |
| 取消 | 通过 | 已有 `POST /runs/{id}/cancel`；测试取消模拟中的阻塞运行，状态为 `canceled` |
| 宕机状态修复；不盲目重试 Sink | 通过 | 运行持有 `lease_until`，Worker 心跳续约。租约过期或进程启动时的遗留 `running` 运行被标为 `failed`，错误为「工作进程失联，未自动重放 Sink。如需继续请使用恢复，并确认目标写入协议。」不会自动启动引擎或传递 `--replay-sinks`。错过多个窗口时 `misfire=skip` 不补跑历史次数 |
| 依赖触发，防止循环 | 通过 | 数据集发布成功后触发依赖该数据集的调度，同一版本只投递一次。把 A、B 互相依赖会返回「循环依赖」并拒绝保存 |

测试（2026-12-03 19:06–19:07 Asia/Shanghai）：

```
go test ./... -count=1            # ok，17.582s，含调度幂等、重叠跳过、取消、租约修复、依赖与循环检测
pnpm typecheck
pnpm test:unit                    # 22 passed
pnpm build
CI=1 playwright test              # 11 passed，含 schedules.spec.ts
```

## 实现摘要

- 表：`schedules`、`schedule_dependencies`；`runs` 增加租约与 `trigger_source` / `schedule_id` / `scheduled_slot`。
- 进程内每 2 秒 Tick：到期触发、启动排队运行、回收过期租约、按调度超时取消。只执行已发布工作流版本。
- 调度页：`/schedules`。运行中心仍用于查看/取消具体运行。

## 已知问题

- 无。MongoDB / 飞书集成仍未验证，本阶段未使用、未伪造成功。
