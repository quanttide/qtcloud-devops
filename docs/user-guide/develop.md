# 开发阶段教程（develop）

在 develop（编码）阶段，用 provider 的 revision 登记回答「这一版做到哪、关联了哪些 scope 的版本对位」。

> 当前 provider 已实现 revision 的上报（`PUT`）、读取（`GET`）与删除（`DELETE`）；下文用 `curl` 直接调用 provider HTTP API。
> 本地示例为 `http://localhost:8080`；线上网关为 `https://api.quanttide.com/qtcloud-devops`（不带 `/api` 前缀）。
> revision 与 Git / GitHub 解绑：不登记 commit / branch / ref，只记录上报方提供的登记内容。

## 前置：版本已在 registry 登记

revision 不创建版本：先登记 repo / scope / version（流程见 [版本规划教程](plan.md) 的「前置」一节），未登记返回 404。

```bash
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions \
  -H 'Content-Type: application/json' \
  -d '{"version":"v0.15.0"}'
```

## 上报 / 更新版本修订

```bash
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.15.0/revision \
  -H 'Content-Type: application/json' \
  -d '{
    "notes": "新增 Revision API 与 scope 对位登记",
    "scopes": [
      {"scope": "provider", "version": "v0.1.0"}
    ],
    "reported_by": "ci"
  }'
```

- `PUT` 是幂等 upsert：不存在创建（201），存在整份替换（200）。
- 请求体即整份登记 `{notes?, scopes?, reported_by?}`；未提供的可选字段按清空处理（不做字段级合并）。
- `id`、`created_at` 保留；每次 `PUT` 由服务端刷新 `reported_at` 与 `updated_at`（UTC）。
- 一个版本只保留一个当前 Revision（不保留历史）。

字段说明：

| 字段 | 说明 |
|------|------|
| `notes` | 可选；本次修订说明（做什么、做到哪） |
| `scopes` | 可选；相关 scope 的版本对位，如 `[{"scope":"provider","version":"v0.1.0"}]`；响应恒为数组（无条目时 `[]`） |
| `reported_by` | 可选；上报来源（如 `cli` / `ci` / `agent`，不做枚举限制） |
| `reported_at` | 只读；最后一次上报时间，由服务端生成 UTC |
| `prerelease` | 只读；由版本号后缀推导 |

`scopes[].scope` 为 registry 的 scope 名（trim 后非空且符合命名规范，同一 Revision 内唯一）；`scopes[].version` 可选，提供时须符合 registry 版本号规范（不带 scope 前缀）。

预留占位登记（后续补齐字段）也合法：

```bash
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.15.0-rc.1/revision \
  -H 'Content-Type: application/json' -d '{}'
```

## 查看修订登记

```bash
# 单个版本 Revision；未登记返回 404
curl localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.15.0/revision

# scope 下所有版本的 Revision（按 version 升序）
curl localhost:8080/repos/qtcloud-devops/scopes/cli/revisions
```

响应示例：

```json
{
  "id": "c1d2e3f4-0000-4000-8000-000000000001",
  "repo": "qtcloud-devops",
  "scope": "cli",
  "version": "v0.15.0",
  "prerelease": false,
  "notes": "新增 Revision API 与 scope 对位登记",
  "scopes": [{"scope": "provider", "version": "v0.1.0"}],
  "reported_by": "ci",
  "reported_at": "2026-12-25T10:05:00Z",
  "created_at": "2026-12-25T10:00:00Z",
  "updated_at": "2026-12-25T10:05:00Z"
}
```

## 删除修订登记

```bash
# 204 无响应体；不存在返回 404
curl -X DELETE localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.15.0/revision
```

## 与规划的关系

Plan 是意图（要交付什么），Revision 是编码阶段登记（做到哪），两者相互独立、不驱动对方状态：可以先建 [plan](plan.md) 再上报 revision，也可以单独上报。预发布版本（如 `v0.15.0-rc.1`）走同一套接口，`prerelease` 只读返回 `true`。

## 常见错误

错误体统一为 `{"error":{"code":"...","message":"..."}}`。

| HTTP | code | 场景 |
|------|------|------|
| 400 | `invalid_request` | 请求体不是合法 JSON / 含未知字段（含 `commit` / `branch` / `ref` 等版本控制字段）；`scopes[].scope` 为空或非法；`scopes[].version` 非法；`scopes` 条目重复 |
| 404 | `not_found` | 仓库 / scope / 版本不存在；Revision 不存在 |
| 500 | `internal_error` | 存储读写失败等 |

- 请求体只接受 `notes` / `scopes` / `reported_by`（以及 `scopes` 条目的 `scope` / `version`）；`id`、`repo`、`scope`、`version`、`prerelease`、`reported_at`、`created_at`、`updated_at` 均为服务端字段。
- 完整模型与校验口径见 [代码修订 API 参考](../api-references/provider/revision.md)。
