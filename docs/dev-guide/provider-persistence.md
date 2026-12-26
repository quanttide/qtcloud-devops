# provider 持久化与装配

面向 provider 维护者：各实体的落盘方式、路由装配、校验实现口径与开发同步约定。API 语义见 [API参考](../api-references/provider/plan.md) 下各实体文档。

## 1. 存储与集合

- 走 `quanttide-core` 的 `storage`，默认沿用 `QDEV_OPS_STORAGE_DRIVER` / `QDEV_OPS_STORAGE_PATH`，不新增配置项。
- 泛型仓储用 `repo.Collection[T]`，方法为 `List / Get / Create / Update / Delete`；内嵌数组随主体一起持久化。
- 每个 `(repo, scope, version)` 唯一：创建前扫描对应集合判重（与 release / registry 的判重方式一致）。
- `progress`（plan）、`summary`（use-case / deployment）为只读计算，不持久化；响应由包装类型附加（`UseCaseResponse` / `DeploymentResponse`），plan 的 `progress` 仅在响应返回。

| 实体 | 集合名 | 键 | 仓储 | 内嵌字段 |
|------|--------|----|------|----------|
| Plan | `plans` | `plans/<id>.json` | `repo.Collection[Plan]`（`List / Get / Create / Update`） | `items` |
| Revision | `revisions` | `revisions/<id>.json` | `repo.Collection[Revision]` | `scopes` |
| Artifact | `artifacts` | `artifacts/<id>.json` | `repo.Collection[Artifact]` | `artifacts` |
| UseCase | `use_cases` | `use_cases/<id>.json` | `repo.Collection[UseCase]` | `cases` |
| Deployment | `deployments` | `deployments/<id>.json` | `repo.Collection[Deployment]` | `targets` |
| Dependency | `dependencies` | `dependencies/<id>.json` | `repo.Collection[Dependency]` | `deps` |

- `Dependency` 的 `dependents` 反向视图与 `code` 成环检测均扫描 `dependencies` 集合（全量量小，不建二级索引）。

## 2. 路由装配与网关

- 对外路由装配走 `server.App.Mount`（`Register(*http.ServeMux)`），在 `handler.NewApp` 中挂载。
- 新增路由后需同步网关与审计清单：`scripts/api-gateway/deploy.sh` 与 `manifests/terraform/outputs.tf` 的 `/qtcloud-devops/*` 路由及 root CHANGELOG 的 API 计数（依赖关系新增 5 条路由后由 41 变为 46）。

## 3. 校验实现口径

- JSON 请求体上限 1 MiB，解码用 `DisallowUnknownFields`（未知字段 400）。
- 名称校验复用 `registry.ValidName`；版本号校验复用 `registry.ValidateVersion`（不带 scope 前缀）；`prerelease` 由 `registry.IsPrerelease` 推导。
- provider 自己读写 `quanttide-core` storage，不调用 CLI；不拉取 git、不调云厂商 API、不做扫描（各实体差异见对应 API 文档）。

## 4. 术语与文档同步

- 术语统一使用 scope，不使用 component；仓库存量命名（`ComponentStatus` / “组件”等，含 `code` → `develop` 改名）逐步移除。
- 字段表变更同步源内文档，如 registry 增加 `Scope.package` 时更新 `src/provider/docs/registry.md` 的字段表与 `PATCH` 说明。
