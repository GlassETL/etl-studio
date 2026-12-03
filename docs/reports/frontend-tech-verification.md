# ETL Studio 前端小型技术验证报告

- 当前阶段：M7 之前的前端技术验证（不是 M7，也不是完整 Studio）
- 规格：ETL Studio 任务书 v0.1，第 13 节第 2 条
- 报告时间：2026-12-03 17:03（Asia/Shanghai）
- 项目路径：`/workspace/etl-studio`（前端在 `web/`，夹具在 `fixtures/`）
- 结论：**Vue 3 + TypeScript + Vite + Element Plus Splitter + Vue Flow、动态 JSON Schema 表单、SSE 断线重连均已在本机真实构建并测试通过。** 本阶段到此停止，不开始 M7 Server，也不推进引擎 M1–M6。

## 1. 验证范围与边界

本次只做小型可运行验证应用，用于锁定前端技术栈与关键交互，而不是铺设 M8–M17 页面空壳。

已明确标记、不得误解为已实现的能力：

| 项目 | 说明 |
| --- | --- |
| 引擎协议 / Registry / CLI / API | 引擎仓库仅完成 M0。画布节点、示例 schema、SSE 事件均是演示或夹具。 |
| 预览、执行、恢复、指标 | 页面文案已声明未对接真实引擎；SSE 面板展示的是夹具事件，不是运行中心。 |
| 正式 Server API | `fixtures/sse-server.mjs` 是本地验证夹具，路径与载荷不代表 M7 契约已经定稿。 |
| 数据库 / 对象存储 | 前端不直连 MySQL、ClickHouse 或 RustFS。 |

## 2. 锁定的主要依赖

包管理器：pnpm 10.34.6（锁文件：`web/pnpm-lock.yaml`）。运行时：Node v20.19.2。

| 包 | 锁定版本 | 说明 |
| --- | --- | --- |
| vue | 3.5.47 | 任务书指定的前端框架 |
| typescript | 5.9.3 | 未使用最新 TypeScript 7.0.2：`typescript-eslint@8.74.0` 要求 `typescript < 6.1.0` |
| vite | 8.4.1 | 支持 Node `^20.19.0` |
| @vitejs/plugin-vue | 6.1.1 | 与 Vite 8 配套 |
| element-plus | 2.14.9 | 表单、表格、告警、标签、Splitter；未引入第二套通用 UI 库 |
| @vue-flow/core | 1.48.2 | 仅负责图编辑。坐标转换 API 为 `screenToFlowCoordinate` / `project`，不是部分文档中的 `screenToFlowPosition` |
| pinia | 4.1.0 | 已接入应用，本验证页状态仍以组件内状态为主 |
| vue-tsc | 3.3.14 | 类型检查 |
| vitest | 4.1.12 | **未使用 Vitest 5.1.2**：该主版本要求 Node `^22.12.0 \|\| ^24.0.0`，与当前 Node 20.19.2 不兼容 |
| @vue/test-utils | 2.6.0 | 已安装，本阶段单测以纯逻辑为主 |
| happy-dom | 20.0.11 | Vitest DOM 环境 |
| eslint | 10.16.0 | 支持 Node 20.19 |
| typescript-eslint | 8.74.0 | 支持 ESLint 10 |
| eslint-plugin-vue | 10.13.0 | 与 `vue-eslint-parser@10.5.1` 配对 |
| prettier | 3.10.2 | 格式化 |
| @playwright/test | 1.65.2 | e2e；使用系统 Google Chrome（`channel: "chrome"`） |
| globals | 17.15.0 | ESLint 浏览器 / Node 全局类型 |

未纳入本阶段（按任务书为按需能力，不属于这次验证的必选项）：ELK.js、Monaco Editor、Vue Router、额外表格库。

## 3. 验证了哪些行为

### 3.1 多面板布局

- 使用 Element Plus `el-splitter` / `el-splitter-panel` 实现左侧节点库 + 中间画布 + 底部可拖动面板，未引入第二套布局库。
- 左侧为演示节点库（输入 / 转换 / 输出分类与搜索）。条目明确标注**不是引擎 Registry**。
- 中间 Vue Flow 画布支持把演示节点拖入或点击“添加到画布”，并支持连线；“左右合并”演示节点带 `left` / `right` 入端口和 `out` 出端口。
- 禁止自连接和重复边。本验证不做完整撤销重做或自动布局。

