# 开发进度

只记录已经发生的事实，不把计划写成完成。

## 前端技术验证（M7 之前）

已完成。锁定 Vue 3.5、Vite 8、Element Plus 2.14、Vue Flow 1.48、Vitest 4、Playwright 1.65。报告见 [frontend-tech-verification.md](reports/frontend-tech-verification.md)。对应提交：`e9718ae`。

可视化主路径约束已写入 [visualization.md](visualization.md) 与根 README。对应提交：`ac6f271`。

## M7 Server 基础

已完成并通过验收（2026-12-03 Asia/Shanghai）。报告见 [m7-server-foundation.md](reports/m7-server-foundation.md)。

- OpenAPI 契约：`openapi/openapi.yaml`
- 服务：`server/cmd/studio`（Gin + MySQL 8.0 + Worker 调用真实引擎）
- 验收测试：`go test ./server/internal/api/`（导入 sku_sales、真实执行、版本隔离、401/403、事件与产物索引）

## 后续

M8 起将 `web/` 验证骨架接到真实 M7 API，建设数据中心（连接 / 数据集 / 文件），默认数据源覆盖 MySQL、MongoDB、飞书多维表格、飞书电子表格、CSV、Excel、Parquet、JSON。
