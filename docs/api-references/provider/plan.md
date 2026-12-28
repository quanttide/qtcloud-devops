# 版本规划（plan）API 设计

> plan 以版本为锚点，正式版本与预发布版本使用同一模型，不设 kind 等类型字段。
> 路由直挂，**不带 `/api` 前缀**。

## 1. 建模

- **Plan = 一个版本的规划**：该版本要交付哪些条目、每条是否完成。
- 唯一键：`(repo, scope, version)`，一个版本至多一个 plan。
- 版本来自 registry（`repo → scope → version`），plan 不创建版本：先登记版本，再为其创建 plan。
- 预发布不是 plan 的类型：`v0.14.0` 与 `v0.14.0-rc.1` 都是版本，各自拥有 plan；
  `prerelease` 只作为版本属性在响应中只读返回。
- 与 Release 独立：Plan 描述"做什么、做完没"，Release 记录"发没发、退没退"，两者不互相驱动状态。

## 2. 数据结构

### 2.1 Plan

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string (UUID) | 标准字段；由 `repo.Collection.Create` 分配 |
| `repo` | string | 仓库名（registry `repo.name`） |
| `scope` | string | scope 名（registry `scope.name`） |
| `version` | string | registry 版本号，不带 scope 前缀：`vX.Y.Z` 或 `vX.Y.Z-<prerelease>` |
| `prerelease` | bool | 只读；由 `version` 推导（是否带预发布后缀） |
| `items` | PlanItem[] | 规划条目；可为空数组 |
| `progress` | object | 只读计算，见 2.3；仅响应返回，不持久化 |
| `created_at` | time | 标准字段；创建时间，不可变 |
| `updated_at` | time | 标准字段；任何条目变更都会刷新 |
| `reported_by` | string | 可选；最后写入身份（provider 开启写鉴权时由登录令牌身份推导，忽略请求体自声明）。见 `src/provider/docs/auth.md` |

### 2.2 PlanItem

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `id` | string (UUID) | 否（服务端生成） | 条目 ID；在同一 plan 内唯一 |
| `title` | string | 是 | 条目描述；trim 后非空 |
| `category` | string | 否 | CHANGELOG 分类：`added` / `changed` / `fixed` / `removed` / `deprecated` / `security`；可省略 |
| `use_case_keys` | string[] | 否 | 关联的能力标识（同 scope 已登记的 use-case `key`）；用于“承诺 ↔ 验收”对位；去重保序 |
| `done` | bool | 否 | 是否完成；默认 `false` |
| `created_at` | time | 否（服务端生成） | 标准字段；创建时间，不可变 |
| `updated_at` | time | 否（服务端生成） | 标准字段；最后修改时间 |

### 2.3 Progress（只读计算）

```json
{"done": 1, "total": 2}
```

- `total` = `len(items)`；`done` = `items` 中 `done=true` 的数量；空 plan 为 `{done: 0, total: 0}`。
- 空 plan（`total = 0`）表示没有待办条目，不等同未完成；“交付完成”按不存在 `done=false` 条目判定，空 plan 同样满足。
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
      "use_case_keys": ["contract.read"],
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
| `POST` | `/repos/{repo}/scopes/{scope}/versions/{version}/plan/items` | 201 | 新增条目：`{title, category?, use_case_keys?, done?}` |
| `PATCH` | `/repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}` | 200 | 修改条目：`{title?, category?, use_case_keys?, done?}` |
| `DELETE` | `/repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}` | 200 | 删除条目 |
| `POST` | `/repos/{repo}/scopes/{scope}/versions/{version}/plan/clean` | 200 | 删除所有 `done=true` 的条目 |
| `GET` | `/repos/{repo}/scopes/{scope}/roadmap` | 200 | 导出 ROADMAP Markdown（scope 下正式版本计划集合，DeepSeek 生成）；`?format=json` 返回 `{"markdown":"..."}`；需登录 |
| `PUT` | `/repos/{repo}/scopes/{scope}/roadmap` | 200 | 读取 ROADMAP Markdown（`{markdown}`）：DeepSeek 语义解析并导入正式版本计划，返回更新后的 `PlanResponse[]` |
| `GET` | `/repos/{repo}/scopes/{scope}/versions/{version}/todo` | 200 | 导出 TODO Markdown（该正式版下预发布版本计划集合，DeepSeek 生成）；错误与鉴权同 ROADMAP 导出 |
| `PUT` | `/repos/{repo}/scopes/{scope}/versions/{version}/todo` | 200 | 读取 TODO Markdown（`{markdown}`）：解析并导入该正式版下预发布版本计划，返回更新后的 `PlanResponse[]` |

