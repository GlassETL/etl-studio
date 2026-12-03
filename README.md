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

## 仓库结构

- `openapi/openapi.yaml`：Studio API 契约（先定义，后实现）。
- `server/`：Go + Gin 平台服务、MySQL 迁移、Worker（调用 ETL Engine CLI）。
- `web/`：Vue 3 前端。M7 之前为技术验证骨架；从 M8 起对接真实 API。
- `scripts/start-mysql.sh`：启动本机专用 MySQL 8.0（127.0.0.1:13306）。

## 本地运行

### Server（M7）

需要本机 MySQL（推荐使用仓库脚本拉起专用实例）和已构建的 ETL Engine 可执行文件。

```bash
./scripts/start-mysql.sh
export STUDIO_ENGINE_BIN=/tmp/etl-engine   # 或 etl-engine 仓库构建产物
export STUDIO_BOOTSTRAP_PASSWORD=change-me
export STUDIO_DATA_DIR=.local/data
go test ./server/internal/api/
go run ./server/cmd/studio                 # 默认 127.0.0.1:8788
```

环境变量示例见 `.env.example`。默认加工路径仍面向可视化表单；服务端只代理引擎，前端不直连 MySQL、ClickHouse 或对象存储。

### 数据中心（M8）

先启动 Server，再启动前端（`web/pnpm dev`）。浏览器打开 http://127.0.0.1:5173 登录后，可在「文件 / 数据连接 / 数据集」中用表单完成上传、配置和预览。`/api` 由 Vite 代理到 Server。原前端技术验证页位于 `/verify`。

### 前端验证夹具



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

## 产品约束（必须遵守）

Studio（尤其数据中心、画布、配置交互、预览、运行中心、发布）必须以业务人员可视化主路径为先：

- 拖拽节点、选择数据源/数据集、点选字段，用表单配置 Filter / Join / Aggregate / Allocation 等，预览结果，保存 / 运行 / 发布。
- 默认工作流不得要求用户手写 SQL、JSON、YAML 或代码。
- 配置项使用中文标签和示例；错误用中文说明（缺字段、连线非法、精度问题等），不要把开发者堆栈当作唯一提示。
- 受控 SQL / JSON / 表达式编辑器可以保留给技术人员，但必须是可折叠的高级入口，不能挡在新建连接、创建数据集、拖拽加工的主路径前面。
- 表达式尽量提供字段选择和常用函数点选，而不是空白代码框。

默认数据源应覆盖 MySQL、MongoDB、飞书多维表格、飞书电子表格、CSV、Excel、Parquet、JSON。引擎尚未对某源提供集成验证时，Studio 不得把界面预览或运行按钮伪装成已经跑通。

引擎节点目录、JSON Schema 与 UI hints 是表单的契约来源。不得为了演示伪造未实现的引擎能力。