### 3.2 动态 JSON Schema 表单

实现了受控子集渲染器，演示 schema 采用 filter / aggregate 风格，并在界面和代码中声明：**这不是已存在的引擎节点 schema**。

支持：

- 字符串、数字、整数、布尔、枚举、对象、数组
- `required`、`dependentRequired`
- 有限的 `if/then/else`（仅 `if.properties.<field>.const` + `then/else.required`）
- `allOf` 仅用于合并上述简单条件或属性
- `additionalProperties: boolean`、常见长度 / 数值约束、`format: "decimal"`（十进制字符串，避免金额走 JS Number）

不支持的特性会拒绝渲染并明确报错，例如 `$ref`、`oneOf`、`anyOf`、`not`、type 联合、未知关键字、对象形式的 `additionalProperties`、tuple `items`。

### 3.3 SSE 断线重连

实现基于 `fetch` + `ReadableStream` 的客户端（按任务书优先同源 fetch 流，便于后续携带受控请求头，而不是把长期 token 放进 URL）。

状态机能力：

- 连接状态：`idle` / `connecting` / `open` / `reconnecting` / `closed` / `failed`
- 使用 `Last-Event-ID`（即已确认 `sequence`）重连
- 按 `sequence` 去重
- 发现缺口时请求快照补拉，再合并，最终状态一致
- 指数退避

本地夹具 `fixtures/sse-server.mjs` 的 `disconnect_gap` 场景会：

1. 先推送序号 1–4 后断开
2. 重连后发送 5，故意跳过 6，再发送 7–8
3. 客户端检测到缺口后拉取 `/snapshot?after=`
4. 最终事件 1–8 齐全，运行状态为 `succeeded`

夹具响应带 `official_api: false` / `fixture: true`。它不是 ETL Engine，也不是未来的 Studio Server。

## 4. 构建与测试的真实命令和结果

工作目录均为 `/workspace/etl-studio/web`。环境：Debian 13，Node v20.19.2，pnpm 10.34.6，系统已安装 Google Chrome，`DISPLAY=:21`。所有命令退出码均为 0。

```text
$ pnpm lint
# eslint .
# 退出码 0，无输出

$ pnpm typecheck
# vue-tsc -p tsconfig.app.json --noEmit
# vue-tsc -p tsconfig.vitest.json --noEmit
# vue-tsc -p tsconfig.node.json --noEmit
# 退出码 0，无输出

$ pnpm test:unit
# vitest run
# Test Files  2 passed (2)
# Tests  14 passed (14)
# 退出码 0

$ pnpm build
# vue-tsc -p tsconfig.app.json --noEmit && vite build
# vite v8.4.1 building client environment for production...
# ✓ 1617 modules transformed.
# dist/index.html                   0.41 kB │ gzip:   0.30 kB
# dist/assets/index-CjGG3BSr.css  370.56 kB │ gzip:  49.96 kB
# dist/assets/index-CJi16h3e.js 1,183.52 kB │ gzip: 381.96 kB
# 退出码 0
# 另有 chunk 超过 500 kB 的警告，见第 6 节。该警告不视为构建失败。

$ pnpm exec playwright test
# 使用已构建的 dist + vite preview（4173）和夹具（8787）
# 浏览器：系统 Google Chrome，headless
# Running 3 tests using 1 worker
# ✓ 多面板布局、拖入节点、多端口示例和连线区域可见
# ✓ 动态表单支持条件必填，并对不支持的 schema 报错
# ✓ SSE 夹具断线后能重连并达到一致状态
# 3 passed (5.7s)
# 退出码 0
```

单测覆盖：schema 分析与校验（含条件必填和不支持特性）、SSE 解析、退避、事件去重 / 缺口 / 快照合并，以及夹具进程上的真实断线重连集成。

e2e 覆盖：Splitter 多面板、节点添加到画布、多端口标签、条件必填与不支持 schema 报错、SSE 最终状态一致。

