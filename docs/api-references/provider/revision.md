# 代码修订（revision）API 设计

> 版本在 develop（编码）阶段的修订登记，以版本为锚点，由 CLI / CI / agent 上报。
> provider 自己读写（`quanttide-core` storage），**不调用 CLI**；**与 Git / GitHub 解绑**：不登记 commit，不记录 branch / ref 等版本控制概念。
> 路由直挂，**不带 `/api` 前缀**。
> 术语统一使用 **scope**，不使用 component（仓库存量命名逐步移除）。

## 1. 建模

- **Revision = 一个版本在 develop 阶段的修订登记**，与 Plan / Release 同为版本锚定记录：
  唯一键 `(repo, scope, version)`，一个版本至多一个当前 Revision；版本来自 registry（`repo → scope → version`），
  Revision 不创建版本：先登记版本，再上报 Revision。
- **平台无关**：不登记 commit，不存 branch / ref / head / commit 时间等版本控制字段，也不依赖 Git / GitHub 的任何 API；
  代码事实由上报方提供什么就记什么，provider 只持有登记内容。
- **与 Commit 无关**：`id` 由服务端分配；Revision 描述“这一版在编码阶段做到哪、关联了哪些 scope 的版本”，
  而不是某一次提交。
- `develop` 只作为阶段名与语义，**实体名用可数名词 Revision**，不设 `Develop` 实体。
- 与 Plan / Release 独立：Plan 是意图（要交付什么），Revision 是编码阶段登记（做到哪），
  Release 是发布事件（发没发、退没退）；三者不互相驱动状态。
- 数据来源：CLI / CI / agent 上报（`PUT` 整份登记）；`reported_by` 记录来源。

## 2. 数据结构

### 2.1 Revision

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string (UUID) | 标准字段；由 `repo.Collection.Create` 分配 |
| `repo` | string | 仓库名（registry `repo.name`） |
| `scope` | string | scope 名（registry `scope.name`） |
| `version` | string | registry 版本号，不带 scope 前缀：`vX.Y.Z` 或 `vX.Y.Z-<prerelease>` |
| `prerelease` | bool | 只读；由 `version` 推导，口径同 `registry.IsPrerelease` |
| `notes` | string | 可选；本次修订说明（做什么、做到哪） |
| `scopes` | RevisionScopeRef[] | 可选；响应恒为数组（无条目时 `[]`）；相关 scope 的版本对位 |
| `reported_by` | string | 可选；上报来源（如 `cli` / `ci` / `agent`，不做枚举限制） |
| `reported_at` | time | 只读；最后一次上报时间（`PUT` 时由服务端写 UTC 时间） |
| `created_at` | time | 标准字段；首次创建时间，不可变 |
| `updated_at` | time | 标准字段；任何 `PUT` 都会刷新 |

### 2.2 RevisionScopeRef（内嵌条目）

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `scope` | string | 是（提供条目时） | scope 名；trim 后非空且符合 `registry.ValidName`；同一 Revision 内唯一 |
| `version` | string | 否 | 该 scope 的 registry 版本号（不带 scope 前缀）；提供时按 `registry.ValidateVersion` 校验 |

### 2.3 响应示例

```json
{
  "id": "c1d2e3f4-0000-4000-8000-000000000001",
  "repo": "qtcloud-devops",
  "scope": "cli",
  "version": "v0.15.0",
  "prerelease": false,
  "notes": "新增 Revision API 与 scope 对位登记",
  "scopes": [
    {
      "scope": "provider",
      "version": "v0.1.0"
    }
  ],
  "reported_by": "ci",
  "reported_at": "2026-12-25T10:05:00Z",
  "created_at": "2026-12-25T10:00:00Z",
  "updated_at": "2026-12-25T10:05:00Z"
}
```

## 3. HTTP 接口

路径参数（均取自 registry）：

- `{repo}`：仓库名
- `{scope}`：scope 名
- `{version}`：registry 版本号，不带 scope 前缀（如 `v0.15.0`、`v0.15.0-rc.1`）

| 方法 | 路径 | 成功 | 说明 |
|------|------|------|------|
| `GET` | `/repos/{repo}/scopes/{scope}/revisions` | 200 | 列出该 scope 下所有版本的 Revision（完整对象数组，按 `version` 升序） |
| `GET` | `/repos/{repo}/scopes/{scope}/versions/{version}/revision` | 200 | 读取版本 Revision；未登记 404 |
| `PUT` | `/repos/{repo}/scopes/{scope}/versions/{version}/revision` | 200/201 | 上报 / 覆盖登记：不存在创建（201），存在整份替换（200） |
| `DELETE` | `/repos/{repo}/scopes/{scope}/versions/{version}/revision` | 204 | 删除版本 Revision（不存在 404） |

