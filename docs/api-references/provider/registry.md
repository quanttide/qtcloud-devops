# 仓库 / scope / 版本注册表（registry）设计

> 层级：仓库（如 `qtcloud-devops`）→ scope（如 `cli`）→ 版本（如 `v0.12.0`）。
> 约束：provider 自己持有注册信息（`quanttide-core` 的 `storage`），**不调用 CLI**；
> 路由直挂，**不带 `/api` 前缀**。

## 1. 记录结构

三张集合，各自独立存储（`repos` / `scopes` / `versions`）：

| 记录 | 集合 | 字段 | 说明 |
|------|------|------|------|
| `Repo` | `repos` | `id` / `name` / `default_scope` / `description?` / `url?` / `created_at` / `updated_at` | 仓库名唯一，如 `qtcloud-devops`；`default_scope` 是仓库默认 scope（缺省 `root`） |
| `Scope` | `scopes` | `id` / `repo` / `name` / `dir?` / `language?` / `package?` / `ci_workflow?` / `created_at` / `updated_at` | 同一仓库下 scope 名唯一，如 `repo=qtcloud-devops, name=cli` |
| `Version` | `versions` | `id` / `repo` / `scope` / `version` / `prerelease` / `lifecycle` / `created_at` / `updated_at` | 同一 scope 下版本号唯一，如 `v0.12.0`；`lifecycle` 为 `planned` / `released` / `yanked` |

- `id` 为 UUID，由 `repo.Collection.Create` 分配；URL 用**名称**定位（`/repos/{repo}/scopes/{scope}/versions/{version}`）。
- `Scope.Dir` / `Scope.Language` / `Scope.Package` 可选（如 `src/cli` / `rust` / `quanttide-auth`）：
  `package` 是该 scope 对外发布的包标识（Go module path / npm 包名 / crate 名 / pub 包名 / PyPI 发行名），
  供 CLI 把依赖清单里的包名反查成 `(repo, scope)`（见 `docs/api-references/provider/dependency.md`）；空则不对外发布。
- `Scope.CIWorkflow` 是契约 `ci_workflow` 的登记副本：契约 ↔ registry 漂移检测（`GET /repos/{repo}/scopes/drift`）比对 `dir` / `language` / `ci_workflow` 三项，见 `docs/views.md`。
- 仓库默认 scope 由 `Repo.default_scope` 显式声明（本仓为 `root`；未声明的存量记录按 `root` 读取）：
  无 scope 前缀的版本（如 `v0.2.0`）在 release 记录中归属它，不再硬编码 `root`；
  仓库级文件（README / CHANGELOG / docs / assets / tests）由 `root` scope（`dir: .`）覆盖。
- `Version.Version` 为带 `v` 前缀的语义化版本（`vX.Y.Z`，可带预发布后缀），**不带 scope 前缀**
  （scope 已在路径上表达）；`prerelease` 由版本号自动推导。
- `Version.Lifecycle` 为版本生命周期枚举：`planned`（缺省）/ `released` / `yanked`；
  存量未记录 `lifecycle` 的版本按 `planned` 读取；`GET .../versions?lifecycle=` 按它过滤。
- 版本标签校验与预发布判断复用 `versiontag` 的口径（`Validate` / `IsPrerelease`）。

## 2. 唯一性与校验

- 仓库名、scope 名：字母、数字、下划线、点、连字符、括号（`ValidName`）；`default_scope` 按名称规则校验，
  缺省为 `root`（如 `{"name":"qtcloud-devops","default_scope":"root"}`）。
- `drift` 是保留 scope 名（`GET /repos/{repo}/scopes/drift` 是漂移检测字面路由，同名 scope 会被遮蔽），
  创建 scope 与 scope 改名时按 `400 invalid_request` 拒绝。
- 仓库名全局唯一；scope 在同一 `repo` 下唯一；版本在同一 `(repo, scope)` 下唯一。
- 版本的 `lifecycle` 缺省为 `planned`，非法枚举值返回 `400 invalid_request`；
  `GET .../versions?lifecycle=planned|released|yanked` 过滤，未知取值返回 `400`。
- `package` 在同一 `language` 下唯一（已登记在同一 `language` 的其它 scope 上 → 409 `conflict`）；
  不同语言允许同名（如 npm / crates / PyPI 的 `quanttide-core`）；不做格式限制（仅 trim）。
- 同一版本号可存在于不同 scope（如 `cli/v0.12.0` 与 `provider/v0.12.0`）。
- 父资源不存在时（仓库/scope/版本）返回 404，不创建子资源。
- 仓库名可经 `PATCH /repos/{repo}` 改名，scope 名可经 `PATCH /repos/{repo}/scopes/{scope}` 改名；
  scope 的 `repo` 不可改；`dir` / `language` / `package` / `ci_workflow` 可经 `PATCH` 按需更新（空串清除），
  未知字段按 400 拒绝。

