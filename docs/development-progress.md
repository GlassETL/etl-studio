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

## M10 配置交互

已完成并通过验收（2026-12-03 Asia/Shanghai）。报告见 [m10-config.md](reports/m10-config.md)。对应提交：`2da9790`。

## M11 预览

已完成并通过验收（2026-12-03 Asia/Shanghai）。报告见 [m11-preview.md](reports/m11-preview.md)。对应提交：`b112345`。

## M12 运行中心

已完成并通过验收（2026-12-03 Asia/Shanghai）。报告见 [m12-run-center.md](reports/m12-run-center.md)。对应提交：`4c94229`。

## M13 数据集发布

已完成并通过验收（2026-12-03 19:00 Asia/Shanghai）。报告见 [m13-dataset-publish.md](reports/m13-dataset-publish.md)。

- 版本化发布：先暂存校验再切换可见指针；失败时旧版本仍可用
- 下游可绑定固定版本或最新已发布版本，运行记录实际解析版本
- 清理计划不会删除已发布副本

## M14 调度

已完成并通过验收（2026-12-03 19:07 Asia/Shanghai）。报告见 [m14-scheduling.md](reports/m14-scheduling.md)。

## M15 企业协作

已完成并通过验收（2026-12-03 19:11 Asia/Shanghai）。报告见 [m15-collaboration.md](reports/m15-collaboration.md)。

## M16 数据治理

已完成并通过验收（2026-12-03 19:14 Asia/Shanghai）。报告见 [m16-governance.md](reports/m16-governance.md)。

## M17 生产部署

已完成并通过验收（2026-12-03 19:17 Asia/Shanghai）。报告见 [m17-production.md](reports/m17-production.md)。运维手册见 [ops.md](ops.md)。

Studio M7–M17 均已在本仓库完成真实验收。
