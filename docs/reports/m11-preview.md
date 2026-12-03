# Studio M11 验收报告：预览

- 阶段：M11 预览
- 时间：2026-12-03 18:41（Asia/Shanghai）
- 仓库：https://github.com/GlassETL/etl-studio
- 前置：M10 `2da9790`；引擎预览使用含空边修复的 `/tmp/etl-engine`

## 验收条件与结果

| 条件 | 结果 | 证据 |
| --- | --- | --- |
| 编辑预览任务，样本/完整明确 | 通过 | `POST /api/v1/workflows/{id}/preview` 返回 202。`mode=sample/full`，`mode_label` 为「样例预览」「完整预览」，并带中文限制说明。样例默认最多 100 行，完整最多 1000 行。画布底部可切换并开始预览 |
| 无 Sink 副作用 | 通过 | `TestEditPreviewSampleFullNoSinkSideEffectPaginationAndTimeout` 预览带 `sink.parquet` 的工作流（目标为输出节点输入），`output/should_not_write.parquet` 未写出。引擎 `etl preview` 对 Sink 改为读取上游 |
| 超时可取消 | 通过 | 支持 `timeout_ms` 与 `POST /previews/{id}/cancel`。超时后状态为 `canceled`，说明「预览已超时并取消，不会继续查询数据源」。取消接口可将未结束任务标为已取消 |
| 历史预览不读取实时源 | 通过 | `POST /runs/{id}/nodes/{node}/ports/{port}/preview` 调用 `etl runs preview`，只读已提交产物。改写源 CSV 后再次 GET 同一快照不含新值。删除产物后再次预览失败，错误含「不会重新查询实时数据源」，不会冒充成功 |
| 输入/输出 Schema 与服务端分页 | 通过 | 预览结果含 schema、rows、row_count、truncated。分页 `offset/limit` 切本次快照，不重跑引擎；源文件被改后分页结果不变 |

测试（2026-12-03 18:39–18:40 Asia/Shanghai）：

```
go test ./server/internal/api/ -count=1    # ok，14.675s，含 M11 编辑/历史预览
pnpm typecheck
pnpm test:unit                             # 22 passed
CI=1 playwright test                       # 8 passed，含 preview.spec.ts（样例标识与 000123）
```

## 实现摘要

- 预览任务表 `preview_jobs`；异步 202，状态可轮询；结果落快照后再分页。
- 编辑预览复制项目文件并调用 `etl preview`；历史预览使用运行工作目录与引擎 run id。
- 画布预览面板：样例/完整切换、开始、取消、表格与翻页，中文警告。
- 工作流中若含 `source.mysql` / MongoDB / 飞书节点，编辑预览诚实失败（引擎 CLI 仍无 `--connections`），不伪装成功。此类源请继续走数据中心已验证预览。

## 未纳入 / 限制

- 运行中心完整 SSE 页面、失败/阻塞展示与中途注入故障属于 M12。
- 工作流编辑预览尚不能把连接凭据传给引擎。
- 敏感列掩码、受控导出等增强未在本阶段展开。
