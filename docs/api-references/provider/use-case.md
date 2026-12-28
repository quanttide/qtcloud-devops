# 用例（use case）API 设计

> 版本在 test 阶段的用例登记，以版本为锚点，由 CI / agent 上报；test 只作阶段名，实体名用可数名词 UseCase。
> 与 Git / GitHub 解绑：不登记 commit，不记录 branch / ref 等版本控制概念。
> 路由直挂，不带 `/api` 前缀。

## 1. 建模

- UseCase 是一个版本在 test 阶段的**能力清单快照**：记录该版本验证了哪些能力、每项能力的结论与证据引用。
- `key` 是**跨版本稳定的能力标识**（点分命名空间，如 `auth.login`、`plan.item.create`）：同 `key` 跨版本指同一能力；
  跨版本按 `key` 聚合形成 scope 的**能力全貌**（catalog，见 3. `GET .../use-cases/catalog`）。
- **快照口径（非增量）**：`PUT` 整份替换，一次上报即该版本当前的能力清单；`cases` 数组顺序即优先级并落库保留。
  某版本快照中缺少某个 `key`，表示该版本**未验证**该能力（不是沿用旧版本结论）。
- 条目可选 `group`（旅程分组，如 `auth` / `plan`，用于能力清单分组）与 `criteria`（判定规则 `given` / `when` / `then`，
  至少一条 `then`），把“怎么算通过”写进记录。
- 与 Plan / Revision / Artifact / Release 同为版本锚定记录：唯一键 `(repo, scope, version)`，一个版本至多一份当前 UseCase 登记；版本必须先存在于 registry，UseCase 不创建版本。
- test 只作为阶段名，实体名用可数名词 `UseCase`，不设 `Test` 实体。
- UseCase 关注验证层的用例（怎么验证、过没过），不表达需求定义；需求追溯由 plan 条目的 `use_case_keys` 关联（见 `plan.md`）。
- 粒度：以验收 / 行为级用例为主；单元测试明细不入库，覆盖率等质量指标归 audit 上报。
- `evidence` 用于引用验证证据（审计报告 ID、CI 运行 ID、报告地址等），供后续发布闸门消费；当前只存引用，不校验其指向对象是否存在。
- 与 Plan / Revision / Artifact / Release 独立：UseCase 不驱动它们的状态，反向亦然。
- 旧记录兼容：`v0.1.0-beta.4` 之前写入的记录没有 `group` / `criteria` 字段，读取时按空值处理（缺字段即未声明）。
- 数据来源：CI / agent 上报（`PUT` 整份登记）；`reported_by` 记录来源。

## 2. 数据结构

### 2.1 UseCase

| 字段 | 类型 | 语义 |
|------|------|------|
| `id` | string (UUID) | 标准字段；由 `repo.Collection.Create` 分配 |
| `repo` | string | 仓库名（registry `repo.name`） |
| `scope` | string | scope 名（registry `scope.name`） |
| `version` | string | registry 版本号，不带 scope 前缀：`vX.Y.Z` 或 `vX.Y.Z-<prerelease>` |
| `prerelease` | bool | 只读；由 `version` 推导（是否带预发布后缀） |
| `cases` | UseCaseItem[] | 能力清单快照；响应恒为数组（无条目时 `[]`）；数组顺序即优先级 |
| `summary` | object | 只读计算，见 2.4；仅响应返回，不持久化 |
| `reported_by` | string | 可选；上报来源（如 `ci` / `agent`，不做枚举限制）；provider 开启写鉴权时由登录令牌身份推导，忽略自声明值 |
| `reported_at` | time | 只读；最后一次上报时间（`PUT` 时由服务端写 UTC 时间） |
| `created_at` | time | 标准字段；首次创建时间，不可变 |
| `updated_at` | time | 标准字段；任何 `PUT` 都会刷新 |

### 2.2 UseCaseItem

