# CHANGELOG

## [0.1.1] - 2026-12-31

### Fixed

- 列表接口经网关 504：`quanttide-core-toolkit/packages/go` 升至 `v0.1.0-alpha.7`，OSS 集合 `List` 改为固定 16 并发读取对象（顺序保持、首个错误返回），`versions` / `plans` / `revisions` / `artifacts` / `use-cases` / `deployments` / `dependencies` / `release-audits` 等全集合列表处理耗时从约 2.5s 降到网关 ~1s 截断以内

## [0.1.0] - 2026-12-29

### Changed

- `v0.1.0` 正式发布：收口 `v0.1.0-alpha.1` ～ `v0.1.0-rc.1` 的全部变更；破坏性变更与升级指引见 `[0.1.0-rc.1]` 的「破坏性变更清单与迁移指引」（发布记录终态 `retired` → `yanked`、`/releases/{id}/retire` → `/yank`；`published` 需账本四件套齐全；release 状态回写 registry `Version.lifecycle`；registry `Scope` 新增 `ci_workflow`；registry 删除 / 改名接口与引用同步）

## [0.1.0-rc.1] - 2026-12-29

### Changed

- 破坏性变更清单与迁移指引（汇总自 `v0.1.0-beta.3`）：发布记录终态由 `retired` 改为 `yanked`（`POST /releases/{id}/retire` → `/releases/{id}/yank`）；`published`（含创建直发）需账本四件套齐全（plan 全部完成 + revision / artifact / use-case 已登记），不满足 `409 conflict`；release 状态变更回写 registry `Version.lifecycle`（`staged → planned`、`published → released`、`yanked → yanked`）；registry `Scope` 新增 `ci_workflow`；`v0.1.0-beta.8` 新增仓库 / scope / 版本删除与改名接口（`DELETE` / `PATCH`）及各集合引用同步。升级：调用方改用 `/yank` 与 `yanked`；`published` 前先补齐账本；scope 登记补 `ci_workflow`。
- 文档与路由清单对齐：`docs/api-references/provider` 新增 `registry.md` / `release.md` / `views.md` 并纳入文档站 TOC（`docs/myst.yml`）；`docs/user-guide/index.md` 增加 provider ↔ CLI 兼容矩阵与 registry 删除 / 改名说明；`docs/api-references/provider/deployment.md` 的 Release 状态机修正为 `yanked`（deployment target 的 `retired` 合法保留）；`docs/dev-guide/provider-persistence.md` 路由数 55 → 63；`docs/dev-guide/version-release.md` 固化 provider `v0.1.0` 发布前检查项并留档存量校准。
- 契约测试按路由表全量覆盖：`tests/test_route_coverage.py` 以 `GET /routes` 的 63 条路由为清单断言全覆盖（成功路径 + 400 / 404 / 409 / 502 / 503），写路由无令牌断言 401；`tests/test_llm_routes.py` 覆盖 LLM 四路由的鉴权、503 `llm_unavailable`、导出 Markdown / 导入 plan 语义、502 `llm_error`、预发布 TODO 400；`tests/conftest.py` 重构 provider 夹具（清空宿主机 LLM env、假 userinfo auth provider、假 DeepSeek `llm_provider`）。
- 存量数据校准验收：release 记录共 15 条，其中 root scope 的 `v0.1.0` / `v0.2.0` 为 `published` 但 `Version.lifecycle` 仍为 `planned`，已回填 `released`；回填后 15 条 release ↔ `Version.lifecycle` 全部对齐，6 个 scope 的 `ci_workflow` 已回填，`GET /contract` 无 `warnings`，`GET /repos/qtcloud-devops/scopes/drift` 返回 `in_sync: true`。临时回填脚本已删除；provider 尚无 lifecycle 校准 / 回填入口，该缺口记入 `v0.1.1` 规划。

## [0.1.0-beta.8] - 2026-12-29

