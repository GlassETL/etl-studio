# Studio M9 验收报告：画布

- 阶段：M9 Studio 画布
- 时间：2026-12-03 18:20（Asia/Shanghai）
- 仓库：https://github.com/GlassETL/etl-studio

## 验收条件与结果

| 条件 | 结果 | 证据 |
| --- | --- | --- |
| 多输入 DAG | 通过 | 节点库来自真实 `/api/v1/nodes`。可添加两个 `source.csv` 与 `transform.join`（left/right 端口来自引擎定义）。单元测试允许 left+right，拒绝占用同一非多输入端口与非法端口 |
| 保存重载一致 | 通过 | 浏览器：添加 3 个节点、保存草稿、刷新后仍为 3 个且含 `transform.join`。服务端：布局坐标往返，节点 ID 保持不变 |
| 非法边拒绝 | 通过 | 前端 `validateEdge` 拒绝自连、未知端口、端口占用、环路（中文说明）。`TestDraftLayoutDoesNotPolluteExecutionJSON` 把第二条边接到 `join.left` 后，`etl validate` 返回 `ok: false` 且有中文说明 |
| 布局不污染执行 JSON | 通过 | 草稿的 `definition` 不含 `layout`/`x`/`y`；`layout` 单独存储。导出「执行 JSON」无 `layout` 与 `position` |

测试（2026-12-03 18:15–18:20 Asia/Shanghai）：

```
pnpm lint
pnpm typecheck
pnpm test:unit     # 19 passed（含 edge-rules）
go test ./server/internal/api/ -count=1    # ok，约 12.8s，含 TestDraftLayoutDoesNotPolluteExecutionJSON
CI=1 pnpm test:e2e / playwright canvas.spec  # 画布用例通过；全量 e2e 见本报告提交前复跑
```

## 实现摘要

- 页面：`/workflows` 列表，`/workflows/:id` 画布（Vue Flow + 真实节点目录，中文名称与分组）。
- 撤销/重做基于定义+布局快照（使用 JSON 克隆，避免对 Vue 代理调用 `structuredClone` 失败）。
- 「导出执行 JSON」只下载引擎工作流，不包含画布坐标。

## 未纳入 / 限制

- 节点配置表单（Filter/Join/Aggregate/Allocation）属于 M10；本阶段可先搭结构，空配置可能无法通过发布校验。
- 画布上连线的浏览器拖拽交互未做端到端自动化（端口规则有单测与引擎校验覆盖）。
- 自定义节点在极小高度容器中的端口文字可见性依赖面板高度，节点清单作为稳定验收入口。