语义约定：

- **版本必须先存在**：路由按 `repo → scope → version` 解析 registry，任一不存在返回 404；plan 接口不隐式创建版本。
- **创建 plan**：`items` 可省略（默认 `[]`）；每个条目为 `{title, category?, use_case_keys?, done?}`，`id` 与时间由服务端生成；
  同一 `(repo, scope, version)` 只允许一个 plan，重复创建返回 409。
- **条目写操作返回更新后的完整 Plan**（含重算的 `progress`），客户端无需二次查询。
  - `POST items`：`done` 省略时为 `false`。
  - `PATCH item`：字段按需提供；`title` 提供时 trim 后必须非空；`category` 传空字符串表示清除分类；
    `use_case_keys` 提供时整组覆盖，传 `[]` 表示清除关联；`done` 提供时覆盖原值。`item_id` 不存在返回 404。
  - `use_case_keys`：每个 key 须为同 scope 已登记的 use-case 能力 `key`（任何版本），未知能力返回 400；
    逐项 trim，拒绝空项，重复项去重保留首次出现顺序；空数组合 `[]` 与省略均表示无关联。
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
| 400 | `invalid_request` | 请求体不是合法 JSON / 含未知字段；`title` 为空；`category` 非法；`use_case_keys` 含空项或引用了同 scope 未登记的能力；Markdown 读取解析出的版本不在允许范围或条目校验失败 |
| 404 | `not_found` | 仓库 / scope / 版本不存在；plan 不存在；条目不存在 |
| 401 | `unauthorized` / `invalid_token` | LLM 导出端点（含 GET）缺少或无效 Bearer 令牌 |
| 409 | `conflict` | 创建时该版本已存在 plan |
| 500 | `internal_error` | 存储读写失败等 |
| 502 | `llm_error` | 调用 DeepSeek 失败或返回空/不可用内容 |
| 503 | `llm_unavailable` | LLM 未配置（`LLM_API_KEY` / `DEEPSEEK_API_KEY` 未设置） |

## 4. 校验与约定

- JSON 请求体上限 1 MiB；未知字段按 400 拒绝。
- 请求体只接受 `items` / `title` / `category` / `use_case_keys` / `done`；`id`、`repo`、`scope`、`version`、`prerelease`、
  `progress`、时间戳均为服务端字段，出现在请求中按未知字段拒绝。
- `version` 为 registry 版本号（`vX.Y.Z` 或 `vX.Y.Z-<prerelease>`，不带 scope 前缀），须已在 registry 登记；`prerelease` 由服务端按版本号后缀推导。
- `title` 先去首尾空白再判空；`category` 仅接受下列小写枚举值：

  | 值 | 含义 |
  |----|------|
  | `added` | 新增 |
  | `changed` | 变更 |
  | `fixed` | 修复 |
  | `removed` | 移除 |
  | `deprecated` | 弃用 |
  | `security` | 安全 |

- `use_case_keys`：依赖同 scope 的 use-case 登记（见 `use-case.md`）；能力 `key` 是跨版本稳定标识，
  按 scope 跨版本并集校验（不要求被引用的 key 在当前版本 use-case 快照中）。
- 时间戳统一 UTC；任何条目增删改都会刷新对应条目的 `updated_at` 与所属 plan 的 `updated_at`。

## 5. ROADMAP / TODO Markdown（LLM 导出与读取）

- **ROADMAP**：scope 下正式版本（`prerelease=false`）的计划集合。
- **TODO**：某个正式版（路径 `{version}`）下预发布版本（`v{version}-alpha|beta|rc.N`）的计划集合。
- 两种文档的导出（plan → Markdown）与读取导入（Markdown → plan）均由 provider 调用 DeepSeek 完成，
  不使用旧 `quanttide-devops` 的 ROADMAP 解析器；provider plan 仍是唯一正本，Markdown 是导出/迁移视图。

### 5.1 导出（plan → Markdown）

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/repos/{repo}/scopes/{scope}/roadmap` | 读取 scope 下 `prerelease=false` 且已有 plan 的版本，按语义化版本降序交 LLM 生成；无正式版本 plan 时返回 `200` 空文档 `# ROADMAP` 且不调用 LLM |
| `GET` | `/repos/{repo}/scopes/{scope}/versions/{version}/todo` | `{version}` 须为已登记正式版（预发布版本返回 `400 invalid_request`、不存在 `404 not_found`）；聚合其下已有 plan 的预发布版本按语义化版本升序；无预发布 plan 时返回 `200` 空文档 `# TODO` 且不调用 LLM |

