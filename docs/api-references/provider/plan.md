# 版本规划（plan）API 设计

> 本地 ROADMAP / TODO 方案废弃，规划迁到云端由 provider 统一持有。
> plan 以版本为锚点，正式版本与预发布版本使用同一模型，不设 kind 等类型字段。
> provider 自己读写（`quanttide-core` storage），**不调用 CLI**；路由直挂，**不带 `/api` 前缀**。

## 1. 建模

- **Plan = 一个版本的规划**：该版本要交付哪些条目、每条是否完成。
- 唯一键：`(repo, scope, version)`，一个版本至多一个 plan。
- 版本来自 registry（`repo → scope → version`），plan 不创建版本：先登记版本，再为其创建 plan。
- 预发布不是 plan 的类型：`v0.14.0` 与 `v0.14.0-rc.1` 都是版本，各自拥有 plan；
  `prerelease` 只作为版本属性在响应中只读返回。
- 与 Release 独立：Plan 描述"做什么、做完没"，Release 记录"发没发、退没退"，两者不互相驱动状态。
- 迁移语义：旧本地文件中的内容按所属版本一次性导入为对应版本的 plan（保留完成状态）；
  模型不记录来源、不区分正式/预发布规划类型。

## 2. 数据结构

### 2.1 Plan

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string (UUID) | 标准字段；由 `repo.Collection.Create` 分配 |
| `repo` | string | 仓库名（registry `repo.name`） |
| `scope` | string | scope 名（registry `scope.name`） |
| `version` | string | registry 版本号，不带 scope 前缀：`vX.Y.Z` 或 `vX.Y.Z-<prerelease>` |
| `prerelease` | bool | 只读；由 `version` 推导，口径同 `registry.IsPrerelease` |
| `items` | PlanItem[] | 规划条目；可为空数组 |
| `progress` | object | 只读计算，见 2.3；仅响应返回，不持久化 |
| `created_at` | time | 标准字段；创建时间，不可变 |
| `updated_at` | time | 标准字段；任何条目变更都会刷新 |

### 2.2 PlanItem

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `id` | string (UUID) | 否（服务端生成） | 条目 ID；在同一 plan 内唯一 |
| `title` | string | 是 | 条目描述；trim 后非空 |
| `category` | string | 否 | CHANGELOG 分类：`added` / `changed` / `fixed` / `removed` / `deprecated` / `security`；可省略 |
| `done` | bool | 否 | 是否完成；默认 `false` |
| `created_at` | time | 否（服务端生成） | 标准字段；创建时间，不可变 |
| `updated_at` | time | 否（服务端生成） | 标准字段；最后修改时间 |

### 2.3 Progress（只读计算）

```json
{"done": 1, "total": 2}
```

- `total` = `len(items)`；`done` = `items` 中 `done=true` 的数量；空 plan 为 `{done: 0, total: 0}`。
- 仅出现在响应中；请求体带 `progress` 会被拒绝（未知字段）。

### 2.4 响应示例

```json
{
  "id": "6f1c0c7a-2a0e-4f0a-9a6b-8e2d3b1c9a11",
  "repo": "qtcloud-devops",
  "scope": "cli",
  "version": "v0.14.0",
  "prerelease": false,
  "items": [
    {
      "id": "a1b2c3d4-0000-4000-8000-000000000001",
      "title": "contract 消费对齐云端",
      "category": "changed",
      "done": false,
      "created_at": "2026-12-25T10:00:00Z",
      "updated_at": "2026-12-25T10:00:00Z"
    },
    {
      "id": "a1b2c3d4-0000-4000-8000-000000000002",
      "title": "code status --json",
      "category": "added",
      "done": true,
      "created_at": "2026-12-25T10:00:00Z",
      "updated_at": "2026-12-25T10:05:00Z"
    }
  ],
  "progress": {"done": 1, "total": 2},
  "created_at": "2026-12-25T10:00:00Z",
  "updated_at": "2026-12-25T10:05:00Z"
}
```

## 3. HTTP 接口

路径参数（均取自 registry）：

- `{repo}`：仓库名
- `{scope}`：scope 名
- `{version}`：registry 版本号，不带 scope 前缀（如 `v0.14.0`、`v0.14.0-rc.1`）

| 方法 | 路径 | 成功 | 说明 |
|------|------|------|------|
| `GET` | `/repos/{repo}/scopes/{scope}/plans` | 200 | 列出该 scope 下所有版本的 plan（完整 Plan 数组，按 `version` 升序） |
| `GET` | `/repos/{repo}/scopes/{scope}/versions/{version}/plan` | 200 | 读取版本 plan（含 `items`、`progress`）；未创建 404 |
| `POST` | `/repos/{repo}/scopes/{scope}/versions/{version}/plan` | 201 | 创建版本 plan：`{items?: ItemInput[]}`；已存在 409 |
| `DELETE` | `/repos/{repo}/scopes/{scope}/versions/{version}/plan` | 204 | 删除版本 plan（含条目） |
| `POST` | `/repos/{repo}/scopes/{scope}/versions/{version}/plan/items` | 201 | 新增条目：`{title, category?, done?}` |
| `PATCH` | `/repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}` | 200 | 修改条目：`{title?, category?, done?}` |
| `DELETE` | `/repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}` | 200 | 删除条目 |
| `POST` | `/repos/{repo}/scopes/{scope}/versions/{version}/plan/clean` | 200 | 删除所有 `done=true` 的条目 |