## 5. 失败与修复

验证过程中出现过真实失败，均已修复，没有更换框架。

1. **Vitest 5 不兼容 Node 20。** 最新 `vitest@5.1.2` 的 engines 为 `^22.12.0 \|\| ^24.0.0`。按“不擅自更换框架、记录原因并锁定可用版本”的要求，改用 `vitest@4.1.12`。
2. **TypeScript 7 与 typescript-eslint 8 不兼容。** 锁定 TypeScript 5.9.3。
3. **`vue-eslint-parser@10.2.0` 不声明支持 ESLint 10，且不满足 eslint-plugin-vue 对 `^10.4.2` 的 peer。** 升级到 `10.5.1`。
4. **Vue Flow 1.48.2 没有 `screenToFlowPosition`。** 类型检查失败后改为官方类型中的 `screenToFlowCoordinate`。
5. **模板里的 `as number | undefined` 被 Vue 编译器当成过滤器。** 抽出 `asNumber` / `asString` / `asArray` 辅助函数。
6. **ESLint `no-undef` 对 `DragEvent` / `fetch` 报错。** 增加 `globals` 浏览器与 Node 全局定义。
7. **空对象默认值让必填对象不会走“缺失”分支。** `emptyValueFor` 对没有默认字段的对象改为 `undefined`。
8. **首次 e2e：** `getByText('引擎目前只完成 M0')` 命中多处文案；`el-input` 的 `data-testid` 落在原生 `input` 上导致嵌套 `locator('input')` 超时。已改为 `data-testid="m0-notice"` 和兼容定位。修复后 3 个 e2e 全部通过。

## 6. 已知问题与未验证事项

详见 `docs/known-issues.md`。摘要如下：

| 事项 | 原因 | 影响 |
| --- | --- | --- |
| 未对接真实引擎 / M7 API | 引擎只完成 M0，本次明确不开始 M7 | 不能声称工作流导入、预览、恢复或正式事件流已通过 |
| 与未来接口的兼容性只能做到设计对齐 | 尚无真实 OpenAPI / 节点 schema / SSE 契约实现 | 已按任务书采用 REST 查询 + fetch SSE + `Last-Event-ID` + sequence 去重 + 快照补拉；M7/M12 必须用真实接口回归 |
| HTML5 拖放在 Playwright 中可能未单独成立 | Playwright 对 `dataTransfer` 支持不可靠；e2e 在拖放无节点时回退到“添加到画布” | 点击添加与多端口渲染已验证；真实拖放建议在浏览器中再看一眼 |
| 生产包体积较大 | 全量引入 Element Plus + Vue Flow，未做按需导入和路由拆分 | 构建成功但有 500 kB 警告。M8 骨架阶段应改为按需引入 |
| 未跑 Firefox / WebKit | 任务书要求至少覆盖 Chromium；本机用系统 Chrome 已通过 | 其他浏览器需在部署需要时再验证 |
| 未验证鉴权 Cookie / 断线后的正式补拉协议细节 | 夹具无认证，也没有正式事件存储 | M12 需按真实 Server 再测 |

## 7. 对后续 M7 / M8 的影响

- **可以复用：** `web/` 工程、锁文件、ESLint / TypeScript / Vitest / Playwright 配置、Splitter 布局经验、Schema 渲染器子集、SSE 状态机。
- **不能自动进入 M7。** M7 验收要求导入真实引擎工作流并执行，依赖引擎 M1 起的工作流协议、Registry 与执行器。这些尚未存在。
- **M8 可以此为骨架继续，但不要把演示节点目录当成 Registry，也不要开始做完整页面空壳冒充已完成。**
- **M10** 必须换成真实引擎 schema；当前演示 schema 只用于渲染器验证。
- **M12** 必须把夹具替换为正式 `/runs/{id}/events` 与快照/补拉接口，并补上认证、心跳超时和退出关闭。
- 金额与大整数继续坚持十进制字符串协议，不能在 JS 中隐式转为 `Number`。

## 8. 仓库与提交

- 仅初始化本地 Git，按授权提交本地 commit，**不推送、不创建 GitHub 远程仓库**。
- 不修改 `/workspace/etl-engine`。