- 响应默认 `text/markdown; charset=utf-8` 正文；`?format=json` 返回 `{"markdown":"..."}`。
- 鉴权：两个端点（含 GET 导出）按次计费，需 Bearer 登录令牌（未登录 `401 unauthorized`、无效 `401 invalid_token`），
  与其它公开读端点不同。
- 格式：一级标题 `# ROADMAP` / `# TODO`；每个版本 `## [<version>]`；分类标题
  `### Added` / `### Changed` / `### Fixed` / `### Removed` / `### Deprecated` / `### Security`（无分类条目归 `### Uncategorized`）；
  条目 `- [ ] <title>` / `- [x] <title>`；带 `use_case_keys` 的条目行尾追加 `<!-- use_case_keys: k1, k2 -->`。
- LLM 配置：`LLM_API_KEY`（回退 `DEEPSEEK_API_KEY`）、`LLM_BASE_URL`（默认 `https://api.deepseek.com`）、
  `LLM_MODEL`（默认 `deepseek-v4-flash`）、`QDEV_OPS_LLM_TIMEOUT`（默认 30s）；未配置时启动告警且端点返回
  `503 llm_unavailable`；调用失败或返回空内容返回 `502 llm_error`。

### 5.2 读取（Markdown → plan 导入）

| 方法 | 路径 | 说明 |
|------|------|------|
| `PUT` | `/repos/{repo}/scopes/{scope}/roadmap` | 请求 `{"markdown":"..."}`；DeepSeek 语义解析为我们的 plan 格式；仅接受已登记正式版本；对 Markdown 中出现的版本整体替换该版本 plan 的 `items`（plan 不存在则创建，未出现版本不变）；返回更新后的 `PlanResponse[]`（按 version 升序） |
| `PUT` | `/repos/{repo}/scopes/{scope}/versions/{version}/todo` | `{version}` 须为已登记正式版（预发布版本 400）；解析为属于该正式版的预发布版本（`v{version}-alpha|beta|rc.N`）计划，范围外版本 400；语义同 ROADMAP 读取 |

- 请求体上限 1 MiB，未知字段 400；`markdown` trim 后为空返回 `400 invalid_request`。
- 版本校验：解析出的版本须在允许范围内且已登记（ROADMAP：`prerelease=false`；TODO：该正式版下预发布版本）；
  出现未知/范围外版本返回 `400 invalid_request` 并列出问题版本；任何校验失败不写入。
- 条目校验：`title` trim 后非空；`category` 为空或六类枚举（大小写归一化）；`done` 为布尔；
  出现 `use_case_keys` 时逐项按同 scope 已登记能力校验；任一条不合法返回 `400 invalid_request` 并标明版本与条目序号。
- LLM 输出强制 JSON（`response_format: json_object`）：非法 JSON、缺少 `versions` 字段或必填字段
  （`version` / `items` / `title` / `done`）返回 `502 llm_error`；未解析出任何版本或版本无条目返回 `400 invalid_request`。
- 写入：按版本整体替换 items（plan 已存在保留 id / created_at，刷新 `updated_at` 与 `reported_by`；
  plan 不存在则创建）；未出现在 Markdown 的版本保持不变；响应 `200` 返回更新后的 `PlanResponse[]`（按 version 升序）。
- 鉴权：`PUT` 走写鉴权（未登录 `401`），支持 `Idempotency-Key` 幂等去重与重放。

## 6. 示例

```bash
# 前置：registry 已登记 repo/scope/version（v0.14.0）

# 为版本创建 plan（一次性导入多条条目；保留完成状态）
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan \
  -H 'Content-Type: application/json' \
  -d '{"items":[
        {"title":"contract 消费对齐云端","category":"changed","use_case_keys":["contract.read"]},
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

# 导出 ROADMAP（LLM 端点需登录；省略 ?format=json 时返回 text/markdown）
curl -H 'Authorization: Bearer <token>' \
  localhost:8080/repos/qtcloud-devops/scopes/cli/roadmap

# 导出某正式版下预发布版本计划 TODO
curl -H 'Authorization: Bearer <token>' \
  localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/todo

# 读取 ROADMAP Markdown：LLM 解析语义并整体替换对应正式版本 plan 条目
curl -X PUT -H 'Authorization: Bearer <token>' -H 'Content-Type: application/json' \
  localhost:8080/repos/qtcloud-devops/scopes/cli/roadmap \
  -d '{"markdown":"# ROADMAP"}'

# 读取 TODO Markdown：导入某正式版下预发布版本计划
curl -X PUT -H 'Authorization: Bearer <token>' -H 'Content-Type: application/json' \
  localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/todo \
  -d '{"markdown":"# TODO"}'
```