### Added

- 仓库删除与改名：`DELETE /repos/{repo}`（存在 scope / release / plan / version / revision / artifact / use-case / deployment / audit / dependency 等关联记录时 `409 conflict` 并列出阻碍；成功 `204`）、`PATCH /repos/{repo}` 改名（`{name}`；新名冲突 `409`；同步 scopes / versions / plans / releases / revisions / artifacts / use_cases / deployments / audits / dependencies 的 `repo` 引用，含依赖目标）
- scope 删除与改名：`DELETE /repos/{repo}/scopes/{scope}`（存在 release / artifact / use-case / dependency（源或目标）/ revision / deployment / audit 记录时 `409` 并列出阻碍；成功级联删除该 scope 的 versions 与 plans，`204`）；`PATCH /repos/{repo}/scopes/{scope}` 支持 `name` 改名（格式错误 / 保留名 `drift` `400`、新名冲突 `409`；同步 versions / plans / releases（含 scope 前缀 version 重写）/ revisions（含嵌套 `scopes[].scope`）/ artifacts / use_cases / deployments / audits / dependencies（源与目标）的 `scope` 引用；改名默认 scope 时同步 `Repo.default_scope` 与 release 裸版本映射）
- 版本删除：`DELETE /repos/{repo}/scopes/{scope}/versions/{version}`（存在 release 记录时 `409`，预发布版本按独立记录处理；存在 artifact / use-case / deployment / revision / audit / dependency 记录同样 `409` 并列出阻碍；成功级联删除该版本 plan，`204`）

### Changed

- 路由目录与网关清单：registry 新增 `PATCH /repos/{repo}` 与 3 条 `DELETE`（仓库 / scope / 版本），路由目录 59 → 63，`manifests/terraform/outputs.tf` 同步；`GET /routes` 三方一致测试通过
- 契约测试与单测：`tests/test_registry.py` 覆盖删除与改名成功路径、`401` 写鉴权（新增 auth fixture 与假 userinfo）、`404` / `409`（关联记录、重名）、级联清理与引用同步（含默认 scope 改名与依赖目标）；Go 单测与 handler 鉴权测试同步；`docs/registry.md`、provider README、`src/provider/use-cases.json`（补 `provider.registry-delete-rename`）与 CHANGELOG 记录语义及迁移说明

## [0.1.0-beta.7] - 2026-12-28

### Added

- ROADMAP 读取/导入：`PUT /repos/{repo}/scopes/{scope}/roadmap`（请求 `{"markdown":"..."}`）由 DeepSeek 直接解析 Markdown 语义并转换为我们的 plan 格式（不依赖旧 `quanttide-devops` ROADMAP 解析器）；仅接受已登记正式版本，未知/非正式版本返回 `400 invalid_request` 并列出问题版本；对 Markdown 中出现的版本按版本整体替换 plan 的 `items`（plan 不存在则创建，未出现版本不变），返回更新后的 `PlanResponse[]`（按 version 升序）
- TODO 读取/导入：`PUT /repos/{repo}/scopes/{scope}/versions/{version}/todo`（`{version}` 须为已登记正式版，预发布版本返回 `400`；请求 `{"markdown":"..."}`）解析为该正式版下已登记预发布版本（`v{version}-alpha|beta|rc.N`）的 plan 条目，范围外/未知版本返回 `400`；按版本整体替换 items，返回 `PlanResponse[]`；未解析出任何版本或条目返回 `400 invalid_request`
- 解析结果校验与写入语义：DeepSeek 输出强制 JSON（`response_format: json_object`），非法 JSON / 缺少必填字段（`version` / `items` / `title` / `done`）返回 `502 llm_error`；条目按 plan 口径校验（`title` trim 后非空、`category` 为空或枚举、`done` bool、`use_case_keys` 按同 scope 已登记能力校验），任一条不合法返回 `400 invalid_request` 并标明版本与条目序号且不写入；全部校验通过后才写入，刷新 `updated_at` / 重算 `progress` / `reported_by` 由令牌推导

