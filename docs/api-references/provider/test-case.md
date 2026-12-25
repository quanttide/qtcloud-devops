# 测试用例（test case）API 设计

> 版本在 test 阶段的用例登记，以版本为锚点，由 CI / agent 上报；test 只作阶段名，实体名用可数名词 TestCase。
> provider 自己读写（`quanttide-core` storage），不调用 CLI；与 Git / GitHub 解绑：不登记 commit，不记录 branch / ref 等版本控制概念。
> 路由直挂，不带 `/api` 前缀。
> 术语统一使用 scope，不使用 component。

## 1. 建模

- TestCase 是一个版本在 test 阶段的用例登记：记录该版本验证了哪些用例、每个用例的结论与证据引用。
- 与 Plan / Revision / Artifact / Release 同为版本锚定记录：唯一键 `(repo, scope, version)`，一个版本至多一份当前 TestCase 登记；版本必须先存在于 registry，TestCase 不创建版本。
- test 只作为阶段名，实体名用可数名词 `TestCase`，不设 `Test` 实体。
- 与 UseCase 区分：UseCase 属于 plan / 需求侧（要支持哪些业务场景），TestCase 是验证层的用例（怎么验证、过没过）；TestCase 不表达需求定义，后续若需需求追溯再关联 Plan 条目。
- 粒度：以验收 / 行为级用例为主；单元测试明细不入库，覆盖率等质量指标归 audit 上报。
- `evidence` 用于引用验证证据（审计报告 ID、CI 运行 ID、报告地址等），供后续发布闸门消费；当前只存引用，不校验其指向对象是否存在。
- 与 Plan / Revision / Artifact / Release 独立：TestCase 不驱动它们的状态，反向亦然。
- 数据来源：CI / agent 上报（`PUT` 整份登记）；`reported_by` 记录来源。

## 2. 数据结构

### 2.1 TestCase

| 字段 | 类型 | 语义 |
|------|------|------|
| `id` | string (UUID) | 标准字段；由 `repo.Collection.Create` 分配 |
| `repo` | string | 仓库名（registry `repo.name`） |
| `scope` | string | scope 名（registry `scope.name`） |
| `version` | string | registry 版本号，不带 scope 前缀：`vX.Y.Z` 或 `vX.Y.Z-<prerelease>` |
| `prerelease` | bool | 只读；由 `version` 推导，口径同 `registry.IsPrerelease` |
| `cases` | TestCaseItem[] | 用例清单；响应恒为数组（无条目时 `[]`） |
| `summary` | object | 只读计算，见 2.3；仅响应返回，不持久化 |
| `reported_by` | string | 可选；上报来源（如 `ci` / `agent`，不做枚举限制） |
| `reported_at` | time | 只读；最后一次上报时间（`PUT` 时由服务端写 UTC 时间） |
| `created_at` | time | 标准字段；首次创建时间，不可变 |
| `updated_at` | time | 标准字段；任何 `PUT` 都会刷新 |

### 2.2 TestCaseItem

| 字段 | 类型 | 必填 | 语义 |
|------|------|------|------|
| `key` | string | 是 | 用例标识；trim 后非空，同一 TestCase 内唯一；跨次上报用它对应同一用例 |
| `title` | string | 是 | 用例描述；trim 后非空 |
| `status` | string | 否 | 验证结论：`planned` / `passed` / `failed` / `skipped`；省略为 `planned` |
| `evidence` | string | 否 | 验证证据引用（如审计报告 ID、CI 运行 ID、报告地址）；不做格式限制 |

条目不带服务端 `id`：跨次上报的对应关系由上报方提供的 `key` 承担。

### 2.3 Summary（只读计算）

```json
{"total": 2, "planned": 0, "passed": 1, "failed": 1, "skipped": 0}
```

- `total` = `len(cases)`；`planned` / `passed` / `failed` / `skipped` 为各状态条目计数；空 `cases` 全为 0。
- 仅出现在响应中；请求体带 `summary` 会被拒绝（未知字段）。

### 2.4 响应示例