## 3. 删除与改名

删除与改名是**写操作**：启用写鉴权（`QDEV_OPS_AUTH_ENABLED=true`）时须携带 Bearer 令牌，
并支持 `Idempotency-Key` 幂等重放（见 `docs/auth.md` / `docs/idempotency.md`）。

### 3.1 仓库

- `DELETE /repos/{repo}`：
  - 仓库不存在 → `404 not_found`；
  - 存在任何关联记录 → `409 conflict`，错误 `message` 列出阻碍项（`scope cli`、`release cli/v0.12.0`、
    `plan` / `version` / `revision` / `artifact` / `use-case` / `deployment` / `audit` / `dependency` /
    `dependency target` 等）；不删除任何数据；
  - 无关联记录 → 删除仓库记录，返回 `204`。
- `PATCH /repos/{repo}`：请求体 `{"name":"新名"}`（按需提供；`{}` 返回当前仓库，不修改）。
  - 新名格式错误 → `400 invalid_request`；仓库不存在 → `404 not_found`；
  - 新名与既有仓库冲突 → `409 conflict`；
  - 改名成功后同步所有集合中的 `repo` 引用：`scopes` / `versions` / `plans` / `releases` / `revisions` /
    `artifacts` / `use_cases` / `deployments` / `audits` / `dependencies`（含其他仓库依赖记录中指向本仓库的
    `deps[].repo` 目标引用）；`release` / `audit` 缺 `repo` 的存量记录按 `qtcloud-devops` 匹配后补写新名；
  - 返回 `200` 更新后的仓库。

### 3.2 scope

- `DELETE /repos/{repo}/scopes/{scope}`：
  - 仓库或 scope 不存在 → `404 not_found`；
  - 存在关联记录 → `409 conflict` 并列出阻碍项：`release` / `revision` / `artifact` / `use-case` /
    `deployment` / `audit`（本 scope 的版本记录）与 `dependency`（源记录指向本 scope，或任意仓库的依赖目标指向本 scope）；
  - 无关联记录 → **级联删除**该 scope 的全部 `versions` 与 `plans`，再删除 scope 记录，返回 `204`。
- `PATCH /repos/{repo}/scopes/{scope}`：支持元数据 `{dir?, language?, package?, ci_workflow?}` 与改名 `name?`。
  - 改名校验：格式错误 / 保留名 `drift` → `400 invalid_request`；新名在此仓库下已被其它 scope 占用 → `409 conflict`；
  - 改名成功后同步所有集合中的 `scope` 引用：
    - `versions` / `plans` / `artifacts` / `use_cases` / `deployments` / `audits` 的顶层 `scope`；
    - `releases` 的 `scope` 与 **scope 前缀 `version`**（`cli/v1.0.0` → `client/v1.0.0`；默认 scope 保持裸版本 `v1.0.0`）；
    - `revisions` 的顶层 `scope` 与嵌套 `scopes[].scope` 对位；
    - `dependencies` 的源 `scope` 与任意仓库依赖记录中的 `deps[].scope` 目标；
  - 若被改名的 scope 是仓库 `default_scope`，同时更新 `Repo.default_scope` 为新名，release 版本按新默认 scope
    规则重写（保持裸版本）；若新名成为默认 scope 名，release 版本去 scope 前缀；
  - 账本（`GET .../ledger`）等只读视图由上述记录聚合，无需额外同步；
  - 返回 `200` 更新后的 scope。

### 3.3 版本

- `DELETE /repos/{repo}/scopes/{scope}/versions/{version}`：
  - 仓库 / scope / 版本不存在 → `404 not_found`；
  - 存在关联记录 → `409 conflict` 并列出阻碍项：`release`（按 repo + 有效 scope + 裸版本匹配，
    预发布版本按独立记录处理，任意状态均阻断）与 `artifact` / `use-case` / `deployment` / `revision` /
    `audit` / `dependency`（源记录或目标 pin 指向该版本）；
  - 无关联记录 → 级联删除该版本的 `plan`，再删除版本记录，返回 `204`；同 scope 其它版本与其 plan 不受影响。

### 3.4 引用同步与迁移

- 不引入新字段、不迁移存量记录：已有 `repos` / `scopes` / `versions` 直接兼容。
- 改名只重写引用，不修改版本号语义；版本号仍然不带 scope 前缀（`release` 记录的 `version` 键按
  「默认 scope 裸版本 / 非默认 scope 前缀版本」约定重写）。
- 跨集合检查与同步逐个集合写入（非跨集合事务）：若存储异常返回 `500 internal_error`，修复后可重试同一请求。
- 删除为物理删除：被级联的 `versions` / `plans` 不可恢复；有账本或依赖引用时会先被 409 拦住。

