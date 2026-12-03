# Studio M8 验收报告：数据中心

- 阶段：M8 数据中心
- 时间：2026-12-03 18:12（Asia/Shanghai）
- 仓库：https://github.com/GlassETL/etl-studio
- 前置：M7 `986165e`；引擎预览单节点修复见 etl-engine（`internal/preview` 空 `edges` 不得序列化为 null）

## 验收条件与结果

| 条件 | 结果 | 证据 |
| --- | --- | --- |
| CSV / Parquet 真实创建、Schema、预览 | 通过 | `TestFileCSVAndParquetSchemaPreview`：上传 `orders.csv`，经引擎 `etl preview` 得到字段与行；用引擎真实写出 Parquet 后再预览。`unit_price` 以小数字符串返回，不是 float，也不是 `{Width,Scale,Value}` |
| 已实现连接器真实创建、Schema、预览 | 通过（MySQL 已验证；其余见未验证项） | `TestConnectionSecretsNotReturnedAndMySQLPreview`：对本机 MySQL 8.0.46（127.0.0.1:13306）创建连接、`etl connections test` 成功、列出 `m8_orders` 并预览 2 行 |
| 凭证不回传 | 通过 | 创建/查询连接的 JSON 均不含 `studio-dev-only` 或 `app_secret`；仅返回 `has_secret`。密钥保存在服务端 `DataDir/secrets`（0600） |
| 可视化主路径 | 通过 | 登录、创建项目、上传文件、表单选择文件/连接类型（中文标签），创建数据集并在表格中预览。默认不要求手写 SQL/JSON |
| 前端不直连数据库 | 通过 | 浏览器只请求 `/api/v1`；Vite 把 `/api` 代理到 Studio 服务 |

服务端测试（2026-12-03 18:10 Asia/Shanghai）：

```
go test ./server/internal/api/ -count=1
ok  	github.com/GlassETL/etl-studio/server/internal/api	12.090s
```

前端（同日 18:12 Asia/Shanghai）：

```
pnpm lint
pnpm typecheck
pnpm test:unit     # 14 passed
pnpm test:e2e      # 5 passed（含 /verify 技术验证 + 数据中心真实 API 两条）
```

数据中心浏览器用例：登录后上传 CSV、创建「订单 CSV」数据集，Schema 含 `sku`，预览含 `000123`；新建 MySQL 连接后表格显示「已隐藏」，页面不含明文密码。

## 默认数据源落地情况

| 类型 | Studio 能力 | 集成验证 |
| --- | --- | --- |
| CSV | 上传、数据集、引擎预览 | 已验证（本阶段测试） |
| Parquet | 上传、数据集、引擎预览 | 已验证（本阶段测试） |
| Excel | 连接器与数据集类型已落地，走 `source.excel` 预览 | 未在本阶段单独跑浏览器用例；引擎节点已存在 |
| JSON | 同上，走 `source.json` | 同上 |
| MySQL | 创建/测试/列出表/预览 | 已用本机 Studio MySQL 验证 |
| MongoDB | 可创建连接，测试走引擎 `connections test` | **未验证**：无可用 Mongo 服务/凭据。测试断言失败不得返回 `ok: true`，预览返回 502 中文说明，禁止伪装成功 |
| 飞书多维表格 / 电子表格 | 可创建飞书连接（App ID / 密钥），数据集类型已列出 | **未验证**：使用假密钥时测试不得成功，密钥不回传 |
| ClickHouse | 可作为连接类型创建并测试 | 本阶段未做写入/预览验收（输出目标以引擎 M4 为准） |

## 实现摘要

- 契约增量见 `openapi/openapi.yaml`（connection-types、connections、datasets、schema、preview）。
- 前端：`web/` 增加 Vue Router 与数据中心页面；原技术验证页移至 `/verify`，避免挡住业务主路径。
- 文件预览通过引擎 `etl preview`；MySQL 预览由服务端使用官方驱动查询（引擎 preview CLI 尚无 `--connections`，未伪造引擎能力）。

## 风险与后续

- MongoDB / 飞书在拿到真实凭据前保持「未验证」，UI 不得显示绿色成功预览。
- 引擎 `preview` 仍无 `--connections`，工作流编辑预览中的 MySQL 源将在 M11 继续处理。
- 单节点预览依赖引擎空边修复；部署 Studio 时需使用包含该修复的引擎二进制。