### Changed

- 路由目录与网关清单：plan 服务新增 `PUT .../roadmap` 与 `PUT .../versions/{version}/todo`（路由目录 57 → 59），`manifests/terraform/outputs.tf` 同步；`PUT` 走写鉴权并支持 `Idempotency-Key` 幂等重放
- 文档与能力快照：`docs/api-references/provider/plan.md`、`docs/user-guide/plan.md`、`docs/user-guide/index.md`、`docs/dev-guide/plan-migration.md`、provider README 与根 `CHANGELOG.md` 同步读取/导入 API 与迁移说明；`src/provider/use-cases.json` 补 `provider.plan-roadmap-todo-import` 能力条目

## [0.1.0-beta.6] - 2026-12-28

### Added

- DeepSeek LLM 接入：新增 `internal/llm` 客户端（OpenAI 兼容 `POST {LLM_BASE_URL}/chat/completions`，Bearer 认证）；配置沿用 `quanttide-agent` 惯例 `LLM_API_KEY`（回退 `DEEPSEEK_API_KEY`）、`LLM_BASE_URL`（默认 `https://api.deepseek.com`）、`LLM_MODEL`（默认 `deepseek-v4-flash`），新增 `QDEV_OPS_LLM_TIMEOUT`（默认 30s）；未配置密钥时启动告警、不阻断服务，调用失败映射 `503 llm_unavailable` / `502 llm_error`；不打印密钥；mock HTTP 单测覆盖超时、非 2xx、空 choices、非法 JSON
- ROADMAP 导出（正式版本计划）：`GET /repos/{repo}/scopes/{scope}/roadmap` 读取 scope 下 `prerelease=false` 且已有 plan 的版本，由 DeepSeek 按我们的 Markdown 格式生成（`# ROADMAP`、`## [版本]`、`### Added/Changed/Fixed/Removed/Deprecated/Security`、`- [ ]`/`- [x]` 条目，版本按语义化版本降序）；无正式版本 plan 时返回 `200` 空文档且不调用 LLM；响应 `text/markdown; charset=utf-8`，`?format=json` 返回 `{"markdown":"..."}`
- TODO 导出（某正式版下的预发布版本计划）：`GET /repos/{repo}/scopes/{scope}/versions/{version}/todo` 以已登记正式版 `{version}` 为基准，聚合其下已有 plan 的预发布版本（`v{version}-alpha|beta|rc.N`，按语义化版本升序）生成 TODO Markdown；`{version}` 为预发布版本返回 `400 invalid_request`、不存在 `404 not_found`；无预发布 plan 时返回 `200` 空文档且不调用 LLM
- LLM 端点鉴权与错误约定：`roadmap` / `todo` 端点（含导出 GET）要求 Bearer 登录令牌（未登录 `401 unauthorized`、无效 `401 invalid_token`），避免匿名消耗 DeepSeek 配额，其余读端点保持公开；错误体沿用嵌套形状（参数/预发布版本 `400 invalid_request`、repo/scope/version/plan 不存在 `404 not_found`、LLM 未配置 `503 llm_unavailable`、LLM 失败或输出非法 `502 llm_error`）；`internal/auth` 新增 `RequireAuth` / `EnsureAuth` 复用校验逻辑

### Changed

- 路由目录与网关清单：plan 服务新增 `GET .../roadmap` 与 `GET .../versions/{version}/todo`（路由目录 55 → 57），`manifests/terraform/outputs.tf` 同步；`deploy-provider.yml` 与 Terraform FC 环境变量注入 `LLM_API_KEY` / `LLM_BASE_URL` / `LLM_MODEL`（GitHub secret，缺失时为空、启动告警、部署不阻断）
- 文档与能力快照：`docs/api-references/provider/plan.md`、`docs/user-guide/plan.md`、`docs/user-guide/index.md`、provider README 与根 `CHANGELOG.md` 同步 ROADMAP/TODO 导出与 DeepSeek 配置；`src/provider/use-cases.json` 补 `provider.plan-roadmap-todo-export` 能力条目

