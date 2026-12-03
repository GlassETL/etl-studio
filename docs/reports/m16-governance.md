# Studio M16 验收报告：数据治理

- 阶段：M16 数据治理
- 时间：2026-12-03 19:14（Asia/Shanghai）
- 仓库：https://github.com/GlassETL/etl-studio
- 前置：M15 `af8b1c1`

## 验收条件与结果

| 条件 | 结果 | 证据 |
| --- | --- | --- |
| 跨工作流血缘可查 | 通过 | `TestLineageImpactUnknownSQLAndOpenMetadataOptional`：sku_sales 发布为数据集并绑定下游工作流后，`GET /projects/{id}/lineage` 包含源文件 `orders.csv`、源工作流、已发布数据集和下游工作流，以及 writes / binds 边 |
| 影响分析 | 通过 | `GET /projects/{id}/impact?kind=dataset&id=` 的 downstream 包含绑定了该数据集的下游工作流。血缘页点击资产可查看上下游 |
| 未知字段映射明确 | 通过 | 含 `transform.sql` 的工作流在血缘中产生 `unknown=true` 且中文说明「字段级血缘未知，不会编造字段映射」 |
| 可选 OpenMetadata，关闭不影响核心 | 通过 | `GET /integrations/openmetadata` 在未配置 `STUDIO_OPENMETADATA_URL` 时 `enabled=false`，并说明核心血缘仍可用。未配置时 lineage/impact 正常返回 |

测试（2026-12-03 19:14 Asia/Shanghai）：

```
go test ./... -count=1            # ok，19.704s
pnpm typecheck && pnpm test:unit  # 22 passed
pnpm build
CI=1 playwright test              # 13 passed，含 lineage.spec.ts
```

## 实现摘要

- 血缘由工作流定义、文件路径、数据集绑定和发布来源运行实时计算，不依赖 OpenMetadata。
- 页面：`/lineage`。Filter / Join / Aggregate 记录已知字段；SQL 标未知。

## 已知问题

- OpenMetadata 仅提供配置探测，未做联调验证。无凭据时不得标为已验证。