语义约定：

- **版本必须先存在**：路由按 `repo → scope → version` 解析 registry，任一不存在返回 404；Revision 接口不隐式创建版本。
- **PUT 是幂等 upsert**：请求体即整份登记（`notes` / `scopes` / `reported_by`）；
  未提供的可选字段按清空处理（整份替换，不做字段级合并）。`id`、`created_at` 保留；
  每次 `PUT` 都会由服务端刷新 `reported_at` 与 `updated_at`（UTC 当前时间）。
- **一个版本只保留一个当前 Revision**：`(repo, scope, version)` 唯一；历史不保留，后续若需历史另开集合 / 接口。
- **删除**：204 无响应体；不存在 404。
- **条目去重**：`scopes` 内 `scope` 重复一律 400 `invalid_request`，不隐式去重。
- **关联独立**：Revision 不驱动 Plan / Release 状态，反向亦然；当前不存 plan 条目关联。
- **空 Revision 允许**：`PUT` 请求体 `{}` 合法（占位登记），响应中 `scopes` 为 `[]`；后续上报再补齐字段。
- **不接受版本控制字段**：`commits` / `sha` / `branch` / `ref` / `base` / `head` / `url` / `author` 等一律按未知字段 400 拒绝。

错误体统一为嵌套形状（`httpx.Nested`）：

```json
{"error":{"code":"invalid_request","message":"..."}}
```

错误码：

| HTTP | code | 场景 |
|------|------|------|
| 400 | `invalid_request` | 请求体不是合法 JSON / 含未知字段（含 commit 等版本控制字段）；`scopes[].scope` 为空或非法；`scopes[].version` 非法；`scopes` 条目重复 |
| 404 | `not_found` | 仓库 / scope / 版本不存在；Revision 不存在 |
| 500 | `internal_error` | 存储读写失败等 |

## 4. 校验与约定

- JSON 请求体上限 1 MiB，`DisallowUnknownFields`（未知字段 400）。
- 请求体只接受 `notes` / `scopes` / `reported_by`，以及 `scopes` 条目的 `scope` / `version`；
  `id`、`repo`、`scope`、`version`、`prerelease`、`reported_at`、`created_at`、`updated_at` 均为服务端字段，出现在请求中按未知字段拒绝。
- `version` 校验复用 registry 口径（`registry.ValidateVersion`，不带 scope 前缀），`prerelease` 复用 `registry.IsPrerelease`；
  路径中的 `version` 已由 registry 前置保证存在。
- 字段 trim：`notes` / `reported_by` / `scopes[].scope` / `scopes[].version`；空字符串视为未提供。
- `scopes[].scope` trim 后非空且 `registry.ValidName`；`scopes[].version` 提供时须 `registry.ValidateVersion`。
- `reported_by` 不做枚举限制；`reported_at` 由服务端生成 UTC。
- 服务端不拉取 git、不调 CLI、不存源码与 diff、不做扫描；不感知任何代码托管平台。

## 5. 持久化与装配

- 走 `quanttide-core` 的 `storage`，集合名 `revisions`，键为 `revisions/<id>.json`；默认沿用
  `QDEV_OPS_STORAGE_DRIVER` / `QDEV_OPS_STORAGE_PATH`，不新增配置项。
- 泛型仓储用 `repo.Collection[Revision]`：`List / Get / Create / Update / Delete`；`scopes` 内嵌于 Revision 一起持久化。
- 每个 `(repo, scope, version)` 唯一：创建前扫描 `revisions` 集合判重（与 plan / release / registry 的判重方式一致）。
- 对外路由装配走 `server.App.Mount`（`Register(*http.ServeMux)`），在 `handler.NewApp` 中挂载。
- 术语：统一使用 scope，不使用 component；仓库存量 `ComponentStatus` / “组件”等命名在 `code` → `develop` 改名时逐步移除。

## 6. 示例

```bash
# 前置：registry 已登记 repo/scope/version（v0.15.0）

# 上报 / 覆盖版本登记（不存在创建 201，存在替换 200）
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.15.0/revision \
  -H 'Content-Type: application/json' \
  -d '{
    "notes": "新增 Revision API 与 scope 对位登记",
    "scopes": [
      {"scope": "provider", "version": "v0.1.0"}
    ],
    "reported_by": "ci"
  }'

# 读取版本 Revision
curl localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.15.0/revision

# 查看 scope 下所有版本的 Revision
curl localhost:8080/repos/qtcloud-devops/scopes/cli/revisions

# 占位登记（允许空体，后续上报补齐）
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.15.0-rc.1/revision \
  -H 'Content-Type: application/json' -d '{}'

# 删除版本 Revision
curl -X DELETE localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.15.0/revision
```
