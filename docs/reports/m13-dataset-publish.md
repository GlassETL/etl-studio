# Studio M13 验收报告：数据集发布

- 阶段：M13 数据集发布
- 时间：2026-12-03 19:00（Asia/Shanghai）
- 仓库：https://github.com/GlassETL/etl-studio
- 前置：M12 `4c94229`

## 验收条件与结果

| 条件 | 结果 | 证据 |
| --- | --- | --- |
| 版本化输出；先暂存校验再切换可见指针 | 通过 | `POST /datasets/{id}/publish` 将运行产物复制到 `DataDir/published/{datasetId}/{versionId}/`，版本先记为 `staging`，校验通过后才把 `datasets.current_version_id` 切到新版本并标为 `published`、`protected` |
| 发布失败时旧版本仍可用 | 通过 | `TestDatasetPublishKeepsOldVersionBindingAndPruneSafety`：成功发布 v1 后，对不存在的节点再发布返回错误（含「已保留旧版本」）；`current_version_id` 仍指向 v1；失败记录状态为 `failed`。预览仍从已发布 v1 读取，不会重查实时源 |
| 下游绑定版本并记录实际解析 | 通过 | 绑定支持 `fixed` / `latest`。v2 发布后，固定绑定仍解析到 v1，最新绑定解析到 v2。创建下游运行时写入 `run_inputs.resolved_version_id`，`GET /runs/{id}` 返回 `inputs` |
| 清理不误删已发布数据 | 通过 | 清理计划把 `/published/` 路径、被引用副本和已锁定运行排除出候选。执行后返回「已发布数据不会被删除」。测试在清理后仍能预览当前版本和指定的 v1。页面「预览清理计划 / 执行清理」同样保留已发布预览 |
| 四个独立动作 | 通过 | 保存草稿、发布工作流、执行、发布数据集结果分开操作。创建 `etl.published` 数据集不会自动发布；须在数据集页或运行详情选择成功运行的节点产物后再发布 |

测试（2026-12-03 19:00–19:00 Asia/Shanghai）：

```
go test ./server/... -count=1                 # ok，18.251s，含发布失败保留 v1、fixed/latest 解析、清理不删已发布副本
pnpm typecheck
pnpm test:unit                               # 22 passed
pnpm build
CI=1 playwright test                         # 10 passed，含 publish.spec.ts
```

## 实现摘要

- 新类型 `etl.published`（ETL 发布结果）。数据集页可从成功运行的节点/端口发布版本、预览指定版本、绑定下游工作流、生成并执行清理计划。运行详情在成功后可「发布为数据集」。
- 引擎清单通常不含 Sink 写出文件。Studio 根据工作流配置解析 `sink.*` 的 `path`（例如 `src/output/sales.parquet`）并并入产物列表，发布时可选择 `output / out`。未改已验收的引擎协议。
- 已发布预览走独立存储副本（`source=published_dataset`），不调用 `SaveDatasetSchema`，因此预览不会误切当前版本指针。
- 凭证不会回传。默认数据源中 MongoDB / 飞书仍标未验证，本阶段未伪造成功。

## 已知问题

- 无。清理计划在共享 e2e 库存在大量历史运行时曾因对工作区做全树 Walk 而过慢，已改为只解析明确路径。
