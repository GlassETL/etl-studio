# Studio M15 验收报告：企业协作

- 阶段：M15 企业协作
- 时间：2026-12-03 19:11（Asia/Shanghai）
- 仓库：https://github.com/GlassETL/etl-studio
- 前置：M14 `9a34e5f`

## 验收条件与结果

| 条件 | 结果 | 证据 |
| --- | --- | --- |
| 两用户并发修改冲突 | 通过 | `TestCollabConflictCrossProjectMaskingAndAudit`：alice 以 revision N 保存后，bob 仍用 N 保存返回 `409 REVISION_CONFLICT`（「草稿已被他人更新」），草稿内容仍为 alice 的版本。编辑器收到该错误码时提示先重新加载再保存 |
| 跨项目访问拒绝 | 通过 | 同一测试中 carol 访问 alice 项目的数据集列表返回 403 |
| 细粒度权限 | 通过 | 角色 owner/admin/editor/viewer。viewer 不能保存草稿、添加成员或执行清理（403）。管理员/所有者管理成员；不能更改或移除所有者。清理接口改为 admin 权限 |
| 敏感数据脱敏 | 通过 | 创建含密码的 MySQL 连接后，接口响应与项目审计 JSON 都不包含密码原文，仅 `has_secret`。用户哈希字段为 `json:"-"` |
| 关键操作审计 | 通过 | `GET /projects/{id}/audit` 可查 `project.create`、`member.add`、`workflow.create`、`workflow.draft.save`、`connection.create` 等，无凭证。成员与审计页用中文展示动作 |

测试（2026-12-03 19:10–19:11 Asia/Shanghai）：

```
go test ./... -count=1            # ok，18.778s，含冲突、跨项目 403、只读权限、连接密码脱敏、审计与版本回滚到草稿
pnpm typecheck
pnpm test:unit                    # 22 passed
pnpm build
CI=1 playwright test              # 12 passed，含 collab.spec.ts
```

## 实现摘要

- 成员 API：列出 / 按已注册用户名添加 / 改角色 / 移除。页面：`/members`。
- 历史版本可通过 `POST /workflows/{id}/versions/{versionId}/restore` 写入新的草稿修订，已发布版本和历史运行不被改写。
- 乐观锁沿用草稿 `revision`（M7 已有），本阶段补齐冲突验收、提示与审计。

## 已知问题

- 无。MongoDB / 飞书集成仍未验证，本阶段未伪造成功。