## [0.1.0-beta.5] - 2026-12-28

### Added

- 写端点幂等支持：`POST` / `PUT` / `PATCH` / `DELETE` 带 `Idempotency-Key` 头时按幂等键去重与重放（去重窗口 `QDEV_OPS_IDEMPOTENCY_TTL` 默认 24h；同键同请求重放首次响应并带 `Idempotent-Replayed: true`、不重复执行，同键不同请求 409 conflict，5xx 不缓存；记录存 `idempotency` 集合，ID 为幂等键 SHA-256）；中间件顺序 CORS → 写鉴权 → 幂等，CORS 白名单放行该头，`scripts/api-gateway/deploy.sh` 透传 `Idempotency-Key` 头；设计文档 `docs/idempotency.md`，包测试 + handler 端到端测试
- `deploy-provider` CI 回写 provider：新增 `scripts/ci/provider-writeback.sh`，部署并验证 `/healthz` 后上报 artifact（ACR 镜像 digest）、revision（`CHANGELOG.md` 版本段）、use-case（`use-cases.json` 能力快照，缺 `evidence` 补 CI 运行地址）与 release 状态（确保 `staged` 记录并 `publish`，账本未就绪 409 只 warning）；workflow 输出镜像 digest 供回写，`QTCLOUD_DEVOPS_TOKEN` 缺失时跳过并 warning；文档 `docs/dev-guide/ci-writeback.md`

### Changed

- 文档：provider README、持久化说明、用户指南索引与根 `CHANGELOG.md` 同步幂等键与 CI 回写

## [0.1.0-beta.4] - 2026-12-28

### Added

- 用例全貌云视图 `GET /repos/{repo}/scopes/{scope}/use-cases/catalog`：按 `key` 聚合跨版本能力（`group`、顺序、最新状态与证据、覆盖版本、`missing_versions` 缺口）；同 `key` 跨版本 `title` / `group` / `criteria` 不一致时返回 `warnings`；路由目录 54 → 55，`manifests/terraform/outputs.tf` 与路由一致性测试同步
- `PlanItem` 增加可选 `use_case_keys[]`（引用同 scope 已登记的用例能力 `key`，创建 / 修改时校验存在，去重保序），plan 读写、响应、文档与单测同步

### Changed

- 用例（use case）精确化：`key` 定为跨版本稳定能力标识（点分命名空间，如 `auth.login`，provider 校验格式）；条目新增可选 `group`（旅程分组）与 `criteria`（`given` / `when` / `then`，至少一条 `then`）；`cases` 数组顺序即优先级并落库保留；每版本 UseCase 记录 scope 能力清单快照（非增量，缺项 = 该版本未验证；旧记录缺字段兼容读取）
- 文档：`docs/api-references/provider/use-case.md` / `plan.md`、provider README、用户指南、持久化说明同步

## [0.1.0-beta.3] - 2026-12-27

### Added

