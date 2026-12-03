# Studio M10 验收报告：可视化配置交互

- 阶段：M10 配置交互
- 时间：2026-12-03 18:36（Asia/Shanghai）
- 仓库：https://github.com/GlassETL/etl-studio

## 验收条件与结果

| 条件 | 结果 | 证据 |
| --- | --- | --- |
| JSON Schema 表单与字段选择 | 通过 | 右侧配置面板按引擎 `config_schema` / `ui_hints` 渲染；CSV 等源可声明路径与字段。Filter / Join / Aggregate / Allocation / Expression 使用专用表单（中文标签，字段点选，表达式可折叠查看结构），主路径不必手写 SQL 或 JSON |
| 生成配置符合真实引擎 schema | 通过 | 连接使用 `join_type` + `keys[]{left,right}`，过滤使用 `condition`，分摊使用 `source_id_field` / `amount_field` / `target_keys` / `method` / `precision` 与 amounts/weights 端口。复合连接与分摊工作流通过 `etl validate` 并真实执行 |
| 字段失效可见 | 通过 | `staleFields` 在上游已声明字段时，对不存在的字段给出中文提示「字段「qty」在当前输入中不存在」。单元测试与 Playwright `config.spec.ts` 均覆盖。上游 schema 未知时不假装失效 |
| 复合 Join 可执行 | 通过 | `TestCompositeJoinAndAllocationExecute` 上传 `sku+region` 双键订单/成本 CSV，发布并运行。输出 `joined_region.csv` 为 3 行（按 sku+region 对齐，而不是只按 sku 产生笛卡尔积），含 `unit_cost` |
| Allocation 可执行 | 通过 | 同一测试导入引擎示例 `sku_allocation.json`（fees / dept_weights），发布并运行，写出 `allocation.csv` |
| 空配置不得发布成功 | 通过 | 前端发布前拦截并显示「请完善「…」，空配置不能发布」。服务端 `publish` 在引擎校验之前返回 `400 EMPTY_CONFIG`。`TestEmptyJoinConfigCannotPublish` 对空 `transform.join` 断言不是 201 |

测试（2026-12-03 18:27–18:35 Asia/Shanghai）：

```
pnpm typecheck
pnpm test:unit                               # 22 passed（含 fields.spec.ts）
go test ./server/internal/api/ -count=1      # ok，14.102s，含空发布拒绝与复合 Join / 分摊真实执行
CI=1 pnpm exec playwright test               # 7 passed，含 config.spec.ts
```

## 实现摘要

- 画布选中节点后，在右侧用表单编辑配置；节点清单可点击选中。
- 客户端按上游声明列推导字段，供下拉选择；失效字段在表单下红色提示。
- 服务端以引擎 schema 为最终依据：空配置先被 Studio 拒绝，其余仍走 `etl validate` 再发布。
- 画布连线拖拽仍以 M9 为准；配置 e2e 用草稿接口补一条上游边，以便检查字段失效。

## 未纳入 / 限制

- 预览样例/全量、超时取消与历史预览缓存属于 M11。
- 运行中心、发布数据集、调度、协作、治理、部署分属 M12–M17。
- MongoDB / 飞书连接仍标未验证，不得伪装成功；凭证不回传。
