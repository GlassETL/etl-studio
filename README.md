# ETL Studio

企业级自助数据加工平台。本仓库目前只包含 **M7 之前的前端小型技术验证**，不是完整 Studio，也尚未实现 M7 Server。

引擎仓库 [GlassETL/etl-engine](https://github.com/GlassETL/etl-engine) 目前只完成 M0。本仓库不修改引擎协议或测试，也不把尚未实现的引擎能力（工作流协议、Registry、预览、恢复、真实指标）伪造成功。

## 当前范围

已验证：

- Vue 3 + TypeScript + Vite + Element Plus Splitter + Vue Flow 多面板布局
- 动态 JSON Schema 表单（字符串、数字、布尔、枚举、对象、数组、条件必填；不支持的特性明确报错）
- SSE 断线重连状态机，以及本地夹具服务（事件流、断线、重连、缺口补拉）

未开始：M7 Server、M8–M17 页面、引擎 M1–M6。

详细结论见 [`docs/reports/frontend-tech-verification.md`](docs/reports/frontend-tech-verification.md)。

## 本地运行

需要 Node 20.19.x 与 pnpm。先启动夹具，再启动前端：

```bash
cd web
pnpm install
pnpm dev:fixture   # 127.0.0.1:8787，仅验证夹具，不是正式 API
```

另开一个终端：

```bash
cd web
pnpm dev           # 127.0.0.1:5173，/fixture-api 代理到夹具
```

## 验证命令

在 `web/` 目录：

```bash
pnpm lint
pnpm typecheck
pnpm test:unit
pnpm build
pnpm test:e2e      # 会先构建，再使用系统 Google Chrome 无头模式
```

或一次性执行 `pnpm verify`。

## 文档

- [前端技术验证报告](docs/reports/frontend-tech-verification.md)
- [开发计划](docs/studio-development-plan.md)
- [开发进度](docs/development-progress.md)
- [已知问题](docs/known-issues.md)