- 版本账本聚合视图 `GET /repos/{repo}/scopes/{scope}/versions/{version}/ledger`：一次返回 plan / revision / artifact / use-case / release 与只读 `readiness`；`readiness` 只看四件套（plan 完成 + revision / artifact / use-case 已登记），release 只作状态返回
- contract ↔ registry 漂移检测 `GET /repos/{repo}/scopes/drift`：registry `Scope` 新增 `ci_workflow`（POST / PATCH / GET 全链路），只比对 `dir` / `language` / `ci_workflow`，返回 `missing` / `extra` / `mismatched`；`drift` 为保留 scope 名（创建 400）
- 审计报告上报与聚合：`POST /audits` / `GET /audits`（`kind`：`test` / `build`；`passed` 省略按 items 聚合；集合 `audits`）；发布合规审计云视图 `GET /release-audits`（四件套 + audit_test + audit_build + release_status 七项检查）
- 云视图：`GET /scopes`（scope 状态：版本 lifecycle 计数 / 最新版本 / 最新发布记录）、`GET /deployments`（部署就绪 `ready` + 漂移 `drift.expected_version`）
- `Release` 增加 `reported_by`（发布者 / 最后写入身份，鉴权开启由令牌身份推导）；`POST /releases` 支持 `scope?`（无前缀版本补前缀，与版本号前缀冲突 400）；`GET /releases` 为发布记录正本
- `versiontag` 新增 `Bare` / `ReleaseVersion` / `Compare`；plan / revision / artifact / usecase / deployment 导出查询方法供聚合视图复用

### Changed

- release 状态机终态由 `retired` 改为 `yanked`（`POST /releases/{id}/yank`）；`published` 需账本四件套齐全（创建直发与 `/publish` 两条入口校验，失败 409 列明缺项）；状态变更回写 registry `Version.lifecycle`（staged→planned、published→released、yanked→yanked）
- 路由目录 47 → 54：新增 ledger / drift / audits / release-audits / scopes / deployments，`/releases/{id}/retire` 改名 `/releases/{id}/yank`；`manifests/terraform/outputs.tf` 同步
- 文档：provider docs（`release.md` / `registry.md` / `routes.md` / 新增 `views.md` / `audit.md`）、provider README、持久化说明、用户指南与 CLI release 文档同步

### Removed

- `Release.Status` 的 `retired` 终态与 `POST /releases/{id}/retire`

## [0.1.0-beta.2] - 2026-12-27

### Added

- registry 版本增加 `lifecycle`（`planned` / `released` / `yanked`，缺省 `planned`，存量按 `planned` 读取）；`POST .../versions` 支持 `lifecycle?`，`GET .../versions?lifecycle=` 过滤（未知取值 400）
- `Repo` 增加 `default_scope`（本仓为 `root`，缺省与存量按 `root` 读取）：`POST /repos` 支持 `default_scope?`；无 scope 前缀版本在 release 记录中的 `scope` 取自仓库 `default_scope`，取消 `root` 硬编码
- `Release` 增加 `repo` 字段（多仓支持，默认 `qtcloud-devops`，存量记录按 `qtcloud-devops` 读取）；`POST /releases` 支持 `repo?`（仓库须已登记，否则 404）、`GET /releases?repo=` 过滤，同版本号按 `(repo, version)` 判重
- 契约扩展：`Contract.Sources` 增加 `release.type`（`tag` / `release`）、`StageRelease` 增加 `trigger.status`（`staged` / `published`），scope 级 `release` 沿用浅覆盖
- 契约解析校验与 warnings：`sources.release.type` / `release.trigger.status` 枚举非法返回 502 `contract_unavailable`；YAML 未知键以点分路径经 `GET /contract` 的 `warnings` 返回，不再静默丢弃
- 路由目录单一来源：各服务 `Routes()` 声明路由表并由 `internal/routes` 统一挂载 / 聚合，新增 `GET /routes` 导出（含网关路径与查询参数）；`scripts/api-gateway/deploy.sh` 从 `GET /routes` 生成网关登记项，`manifests/terraform/outputs.tf` 审计清单由测试校验（网关路由 46 → 47）

### Changed

- 版本标签校验与 scope 推导抽到 `internal/versiontag`（release / registry 共用；`ScopeOf` 按仓库 `default_scope` 推导）
- 文档：`src/provider/docs/{registry,release,contract,routes,auth}.md`、provider README、用户指南（契约 / 流程）、网关与 Terraform 说明同步

## [0.1.0-beta.1] - 2026-12-27

### Added

