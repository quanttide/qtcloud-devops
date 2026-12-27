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
  创建 scope 时按 `400 invalid_request` 拒绝。
- 仓库名全局唯一；scope 在同一 `repo` 下唯一；版本在同一 `(repo, scope)` 下唯一。
- 版本的 `lifecycle` 缺省为 `planned`，非法枚举值返回 `400 invalid_request`；
  `GET .../versions?lifecycle=planned|released|yanked` 过滤，未知取值返回 `400`。
- `package` 在同一 `language` 下唯一（已登记在同一 `language` 的其它 scope 上 → 409 `conflict`）；
  不同语言允许同名（如 npm / crates / PyPI 的 `quanttide-core`）；不做格式限制（仅 trim）。
- 同一版本号可存在于不同 scope（如 `cli/v0.12.0` 与 `provider/v0.12.0`）。
- 父资源不存在时（仓库/scope）返回 404，不创建子资源。
- scope 的 `name` / `repo` 不可改；`dir` / `language` / `package` / `ci_workflow` 可经 `PATCH` 按需更新（空串清除），
  `name` / `repo` 等出现在 `PATCH` 请求体按未知字段 400。

## 3. HTTP 接口

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/repos` | 列出仓库（按名称排序） |
| `POST` | `/repos` | 创建仓库：`{name, default_scope?, description?, url?}`（`default_scope` 缺省 `root`） |
| `GET` | `/repos/{repo}` | 查看仓库 |
| `GET` | `/repos/{repo}/scopes` | 列出仓库的 scope（按名称排序） |
| `POST` | `/repos/{repo}/scopes` | 创建 scope：`{name, dir?, language?, package?, ci_workflow?}` |
| `GET` | `/repos/{repo}/scopes/{scope}` | 查看 scope |
| `PATCH` | `/repos/{repo}/scopes/{scope}` | 修改 scope 元数据：`{dir?, language?, package?, ci_workflow?}`（按需提供，空串清除；200 返回更新后的 scope） |
| `GET` | `/repos/{repo}/scopes/{scope}/versions` | 列出 scope 的版本（按版本号排序）；支持 `?lifecycle=planned|released|yanked` 过滤 |
| `POST` | `/repos/{repo}/scopes/{scope}/versions` | 创建版本：`{version, lifecycle?}`（如 `v0.12.0`；`lifecycle` 缺省 `planned`） |
| `GET` | `/repos/{repo}/scopes/{scope}/versions/{version}` | 查看版本 |

错误体统一为嵌套形状（`httpx.Nested`）：

```json
{"error":{"code":"conflict","message":"版本 qtcloud-devops/cli/v0.12.0 已存在（id: ...）"}}
```

错误码：`invalid_request`（400）、`not_found`（404）、`conflict`（409）、`internal_error`（500）。

## 4. 持久化

- 走 `quanttide-core` 的 `storage`，集合名 `repos` / `scopes` / `versions`，
  键为 `<集合>/<id>.json`；默认 `file` 驱动，生产 `oss` 驱动
  （`QDEV_OPS_STORAGE_DRIVER` / `QDEV_OPS_STORAGE_PATH`）。
- 泛型仓储用 `repo.Collection[T]`：`List / Get / Create / Update`。

## 5. 示例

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
```