| 字段 | 类型 | 必填 | 语义 |
|------|------|------|------|
| `key` | string | 是 | 能力标识；点分命名空间（如 `auth.login`），trim 后非空且格式合法，同一 UseCase 内唯一；同 `key` 跨版本指同一能力 |
| `title` | string | 是 | 能力描述；trim 后非空 |
| `group` | string | 否 | 旅程分组（如 `auth` / `plan`）；trim 后为空视为未分组；不做格式限制 |
| `status` | string | 否 | 验证结论：`planned` / `passed` / `failed` / `skipped`；省略或空按 `planned` |
| `evidence` | string | 否 | 验证证据引用（如审计报告 ID、CI 运行 ID、报告地址）；不做格式限制 |
| `criteria` | Criteria | 否 | 判定规则（见 2.3）；提供时至少一条 `then` |

条目不带服务端 `id`：跨次上报的对应关系由上报方提供的 `key` 承担。

### 2.3 Criteria

| 字段 | 类型 | 必填 | 语义 |
|------|------|------|------|
| `given` | string[] | 否 | 前提条件；可省略 |
| `when` | string[] | 否 | 触发操作；可省略 |
| `then` | string[] | 是（提供 `criteria` 时） | 预期结果；至少一条 |

- 每一段逐条 trim；任一条 trim 后为空返回 400 `invalid_request`。
- `given` / `when` 为空数组视为未提供（响应中省略）；`criteria` 整项省略视为未声明。
- 提供 `criteria` 但 `then` 为空（含 `{}`）返回 400。

### 2.4 Summary（只读计算）

```json
{"total": 2, "planned": 0, "passed": 1, "failed": 1, "skipped": 0}
```

- `total` = `len(cases)`；`planned` / `passed` / `failed` / `skipped` 为各状态条目计数；空 `cases` 全为 0。
- 仅出现在响应中；请求体带 `summary` 会被拒绝（未知字段）。

### 2.5 Catalog（只读聚合视图）

`GET /repos/{repo}/scopes/{scope}/use-cases/catalog` 按 `key` 聚合 scope 下所有版本的能力清单，得到 scope 能力全貌。

```json
{
  "repo": "qtcloud-devops",
  "scope": "provider",
  "versions": ["v0.1.0-beta.3", "v0.1.0-beta.4"],
  "capabilities": [
    {
      "key": "auth.login",
      "title": "登录",
      "group": "auth",
      "criteria": {"then": ["返回令牌"]},
      "order": 0,
      "latest_version": "v0.1.0-beta.4",
      "status": "passed",
      "evidence": "ci/run/123",
      "versions": ["v0.1.0-beta.3", "v0.1.0-beta.4"],
      "missing_versions": []
    }
  ],
  "summary": {"total": 1, "planned": 0, "passed": 1, "failed": 0, "skipped": 0, "versions": 2},
  "warnings": []
}
```

| 字段 | 类型 | 语义 |
|------|------|------|
| `versions` | string[] | 已登记 UseCase 的版本（按版本语义化升序）；未登记 UseCase 的版本不参与聚合 |
| `capabilities` | CatalogCapability[] | 按 `key` 聚合后的能力条目；顺序见下方规则 |
| `capabilities[].key` | string | 能力标识 |
| `capabilities[].title` / `group` / `criteria` | — | 取自**最新覆盖版本**的条目 |
| `capabilities[].order` | int | 在最新覆盖版本 `cases` 中的顺序（0 基，顺序即优先级） |
| `capabilities[].latest_version` | string | 最新覆盖该能力的版本 |
| `capabilities[].status` / `evidence` | — | 最新覆盖版本中的验证结论与证据引用 |
| `capabilities[].versions` | string[] | 覆盖该能力的版本（按版本升序） |
| `capabilities[].missing_versions` | string[] | 已有 UseCase 快照但缺少该 `key` 的版本（按版本升序，即缺口） |
| `summary` | object | 只读汇总：`total` = 能力数；`planned` / `passed` / `failed` / `skipped` 按每项的**最新状态**计数；`versions` = 已登记 UseCase 的版本数 |
| `warnings` | string[] | 同 `key` 跨版本的 `title` / `group` / `criteria` 不一致时逐条列出（以最新覆盖版本为基准比较） |