```json
{
  "id": "c1d2e3f4-0000-4000-8000-000000000001",
  "repo": "qtcloud-devops",
  "scope": "provider",
  "version": "v0.1.0",
  "prerelease": false,
  "cases": [
    {
      "key": "plan-create-conflict",
      "title": "同一版本重复创建 plan 返回 409",
      "status": "passed",
      "evidence": "audit/plan/2026-12-25"
    },
    {
      "key": "plan-item-patch",
      "title": "修改条目 done 后 progress 重算",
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
| `GET` | `/repos/{repo}/scopes/{scope}/test-cases` | 200 | 列出该 scope 下所有版本的 TestCase（完整对象数组，按 `version` 升序） |
| `GET` | `/repos/{repo}/scopes/{scope}/versions/{version}/test-case` | 200 | 读取版本 TestCase（含 `cases`、`summary`）；未登记 404 |
| `PUT` | `/repos/{repo}/scopes/{scope}/versions/{version}/test-case` | 200/201 | 上报 / 覆盖登记：不存在创建（201），存在整份替换（200） |
| `DELETE` | `/repos/{repo}/scopes/{scope}/versions/{version}/test-case` | 204 | 删除版本 TestCase（不存在 404） |

语义约定：

版本必须先存在：路由按 `repo → scope → version` 解析 registry，任一不存在返回 404；TestCase 接口不隐式创建版本。

`PUT` 是幂等 upsert：请求体即整份登记（`cases` / `reported_by`），未提供的可选字段按清空处理（整份替换，不做字段级合并）。`id`、`created_at` 保留；每次 `PUT` 都由服务端刷新 `reported_at` 与 `updated_at`（UTC 当前时间）。一个版本只保留一份当前 TestCase，`(repo, scope, version)` 唯一；历史不保留，后续若需历史另开集合 / 接口。

条目更新无条目级 PATCH：改某条用例的状态需整份 `PUT`，跨次对应靠 `key`。空登记允许：`PUT` 请求体 `{}` 合法（占位登记，响应中 `cases` 为 `[]`、`summary` 全为 0），后续上报再补齐字段。`cases` 内 `key` 重复一律 400 `invalid_request`，不隐式去重。

不重算、不验证：provider 不校验 `evidence` 指向对象是否存在、不重算覆盖率、不判定用例结论真伪；`summary` 只做计数。TestCase 不驱动 Plan / Revision / Artifact / Release 状态，反向亦然。

不接受版本控制字段：`commits` / `sha` / `branch` / `ref` / `base` / `head` / `url` / `author` 等一律按未知字段 400 拒绝。

错误体统一为嵌套形状（`httpx.Nested`）：

```json
{"error":{"code":"invalid_request","message":"..."}}
```

错误码：

| HTTP | code | 场景 |
|------|------|------|
| 400 | `invalid_request` | 请求体不是合法 JSON / 含未知字段（含 commit 等版本控制字段）；`key` / `title` 为空；`key` 重复；`status` 非法 |
| 404 | `not_found` | 仓库 / scope / 版本不存在；TestCase 不存在 |
| 500 | `internal_error` | 存储读写失败等 |

## 4. 校验与约定

JSON 请求体上限 1 MiB，`DisallowUnknownFields`（未知字段 400）。请求体只接受 `cases` / `reported_by`，以及 `cases` 条目的 `key` / `title` / `status` / `evidence`；`id`、`repo`、`scope`、`version`、`prerelease`、`summary`、`reported_at`、`created_at`、`updated_at` 均为服务端字段，出现在请求中按未知字段拒绝。

`version` 校验复用 registry 口径（`registry.ValidateVersion`，不带 scope 前缀），`prerelease` 复用 `registry.IsPrerelease`；路径中的 `version` 已由 registry 前置保证存在。

字段 trim：`reported_by` / `cases[].key` / `cases[].title` / `cases[].status` / `cases[].evidence`；空字符串视为未提供；`key` / `title` trim 后为空返回 400。`cases[].key` 在同一 TestCase 内唯一（trim 后比较）。

`cases[].status` 仅接受四个小写枚举值：`planned`（计划验证，尚未执行）、`passed`（通过）、`failed`（失败）、`skipped`（跳过）；省略或空字符串按 `planned` 处理，其它值 400。

`cases[].evidence` 不做格式限制，也不由 provider 校验；`reported_by` 不做枚举限制；`reported_at` 由服务端生成 UTC。服务端不拉取 git、不调 CLI、不存源码与 diff、不存测试日志、不做扫描；不感知任何代码托管平台。

## 5. 持久化与装配

- 走 `quanttide-core` 的 `storage`，集合名 `test_cases`，键为 `test_cases/<id>.json`。
- 默认沿用 `QDEV_OPS_STORAGE_DRIVER` / `QDEV_OPS_STORAGE_PATH`，不新增配置项。
- 泛型仓储用 `repo.Collection[TestCase]`：`List / Get / Create / Update / Delete`；`cases` 内嵌于 TestCase 一起持久化。
- `summary` 不持久化，响应由包装类型 `TestCaseResponse` 附加。
- 每个 `(repo, scope, version)` 唯一：创建前扫描 `test_cases` 集合判重（与 plan / revision / release / registry 的判重方式一致）。
- 对外路由装配走 `server.App.Mount`（`Register(*http.ServeMux)`），在 `handler.NewApp` 中挂载。
- 术语：统一使用 scope，不使用 component。

## 6. 示例

```bash
# 前置：registry 已登记 repo/scope/version（v0.1.0）

# 上报测试用例（不存在创建 201，存在替换 200）
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.1.0/test-case \
  -H 'Content-Type: application/json' \
  -d '{
    "cases": [
      {"key": "plan-create-conflict", "title": "同一版本重复创建 plan 返回 409", "status": "passed", "evidence": "audit/plan/2026-12-25"},
      {"key": "plan-item-patch", "title": "修改条目 done 后 progress 重算", "status": "failed"}
    ],
    "reported_by": "ci"
  }'

# 读取版本 TestCase（含 summary）
curl localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.1.0/test-case

# 查看 scope 下所有版本的 TestCase
curl localhost:8080/repos/qtcloud-devops/scopes/provider/test-cases

# 占位登记（允许空体，后续上报补齐）
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.1.0-rc.1/test-case \
  -H 'Content-Type: application/json' -d '{}'

# 删除版本 TestCase
curl -X DELETE localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.1.0/test-case
```