- 写端点鉴权：`QDEV_OPS_AUTH_ENABLED` / `QDEV_OPS_AUTH_ISSUER` / `QDEV_OPS_AUTH_TIMEOUT` / `QDEV_OPS_AUTH_CACHE_TTL`；`POST` / `PUT` / `PATCH` / `DELETE` 须携带 qtcloud-auth Bearer 令牌（过渡期经 `{issuer}/userinfo` 校验，成功身份按令牌哈希缓存），读端点与 `/healthz`、`/contract` 保持公开，鉴权未启用时启动告警
- 鉴权错误体规范化：缺少令牌 401 `unauthorized`、无效/过期/已撤销令牌 401 `invalid_token`、无权限 403 `forbidden`、认证服务不可用 503 `auth_unavailable`（嵌套错误体与 `WWW-Authenticate`）
- 写操作来源身份推导：写请求注入身份后 `reported_by` 由令牌身份（`preferred_username` → `username` → `name` → `sub`）推导；plan 自身记录最后写入者 `reported_by`（创建 / 条目变更 / clean 刷新），artifact / revision / use-case 的 `reported_by` 忽略请求体自声明值
- 文档 `src/provider/docs/auth.md`；Terraform 生产环境开启写鉴权（`QDEV_OPS_AUTH_ENABLED=true`）

## [0.1.0-alpha.7] - 2026-12-26

### Fixed

- registry `Scope.package` 唯一性按 `language` 收窄：同一 `language` 下 `package` 唯一（冲突 409），不同语言允许同名（如 `quanttide-core-toolkit` 的 npm / crates / PyPI 包都叫 `quanttide-core`）；新增 scope 与 `PATCH` 均按 scope 的 `language` 判重

## [0.1.0-alpha.6] - 2026-12-26

### Added

- 跨仓库 scope 依赖登记（dependency）API：`/repos/{repo}/scopes/{scope}/dependencies`、`/repos/{repo}/scopes/{scope}/versions/{version}/dependencies`（`GET / PUT / DELETE`，`PUT` 幂等整份上报）与 `/repos/{repo}/scopes/{scope}/dependents`（反向查询）——版本锂定的依赖登记，`deps[]` 为 `{repo, scope, type, version?}`，`type` 必填（`code` 直接代码库引用 / `api` API 间接引用）；校验目标 scope / 版本已登记、去重、自依赖与 `code` 边成环（`api` 边允许成环）；来源字段沿用 `created_by` / `created_at` / `updated_by` / `updated_at`；设计文档 `docs/api-references/provider/dependency.md`
- registry `Scope` 增加可选 `package` 字段（对外包标识：Go module path / npm 包名 / crate 名 / pub 包名 / PyPI 发行名）：`POST /repos/{repo}/scopes` 与 `PATCH /repos/{repo}/scopes/{scope}` 支持，全账本唯一（冲突 409），空串清除

### Changed

- 网关路由与 `manifests/terraform/outputs.tf` 审计清单补登记 5 条 dependency 路由（41 → 46）

## [0.1.0-alpha.5] - 2026-12-26

### Added

- 部署登记（deployment）API：`/repos/{repo}/scopes/{scope}/deployments`、`/repos/{repo}/scopes/{scope}/versions/{version}/deployment`（`GET / PUT / DELETE`，`PUT` 幂等整份上报）——版本锚定的 deploy 阶段登记：`targets[]` 多目标/环境（`name` / `environment` / `kind` / `status`（`pending` / `deployed` / `failed` / `retired`）/ `endpoint` / `artifact` / `evidence` / `deployed_at`），`summary` 只读计数；来源字段沿用 `created_by` / `created_at` / `updated_by` / `updated_at`，不另设 `reported_at`；设计文档 `docs/api-references/provider/deployment.md`

## [0.1.0-alpha.4] - 2026-12-26

### Added