语义约定：

- **版本必须先存在**：路由按 `repo → scope → version` 解析 registry，任一不存在返回 404；plan 接口不隐式创建版本。
- **创建 plan**：`items` 可省略（默认 `[]`）；每个条目为 `{title, category?, done?}`，`id` 与时间由服务端生成；
  同一 `(repo, scope, version)` 只允许一个 plan，重复创建返回 409。
- **条目写操作返回更新后的完整 Plan**（含重算的 `progress`），客户端无需二次查询。
  - `POST items`：`done` 省略时为 `false`。
  - `PATCH item`：字段按需提供；`title` 提供时 trim 后必须非空；`category` 传空字符串表示清除分类；
    `done` 提供时覆盖原值。`item_id` 不存在返回 404。
  - `DELETE item`：`item_id` 不存在返回 404。
- **clean**：一次性删除所有 `done=true` 的条目，返回更新后的 Plan；没有已完成条目时原样返回；plan 本身保留。
- **删除 plan**：204 无响应体；`items` 随 plan 一并删除。
- **列出 plans**：返回该 scope 下已创建 plan 的完整对象，按 `version` 升序（与 registry 版本列表一致）。

错误体统一为嵌套形状（`httpx.Nested`）：

```json
{"error":{"code":"conflict","message":"版本 v0.14.0 的 plan 已存在（id: ...）"}}
```

错误码：

| HTTP | code | 场景 |
|------|------|------|
| 400 | `invalid_request` | 请求体不是合法 JSON / 含未知字段；`title` 为空；`category` 非法 |
| 404 | `not_found` | 仓库 / scope / 版本不存在；plan 不存在；条目不存在 |
| 409 | `conflict` | 创建时该版本已存在 plan |
| 500 | `internal_error` | 存储读写失败等 |

## 4. 校验与约定

- JSON 请求体上限 1 MiB，`DisallowUnknownFields`（未知字段 400）。
- 请求体只接受 `items` / `title` / `category` / `done`；`id`、`repo`、`scope`、`version`、`prerelease`、
  `progress`、时间戳均为服务端字段，出现在请求中按未知字段拒绝。
- `version` 校验复用 registry 口径（`registry.ValidateVersion`，不带 scope 前缀），`prerelease` 复用 `registry.IsPrerelease`。
- `title` 先去首尾空白再判空；`category` 仅接受下列小写枚举值：

  | 值 | 含义 |
  |----|------|
  | `added` | 新增 |
  | `changed` | 变更 |
  | `fixed` | 修复 |
  | `removed` | 移除 |
  | `deprecated` | 弃用 |
  | `security` | 安全 |

- 时间戳统一 UTC；任何条目增删改都会刷新对应条目的 `updated_at` 与所属 plan 的 `updated_at`。

## 5. 持久化与装配

- 走 `quanttide-core` 的 `storage`，集合名 `plans`，键为 `plans/<id>.json`；默认沿用 `QDEV_OPS_STORAGE_DRIVER` /
  `QDEV_OPS_STORAGE_PATH`，不新增配置项。
- 泛型仓储用 `repo.Collection[Plan]`：`List / Get / Create / Update`；`items` 内嵌于 Plan 一起持久化。
- 每个 `(repo, scope, version)` 唯一：创建前扫描 `plans` 集合判重（与 release / registry 的判重方式一致）。
- 对外路由装配走 `server.App.Mount`（`Register(*http.ServeMux)`），在 `handler.NewApp` 中挂载。

## 6. 示例

```bash
# 前置：registry 已登记 repo/scope/version（v0.14.0）

# 为版本创建 plan（一次性导入多条条目；保留完成状态）
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan \
  -H 'Content-Type: application/json' \
  -d '{"items":[
        {"title":"contract 消费对齐云端","category":"changed"},
        {"title":"code status --json","category":"added","done":true}
      ]}'

# 读取版本 plan（含 progress）
curl localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan

# 勾选条目完成
curl -X PATCH localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan/items/<item_id> \
  -H 'Content-Type: application/json' -d '{"done":true}'

# 清理已完成条目
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan/clean

# 预发布版本同样直接建 plan，不需要类型字段
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0-rc.1/plan \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"title":"rc 回归验证","category":"fixed"}]}'

# 查看 scope 下所有版本规划进度
curl localhost:8080/repos/qtcloud-devops/scopes/cli/plans
```