- 能力顺序：从最新版本向旧版本扫描，`key` 首次出现的顺序即 catalog 顺序（最新快照的优先级优先，历史能力按其所处快照顺序追加）。
- `capabilities`、`versions`、`warnings` 恒为数组（空时为 `[]`）。
- catalog 只读聚合：不修改数据，不重算验证结论。

### 2.6 响应示例

```json
{
  "id": "c1d2e3f4-0000-4000-8000-000000000001",
  "repo": "qtcloud-devops",
  "scope": "provider",
  "version": "v0.1.0",
  "prerelease": false,
  "cases": [
    {
      "key": "plan.item.create",
      "title": "新增条目后 progress.total 加 1",
      "group": "plan",
      "status": "passed",
      "evidence": "audit/plan/2026-12-25",
      "criteria": {
        "given": ["已有版本 plan"],
        "when": ["POST .../plan/items"],
        "then": ["返回 201", "progress.total 加 1"]
      }
    },
    {
      "key": "plan.item.patch",
      "title": "修改条目 done 后 progress 重算",
      "group": "plan",
      "status": "failed"
    }
  ],
  "summary": {"total": 2, "planned": 0, "passed": 1, "failed": 1, "skipped": 0},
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
- `{version}`：registry 版本号，不带 scope 前缀（如 `v0.1.0`、`v0.1.0-rc.1`）

| 方法 | 路径 | 成功 | 行为 |
|------|------|------|------|
| `GET` | `/repos/{repo}/scopes/{scope}/use-cases` | 200 | 列出该 scope 下所有版本的 UseCase（完整对象数组，按 `version` 升序） |
| `GET` | `/repos/{repo}/scopes/{scope}/use-cases/catalog` | 200 | 跨版本能力全貌（按 `key` 聚合，见 2.5） |
| `GET` | `/repos/{repo}/scopes/{scope}/versions/{version}/use-case` | 200 | 读取版本 UseCase（含 `cases`、`summary`）；未登记 404 |
| `PUT` | `/repos/{repo}/scopes/{scope}/versions/{version}/use-case` | 200/201 | 上报 / 覆盖登记：不存在创建（201），存在整份替换（200） |
| `DELETE` | `/repos/{repo}/scopes/{scope}/versions/{version}/use-case` | 204 | 删除版本 UseCase（不存在 404） |

语义约定：

版本必须先存在：路由按 `repo → scope → version` 解析 registry，任一不存在返回 404；UseCase 接口不隐式创建版本。

`PUT` 是幂等 upsert：请求体即整份登记（`cases` / `reported_by`），未提供的可选字段按清空处理（整份替换，不做字段级合并）。`id`、`created_at` 保留；每次 `PUT` 都由服务端刷新 `reported_at` 与 `updated_at`（UTC 当前时间）。一个版本只保留一份当前 UseCase，`(repo, scope, version)` 唯一；历史不保留，后续若需历史另开集合 / 接口。

快照语义：`cases` 是该版本的能力清单快照，不是增量补丁；缺项 = 该版本未验证该能力。`cases` 数组顺序即优先级并落库保留。

条目更新无条目级 PATCH：改某条用例的状态需整份 `PUT`，跨次对应靠 `key`。空登记允许：`PUT` 请求体 `{}` 合法（占位登记，响应中 `cases` 为 `[]`、`summary` 全为 0），后续上报再补齐字段。`cases` 内 `key` 重复一律 400 `invalid_request`，不隐式去重。

不重算、不验证：provider 不校验 `evidence` 指向对象是否存在、不重算覆盖率、不判定用例结论真伪；`summary` 只做计数。UseCase 不驱动 Plan / Revision / Artifact / Release 状态，反向亦然。

不接受版本控制字段：`commits` / `sha` / `branch` / `ref` / `base` / `head` / `url` / `author` 等一律按未知字段 400 拒绝。

错误体统一为嵌套形状（`httpx.Nested`）：

```json
{"error":{"code":"invalid_request","message":"..."}}
```

错误码：

| HTTP | code | 场景 |
|------|------|------|
| 400 | `invalid_request` | 请求体不是合法 JSON / 含未知字段（含 commit 等版本控制字段）；`key` 为空或格式非法；`key` 重复；`title` 为空；`status` 非法；`criteria` 无 `then` 或含空项 |
| 404 | `not_found` | 仓库 / scope / 版本不存在；UseCase 不存在 |
| 500 | `internal_error` | 存储读写失败等 |

## 4. 校验与约定

JSON 请求体上限 1 MiB；未知字段按 400 拒绝。请求体只接受 `cases` / `reported_by`，以及 `cases` 条目的 `key` / `title` / `group` / `status` / `evidence` / `criteria`（`given` / `when` / `then`）；`id`、`repo`、`scope`、`version`、`prerelease`、`summary`、`reported_at`、`created_at`、`updated_at` 均为服务端字段，出现在请求中按未知字段拒绝。

`version` 为 registry 版本号（不带 scope 前缀）；路径中的 `version` 已由 registry 前置保证存在，`prerelease` 由服务端按版本号后缀推导。

`key` 格式：点分命名空间，每段以小写字母开头，仅含小写字母、数字与连字符，且不以连字符结尾；总长不超过 64。合法示例：`a`、`auth.login`、`plan.item.create`、`auth.login-v2`；非法示例：`Auth.login`、`auth..login`、`auth.login_v2`、`auth.login-`、`1auth.login`。`key` 在跨版本能力视图里是同一能力的唯一标识，改动 `key` 等同于声明一个新能力。

字段 trim：`reported_by` / `cases[].key` / `cases[].title` / `cases[].group` / `cases[].status` / `cases[].evidence`、`cases[].criteria.{given,when,then}[]`；空字符串视为未提供；`key` / `title` trim 后为空返回 400。`cases[].key` 在同一 UseCase 内唯一（trim 后比较）。

`group` 为可选自由文本，只做 trim，不做枚举 / 格式限制。

`criteria` 为可选对象：提供时 `then` 至少一条，每一段逐条 trim 后不得为空，否则 400；`given` / `when` 可为空。

`cases[].status` 仅接受四个小写枚举值：`planned`（计划验证，尚未执行）、`passed`（通过）、`failed`（失败）、`skipped`（跳过）；省略或空字符串按 `planned` 处理，其它值 400。

`cases[].evidence` 不做格式限制，也不由 provider 校验；`reported_by` 不做枚举限制（开启写鉴权时由令牌身份推导，忽略请求体自声明值）；`reported_at` 由服务端生成 UTC。见 `src/provider/docs/auth.md`。服务端不拉取 git、不调 CLI、不存源码与 diff、不存测试日志、不做扫描；不感知任何代码托管平台。

旧记录兼容：未带 `group` / `criteria` 的存量记录按空值读取，不触发校验，也不影响 catalog 聚合。

## 5. 示例

```bash
# 前置：registry 已登记 repo/scope/version（v0.1.0-beta.4）

