# 开发进度

只记录已经发生的事实，不把计划写成完成。

## 前端技术验证（M7 之前）

已完成。锁定 Vue 3.5、Vite 8、Element Plus 2.14、Vue Flow 1.48、Vitest 4、Playwright 1.65。报告见 [frontend-tech-verification.md](reports/frontend-tech-verification.md)。对应提交：`e9718ae`。

可视化主路径约束已写入 [visualization.md](visualization.md) 与根 README。对应提交：`ac6f271`。

## M7 Server 基础

已完成并通过验收（2026-12-03 Asia/Shanghai）。报告见 [m7-server-foundation.md](reports/m7-server-foundation.md)。对应提交：`986165e`。

## M8 数据中心

已完成并通过验收（2026-12-03 Asia/Shanghai）。报告见 [m8-data-center.md](reports/m8-data-center.md)。

- 连接 / 数据集 / 文件页面已接到真实 M7/M8 API
- CSV、Parquet、本机 MySQL 的创建、Schema、预览已用真实引擎/数据库验证
- MongoDB、飞书连接器已落地，无凭据场景明确失败且不伪装成功；凭证不回传

## M9 Studio 画布

已完成并通过验收（2026-12-03 Asia/Shanghai）。报告见 [m9-canvas.md](reports/m9-canvas.md)。

## 后续

M10 起完善配置交互（字段选择、Filter/Join/Aggregate/Allocation 表单，配置符合引擎 schema）。
