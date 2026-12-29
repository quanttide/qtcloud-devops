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
| Audit | `audits` | `audits/<id>.json` | `repo.Collection[Report]` | `items` |
| Idempotency | `idempotency` | `idempotency/<sha256(key)>.json` | `repo.Collection[Record]`（`Get / Put / Delete`，ID 由幂等键哈希给定） | — |

- `Dependency` 的 `dependents` 反向视图与 `code` 成环检测均扫描 `dependencies` 集合（全量量小，不建二级索引）。
- 账本（ledger）、漂移（drift）、发布合规（release-audits）、scope 状态（scopes）、部署就绪/漂移（deployments）均为只读聚合视图，不新增集合；发布就绪规则唯一实现位于 `internal/readiness`（release / ledger 共用）。

## 2. 路由装配与网关

- 每个服务用 `Routes() []routes.Route` 声明路由表（ApiName / 方法 / 路径 / 查询参数 / Handler），
  `Register(*http.ServeMux)` 由同一路由表驱动（`internal/routes.Register`）；`handler.NewApp` 用
  `server.App.Mount` 挂载各服务并聚合路由表，同时注册 `GET /routes` 导出目录（单一来源，见 `src/provider/docs/routes.md`）。
- 中间件顺序：`CORS` → 写鉴权（`QDEV_OPS_AUTH_ENABLED`）→ 幂等（`internal/idempotency`，写方法带 `Idempotency-Key` 时去重与重放，见 `src/provider/docs/idempotency.md`）→ 路由；
  CORS 白名单放行 `Authorization` / `Content-Type` / `If-Match` / `Idempotency-Key`。
- `scripts/api-gateway/deploy.sh` 运行时从 provider `GET /routes` 读取路由目录生成网关登记项，
  不再手工维护路由清单；`manifests/terraform/outputs.tf` 的 `apigateway_apis` 审计清单由
  `go test ./internal/handler`（`TestRouteCatalogMatchesTerraformOutputs`）校验，不一致会列出差异。
- 新增路由：在对应服务 `Routes()` 加一项 → 更新 `manifests/terraform/outputs.tf` → `go test ./...` →
  部署 provider → 运行 `scripts/api-gateway/deploy.sh`（当前共 63 条网关路由）。
  registry 另提供仓库 / scope / 版本的删除与改名路由（`DELETE` / `PATCH`），改名经 storage 同步各集合的 `repo` / `scope` 引用。

## 3. 校验实现口径

- JSON 请求体上限 1 MiB，解码用 `DisallowUnknownFields`（未知字段 400）；幂等记录也只看 1 MiB 内的请求体（超过则跳过幂等）。
- 名称校验复用 `registry.ValidName`；版本标签校验与预发布 / scope 推导复用 `versiontag`
  （`Validate` / `IsPrerelease` / `ScopeOf` / `Bare` / `ReleaseVersion` / `Compare`，release / registry / view 共用；registry 的版本号不带 scope 前缀）。
- provider 自己读写 `quanttide-core` storage，不调用 CLI；不拉取 git、不调云厂商 API、不做扫描（各实体差异见对应 API 文档）。

## 4. 术语与文档同步

- 术语统一使用 scope，不使用 component；仓库存量命名（`ComponentStatus` / “组件”等，含 `code` → `develop` 改名）逐步移除。
- 字段表变更同步源内文档，如 registry 增加 `Scope.package` 时更新 `src/provider/docs/registry.md` 的字段表与 `PATCH` 说明；契约字段与校验更新 `src/provider/docs/contract.md`；路由表变更更新 `manifests/terraform/outputs.tf` 与 `src/provider/docs/routes.md`。