# 上报能力快照（不存在创建 201，存在整份替换 200）；顺序即优先级
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.1.0-beta.4/use-case \
  -H 'Content-Type: application/json' \
  -d '{
    "cases": [
      {
        "key": "plan.item.create",
        "title": "新增条目后 progress.total 加 1",
        "group": "plan",
        "status": "passed",
        "evidence": "ci/run/123",
        "criteria": {
          "given": ["已有版本 plan"],
          "when": ["POST .../plan/items"],
          "then": ["返回 201", "progress.total 加 1"]
        }
      },
      {
        "key": "plan.item.patch",
        "title": "修改条目 done 后 progress 重算",
        "group": "plan",
        "status": "failed"
      }
    ],
    "reported_by": "ci"
  }'

# 读取版本 UseCase（含 summary）
curl localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.1.0-beta.4/use-case

# 查看 scope 下所有版本的 UseCase
curl localhost:8080/repos/qtcloud-devops/scopes/provider/use-cases

# 查看 scope 能力全貌（按 key 跨版本聚合：最新状态、覆盖版本与缺口）
curl localhost:8080/repos/qtcloud-devops/scopes/provider/use-cases/catalog

# 占位登记（允许空体，后续上报补齐）
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.1.0-rc.1/use-case \
  -H 'Content-Type: application/json' -d '{}'

# 删除版本 UseCase
curl -X DELETE localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.1.0/use-case
```