## 4. HTTP 接口

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/repos` | 列出仓库（按名称排序） |
| `POST` | `/repos` | 创建仓库：`{name, default_scope?, description?, url?}`（`default_scope` 缺省 `root`） |
| `GET` | `/repos/{repo}` | 查看仓库 |
| `PATCH` | `/repos/{repo}` | 改名仓库：`{name}`（同步各集合 `repo` 引用；新名冲突 409） |
| `DELETE` | `/repos/{repo}` | 删除仓库（存在关联记录 409 并列出阻碍；成功 204） |
| `GET` | `/repos/{repo}/scopes` | 列出仓库的 scope（按名称排序） |
| `POST` | `/repos/{repo}/scopes` | 创建 scope：`{name, dir?, language?, package?, ci_workflow?}`（`drift` 为保留名，400） |
| `GET` | `/repos/{repo}/scopes/{scope}` | 查看 scope |
| `PATCH` | `/repos/{repo}/scopes/{scope}` | 修改 scope 元数据与改名：`{name?, dir?, language?, package?, ci_workflow?}`（按需提供，空串清除；改名同步引用；200 返回更新后的 scope） |
| `DELETE` | `/repos/{repo}/scopes/{scope}` | 删除 scope：级联清理该 scope 的 versions 与 plans；关联记录 409；成功 204 |
| `GET` | `/repos/{repo}/scopes/{scope}/versions` | 列出 scope 的版本（按版本号排序）；支持 `?lifecycle=planned|released|yanked` 过滤 |
| `POST` | `/repos/{repo}/scopes/{scope}/versions` | 创建版本：`{version, lifecycle?}`（如 `v0.12.0`；`lifecycle` 缺省 `planned`） |
| `GET` | `/repos/{repo}/scopes/{scope}/versions/{version}` | 查看版本 |
| `DELETE` | `/repos/{repo}/scopes/{scope}/versions/{version}` | 删除版本：级联删除该版本 plan；关联记录 409；成功 204 |

错误体统一为嵌套形状（`httpx.Nested`）：

```json
{"error":{"code":"conflict","message":"存在关联记录，无法删除仓库 qtcloud-devops：release cli/v0.12.0；scope cli"}}
```

错误码：`invalid_request`（400）、`unauthorized` / `invalid_token`（401，鉴权开启时）、`not_found`（404）、
`conflict`（409，重名 / 关联记录）、`internal_error`（500）。

## 5. 持久化

- 走 `quanttide-core` 的 `storage`，集合名 `repos` / `scopes` / `versions`，
  键为 `<集合>/<id>.json`；默认 `file` 驱动，生产 `oss` 驱动
  （`QDEV_OPS_STORAGE_DRIVER` / `QDEV_OPS_STORAGE_PATH`）。
- 泛型仓储用 `repo.Collection[T]`：`List / Get / Create / Update / Delete`。
- 删除与改名需要的跨集合检查 / 引用同步直接经 `storage` 读写关联集合（`plans` / `releases` /
  `revisions` / `artifacts` / `use_cases` / `deployments` / `dependencies` / `audits`），
  以原始 JSON 对象保留未修改字段（集合名与各实体包 `Collection` 常量一致）。

## 6. 示例

```bash
curl -X POST localhost:8080/repos \
  -H 'Content-Type: application/json' \
  -d '{"name":"qtcloud-devops","default_scope":"root"}'

curl -X POST localhost:8080/repos/qtcloud-devops/scopes \
  -H 'Content-Type: application/json' \
  -d '{"name":"cli","dir":"src/cli","language":"rust","package":"quanttide-devops","ci_workflow":"release-cli"}'

curl -X PATCH localhost:8080/repos/qtcloud-devops/scopes/cli \
  -H 'Content-Type: application/json' \
  -d '{"language":"rust","ci_workflow":"release-cli"}'

curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions \
  -H 'Content-Type: application/json' \
  -d '{"version":"v0.12.0","lifecycle":"planned"}'

curl localhost:8080/repos/qtcloud-devops/scopes/cli/versions
curl 'localhost:8080/repos/qtcloud-devops/scopes/cli/versions?lifecycle=released'

# 改名与删除
curl -X PATCH localhost:8080/repos/qtcloud-devops/scopes/cli \
  -H 'Content-Type: application/json' \
  -d '{"name":"client"}'

curl -X DELETE localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.12.0

curl -X PATCH localhost:8080/repos/qtcloud-devops \
  -H 'Content-Type: application/json' \
  -d '{"name":"qtcloud-devops-next"}'

curl -X DELETE localhost:8080/repos/qtcloud-devops-next
```