- registry 支持更新 scope 元数据：`PATCH /repos/{repo}/scopes/{scope}`（`{dir?, language?}` 按需提供、空串清除；`name` / `repo` 等未知字段 400；200 返回更新后的 scope）——补正此前只能创建不能修正 `dir` / `language` 的缺口

## [0.1.0-alpha.3] - 2026-12-26

### Changed

- 根 scope 名统一为 `root`（仓库默认 scope）：无 scope 前缀的版本（如 `v1.0.0`）在发布记录中的 `scope` 由 `(root)` 改为 `root`；注册表登记根 scope 名为 `root`、`dir` 为 `.`、`language` 为 `python`

## [0.1.0-alpha.2] - 2026-12-26

### Changed

- 概念与 API 由 test case 更名为 use case：实体 `UseCase`，路由改为 `/repos/{repo}/scopes/{scope}/use-cases` 与 `/repos/{repo}/scopes/{scope}/versions/{version}/use-case`，storage 集合改为 `use_cases`；原 `test_cases` 集合与 `/test-cases`、`/test-case` 路由移除
- API 设计文档改为 `docs/api-references/provider/use-case.md`

## [0.1.0-alpha.1] - 2026-12-26

### Added

- provider 服务骨架：`GET /healthz`、CORS、优雅启停；HTTP 骨架（路由 / 响应封装 / 配置 / 存储）来自 `quanttide-core-toolkit`
- 仓库 / scope / 版本注册表 API：`/repos`、`/repos/{repo}/scopes`、`/repos/{repo}/scopes/{scope}/versions`（storage 集合 `repos` / `scopes` / `versions`）
- 版本规划（plan）API：`/repos/{repo}/scopes/{scope}/plans`、`/repos/{repo}/scopes/{scope}/versions/{version}/plan`，含条目增改删与 `clean`（storage 集合 `plans`；`progress` 只读计算）
- 代码修订（revision）API：`/repos/{repo}/scopes/{scope}/revisions`、`/repos/{repo}/scopes/{scope}/versions/{version}/revision`（`GET / PUT / DELETE`，`PUT` 幂等上报/覆盖；storage 集合 `revisions`；不登记 commit）
- 构建制品（artifact）API：`/repos/{repo}/scopes/{scope}/artifacts`、`/repos/{repo}/scopes/{scope}/versions/{version}/artifact`（`GET / PUT / DELETE`；storage 集合 `artifacts`；只存元数据，不存二进制）
- 测试用例（test case）API：`/repos/{repo}/scopes/{scope}/test-cases`、`/repos/{repo}/scopes/{scope}/versions/{version}/test-case`（`GET / PUT / DELETE`；storage 集合 `test_cases`；`summary` 只读计算）
- 发布记录（release）API：`/releases`、`/releases/{id}`、`/releases/{id}/publish`、`/releases/{id}/retire`（状态机 `staged → published → retired`；storage 集合 `releases`）
- 契约下发：`GET /contract`（OSS 桶 `qtcloud-devops-provider` 的 `contract.yaml`；解析失败 502）
- API 设计文档：`docs/api-references/provider/{plan,revision,artifact,test-case}.md`；产品定位 `docs/intro/index.md`

### Changed

- provider 与 Git / GitHub 解绑：不登记 commit / branch / ref，云视图数据由 CLI / CI / agent 上报；所有版本锚定实体唯一键 `(repo, scope, version)` 且版本须先存在于 registry
- 术语统一使用 scope，不使用 component
- 部署走 ACR 镜像 + FC custom-container：`provider/**` tag 触发 Actions 构建镜像推送 `quanttide/qtcloud-devops-provider`，terraform apply FC 函数 / HTTP 触发器并回读 `/healthz`；数据落 OSS 桶 `qtcloud-devops-provider`，代码不进数据桶

### Removed

- `GET /scan` 与 `internal/scan`（含 `QDEV_OPS_ROOT` / `QDEV_OPS_CLI_BIN`），provider 不再调用 CLI
