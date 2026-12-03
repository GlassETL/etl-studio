# 已知问题

本文件只记录已经观察到或明确未验证的问题。未开始的里程碑不在这里标成缺陷。

## 前端技术验证阶段

1. **官方引擎 / Studio API 尚不存在。** 引擎只完成 M0。页面中的节点目录、示例 schema、SSE 事件都是演示或夹具，不能当作已接入工作流执行、预览或恢复。
2. **生产构建体积偏大。** 全量引入 Element Plus 后，主 JS 约 1.18 MB（gzip 约 382 KB），Vite 给出超过 500 kB 的警告。构建本身成功。M8 应改为按需引入并做路由拆分。
3. **Vitest 5 暂不能用。** 当前箱子是 Node 20.19.2，而 Vitest 5 要求 Node 22+。已锁定 Vitest 4.1.12。
4. **TypeScript 7 暂不能用。** `typescript-eslint@8.74.0` 限制 `typescript < 6.1.0`，已锁定 5.9.3。
5. **Playwright 对 HTML5 `dataTransfer` 拖放可能不完整。** e2e 在拖放未产生节点时会回退到“添加到画布”。点击添加、多端口展示已通过；原生拖放建议在真实浏览器中再确认。
6. **e2e 只覆盖 Chromium（系统 Google Chrome）。** Firefox / WebKit 未跑。
7. **SSE 认证未验证。** 夹具允许匿名访问，也没有 HttpOnly Cookie 或正式事件持久化。
8. **Vue Flow 1.48.2 的坐标 API 名称为 `screenToFlowCoordinate`。** 部分公开示例仍写 `screenToFlowPosition`，以当前类型声明为准。

## 与引擎相关、但不在本仓库修复

- 引擎 M1–M6 未实现，因此无法验证真实工作流 JSON、Registry schema、预览或恢复。
- 财务精度与 DECIMAL 往返已在引擎 M0 报告中验证，不在本前端验证中重复对接。

## M7 已知限制

- Worker 为进程内 goroutine，进程崩溃后遗留 running 状态尚未自动修复（M14）。
- 运行取消未做专门的端到端验收。
- 本机 MySQL 示例口令仅供开发测试，不能用于生产。

## M8 已知限制

- MongoDB、飞书多维表格/电子表格连接器已实现，但本环境无有效凭据，集成标为未验证；测试失败不得显示为成功。
- 引擎 `etl preview` 暂不支持 `--connections`，数据中心的 MySQL 预览由 Studio 服务端查询完成。
- Excel / JSON 文件预览走已实现的引擎节点，本阶段未单独做浏览器验收。

## M9 已知限制

- 节点配置表单尚未落地（M10）。空配置工作流可以保存草稿，但可能无法通过引擎发布校验。
- 画布连线的浏览器拖拽交互未做端到端自动化，规则由单元测试和引擎 validate 覆盖。
