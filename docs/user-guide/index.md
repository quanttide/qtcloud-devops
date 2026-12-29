# DevOps 流程

量潮 DevOps 云以 provider 为事实正本：每个版本的记录以 `(repo, scope, version)` 锚定。**统一通过 `qtcloud-devops` CLI 接入 provider**：CLI 读取契约、读写版本规划（plan）、把阶段产出上报 provider；CI 与 agent 使用同一套 CLI 命令。Git 仍作为代码产物仓库，版本生命周期的事实由 provider 持有。

provider 的读端点公开；写端点（`POST` / `PUT` / `PATCH` / `DELETE`）需要 qtcloud-auth 登录令牌——先执行 `qtcloud-devops auth login`（或在 CI 设置 `QTCLOUD_DEVOPS_TOKEN`），CLI 会自动附带 `Authorization: Bearer` 令牌，详见 [认证教程](auth.md)。

> provider 基址默认为线上网关 `https://api.quanttide.com/qtcloud-devops`（`/qtcloud-devops/*` 转发到 provider 根路径，不带 `/api` 前缀），可用 `QTCLOUD_DEVOPS_API_BASE_URL` 覆盖；本地联调设为 `http://localhost:8080`（`cd src/provider && go run ./cmd/server`）。

## 接入方式

```bash
# 验证已通过 CLI 连上 provider（读取契约）
export QTCLOUD_DEVOPS_API_BASE_URL=https://api.quanttide.com/qtcloud-devops   # 可选，默认即线上网关
qtcloud-devops contract status

# 登录（写操作需要；读操作公开）
qtcloud-devops auth login
qtcloud-devops auth status

# 查看版本规划
qtcloud-devops plan status --scope cli
```

- `qtcloud-devops` CLI 是接入 provider 的统一入口：CLI 内部调用 provider HTTP API（`GET /contract`、`/repos/...`、`/releases...`），用户与 CI 直接使用 CLI 命令即可。
- `QTCLOUD_DEVOPS_API_BASE_URL` 指向线上网关或本地 provider；`GET` 遇 502 / 503 / 504 与网络错误自动重试，写请求不自动重试（网关 504 超时后 FC 可能已处理完成，重试会重复写入）；需要重试时给写请求带 `Idempotency-Key` 请求头：去重窗口（默认 24h）内同键同请求重放首次响应（响应头 `Idempotent-Replayed: true`，不重复写入），同键不同请求返回 409，5xx 不缓存（见 `src/provider/docs/idempotency.md`）。
- 写操作需要登录：令牌解析优先级 `QTCLOUD_DEVOPS_TOKEN` 环境变量 → 本地凭据文件（0600，与 `qtcloud-auth` CLI 共用）；未登录时写请求被 provider 拒绝（401），CLI 提示先 `auth login`；读请求保持公开。详见 [认证教程](auth.md)。
- provider HTTP 接口的模型与校验见 [Provider API 参考](../api-references/provider/plan.md)（另见 [registry](../api-references/provider/registry.md) / [release](../api-references/provider/release.md) / [views](../api-references/provider/views.md)），用于接口设计与排查。

## 阶段与 provider 实体

| 阶段 | 实体 | 说明 | CLI 接入 |
|------|------|------|----------|
| 认证 | auth | qtcloud-auth 设备授权登录；写端点需 Bearer 令牌，读端点公开 | `qtcloud-devops auth`（login / status / logout；v0.12.0-beta.2 起） |
| 前置 | registry | 登记仓库 → scope → 版本；provider API 支持删除与改名（关联记录 409、scope 级联清理 versions 与 plans），CLI 接入规划于 v0.12.1 | 暂无 CLI 命令（过渡期用 provider API） |
| 规划 | plan | 该版本要交付什么、每条做完没有（只读计算 `progress`；条目可用 `use_case_keys` 关联能力） | `qtcloud-devops plan`（status / show / export / import / init / add / update / done / reopen / remove / clean / delete；v0.12.0-beta.1 起，`export` 自 v0.12.0-beta.6，`import` 自 v0.12.0-beta.7） |
| 开发 | revision | develop 阶段的修订登记与相关 scope 的版本对位 | `qtcloud-devops develop status` 查看开发状态（v0.12.0-beta.1）；revision 上报由 `build` / `test` 阶段自动完成（v0.12.0-beta.4） |
| 构建 | artifact | 构建制品元数据（只存元数据，不存二进制） | `qtcloud-devops build status/clean/audit` 本地视图；artifact 上报由 build 阶段自动完成（v0.12.0-beta.4） |
| 测试 | use-case | 能力清单快照：跨版本稳定 `key`、`group`、`criteria` 与验证结论（只读计算 `summary`；`catalog` 聚合能力全貌） | `qtcloud-devops test status/clean/audit` 本地视图；use-case 上报由 test 阶段自动完成（v0.12.0-beta.4） |
| 发布 | release | 发布记录状态机 `staged → published → yanked` | `qtcloud-devops release publish/status/audit`；发布记录写入与 `--remote` 读 provider 账本、账本正本与发布门禁见 v0.12.0-beta.5 |
| 部署 | deployment | 部署目标、环境与生效状态（只读计算 `summary`） | `qtcloud-devops deploy init/status/audit` 本地部署能力；deployment 记录上报暂无 CLI 接入 |
| 跨仓库 | dependency | 版本依赖的跨仓库 scope（`code` 直接代码库引用 / `api` API 间接引用） | `qtcloud-devops deps report/status/check`（`v0.12.1` 规划）；此前暂无 CLI 接入 |
| 契约 | contract | 跨阶段规则正本：阶段命令与阈值、版本来源、scope 边界与 `ci_workflow`（见 [契约教程](contract.md)） | `qtcloud-devops contract status`（v0.12.0-beta.1 起；配置 `QTCLOUD_DEVOPS_API_BASE_URL` 时走 provider `GET /contract`） |

各记录的字段与校验见 [Provider API 参考](../api-references/provider/plan.md)：
[plan](../api-references/provider/plan.md) / [revision](../api-references/provider/revision.md) /
[artifact](../api-references/provider/artifact.md) / [use-case](../api-references/provider/use-case.md) /
[deployment](../api-references/provider/deployment.md) / [dependency](../api-references/provider/dependency.md)。
registry / release / contract / views 的接口说明见 [Provider API 参考](../api-references/provider/registry.md)（[registry](../api-references/provider/registry.md) / [release](../api-references/provider/release.md) / [views](../api-references/provider/views.md)）。

### provider ↔ CLI 兼容矩阵

CLI `v0.12.0` 依赖的 provider 端点均已就绪（provider `v0.1.0-beta.8` 起，共 63 条路由）：

| CLI 能力 | provider 端点 | 状态 |
|----------|---------------|------|
| 契约读取（`contract status`） | `GET /contract`、`GET /routes` | 就绪 |
| 规划读写（`plan`） | `/repos/{repo}/scopes/{scope}/versions/{version}/plan` 及其条目、`/plan/clean`、`/plan/export`、`/plan/import` 等 | 就绪 |
| 阶段产出入账（`build` / `test` 自动上报） | `PUT .../revision`、`.../artifact`、`.../use-case` | 就绪 |
| 发布账本与门禁（`release publish/status/audit --remote`） | `/releases`、`/releases/{id}/publish`、`/releases/{id}/yank`、`.../release-audits`、`.../ledger` | 就绪 |
| 能力目录与云视图 | `GET .../use-cases/catalog`、`GET /repos/{repo}/scopes/drift`、`GET /scopes`、`GET /deployments` | 就绪 |
| ROADMAP / TODO（`plan export` 语义，DeepSeek 语义转换） | `GET/PUT /repos/{repo}/scopes/{scope}/roadmap`、`GET/PUT .../versions/{version}/todo` | 就绪（需 provider 配置 LLM 密钥；未配置返回 503 `llm_unavailable`） |
| registry 删除 / 改名 | `PATCH/DELETE /repos/{repo}`、`.../scopes/{scope}`、`.../versions/{version}` | provider 就绪，CLI `v0.12.1` 规划消费 |

## 阶段流程

### Step 0：登录（auth）

写操作（plan 写命令、发布记录等）需要 qtcloud-auth 令牌；读操作公开。

```bash
# 设备码登录：展示确认页与短码，浏览器确认后自动换得长期令牌并缓存（0600）
qtcloud-devops auth login

# 查看当前身份与令牌有效期（不打印令牌）
qtcloud-devops auth status

# 退出：在身份云撤销令牌并清除本地凭据
qtcloud-devops auth logout
```

- 令牌解析优先级：`QTCLOUD_DEVOPS_TOKEN` 环境变量 → 本地凭据文件（`~/.config/quanttide/credentials.json`，`QTCLOUD_CREDENTIALS` 可覆盖；与 `qtcloud-auth` CLI 共用）。
- 身份云地址由 `QTCLOUD_AUTH_BASE_URL` 指定（默认线上网关）；`QTCLOUD_DEVOPS_TOKEN` 适合 CI 非交互场景。
- 详见 [认证教程](auth.md) 与 [auth CLI 参考](../api-references/cli/auth.md)。

### Step 1：登记版本（registry）

所有阶段都以已登记版本为前提：先登记 仓库 → scope → 版本。

> CLI 尚未提供 registry 登记命令；过渡期直接调用 provider API 登记（`POST /repos`、`/scopes`、`/versions`，字段与校验见 `src/provider/docs/registry.md`）。后续 CLI 阶段命令以已登记版本为前提。

- 版本号不带 scope 前缀：`vX.Y.Z` 或 `vX.Y.Z-<prerelease>`；`prerelease` 由版本号自动推导。
- 预发布版本（如 `v0.14.0-rc.1`）同样先登记，与正式版走同一套后续命令。
- 版本可带生命周期 `lifecycle`（`planned` / `released` / `yanked`，缺省 `planned`；`GET .../versions?lifecycle=` 过滤）；仓库用 `default_scope` 声明默认 scope（本仓 `root`）。

### Step 2：规划（plan）

用 `qtcloud-devops plan` 写清该版本要交付的条目（`category` 对齐 CHANGELOG 分类）；完成后用 `plan done` 把条目置为完成，进度由服务端计算。`plan status` / `plan show` 是公开读；`init` / `add` / `update` / `done` / `reopen` / `remove` / `clean` / `delete` 为写操作，`plan export` / `plan import`（LLM 导出 / 导入，按次计费）也需登录（见 Step 0）。

```bash
# 为版本创建 plan 并导入初始条目（items.json 为 [{title, category?, done?}] 数组）
qtcloud-devops plan init -v v0.14.0 --scope cli --file items.json

# 查看 scope 下各版本进度、单个版本 plan（含 items 与 progress）
qtcloud-devops plan status --scope cli
qtcloud-devops plan show -v v0.14.0 --scope cli
```

- `--json` 原样输出 provider 的 Plan / Plan[]，便于 CI 与 AI Agent 消费。
- ROADMAP / TODO Markdown 导出与导入：`qtcloud-devops plan export [-v <正式版>]`（v0.12.0-beta.6 起）与 `qtcloud-devops plan import --file <md|-> [-v <正式版>]`（v0.12.0-beta.7 起），对应 `GET` / `PUT` `/repos/{repo}/scopes/{scope}/roadmap` 与 `/repos/{repo}/scopes/{scope}/versions/{version}/todo`（DeepSeek 语义生成 / 解析，需登录，见 [版本规划教程](plan.md)）。
- 详见 [版本规划教程](plan.md) 与 [plan CLI 参考](../api-references/cli/plan.md)。

### Step 3：开发（develop）

用 `qtcloud-devops develop status` 查看仓库开发状态（scope / 配置版本 / 工作区）：

```bash
qtcloud-devops develop status
```

revision 登记（`notes` 说明做到哪，`scopes` 记录相关 scope 的版本对位）：

- v0.12.0-beta.4 起，由 `qtcloud-devops build report` / `test report` 在阶段完成时自动上报 provider（`PUT .../revision`，失败仅告警，不阻断阶段产出）。
- 当前版本（v0.12.0-beta.1）CLI 尚未提供 revision 子命令；过渡期用 provider API（`PUT /repos/{repo}/scopes/{scope}/versions/{version}/revision`），字段与校验见 [代码修订 API 参考](../api-references/provider/revision.md)。

跨仓库依赖另行上报 dependency（`PUT .../dependencies`，`type` 为 `code` / `api`），CLI 接入（`qtcloud-devops deps report`）规划于 v0.12.1；过渡期见 [依赖关系 API 参考](../api-references/provider/dependency.md)。详见 [开发阶段教程](develop.md)。

### Step 4：构建（build）

- 本地视图：`qtcloud-devops build status` / `build clean` / `build audit`（`build audit --summary` 按 scope 聚合 `cargo check` 警告）。
- 上报 artifact 元数据：`qtcloud-devops build report -v <版本> --file artifacts.json`（`name` / `digest` 必填；只存元数据与引用，不存二进制；请求体形状同 `PUT .../artifact`），成功后自动上报阶段完成 revision（失败仅告警）；字段见 [构建制品 API 参考](../api-references/provider/artifact.md)。
- 有 qtcloud-auth 登录令牌时，`build audit` 完成后自动把审计报告上报 provider（`POST /audits`，失败仅告警）；本地命令只负责产出与提交。

### Step 5：测试（test）

- 本地视图：`qtcloud-devops test status` / `test clean` / `test audit`（测试状态、覆盖率与质量审计）。
- 上报 use-case 能力清单快照：`qtcloud-devops test report -v <版本> --file use-cases.json`（请求体形状同 `PUT .../use-case`：`key` 点分命名空间、`group` 分组、`criteria` 判定规则、`status`：`planned` / `passed` / `failed` / `skipped`、`evidence` 证据引用），成功后自动上报阶段完成 revision（失败仅告警）；读取时响应附带只读 `summary`，scope 能力全貌由 `GET .../use-cases/catalog` 按 `key` 跨版本聚合，字段见 [用例 API 参考](../api-references/provider/use-case.md)。
- 有 qtcloud-auth 登录令牌时，`test audit` 完成后自动把审计报告上报 provider（`POST /audits`，失败仅告警）；本地命令只负责产出与提交。

### Step 6：发布（release）

发布记录状态机 `staged → published → yanked`；`version` 带 scope 前缀（如 `cli/v0.14.0`），无前缀的 `v1.0.0` 归仓库 `default_scope`（本仓 `root`）；记录属于仓库 `repo`（缺省 `qtcloud-devops`）。`published`（含直发）需账本四件套齐全（plan 完成 + revision / artifact / use-case 已登记）。

- CLI 侧：`qtcloud-devops release publish` / `release status [--remote]` / `release audit [--scope] [--remote]`，发布事实源由契约 `sources.release.type` 选定，详见 [发布教程](release.md)。
- v0.12.0-beta.5 起 `release publish` 按契约 `sources.release.type` 分流：`release` 时先向 provider 登记 `staged`（`POST /releases`），再由 CI 回写 `published`；`release status` / `release audit` 支持 `--remote` 读 provider 账本。
- v0.12.0-beta.5 起 `release status` / `release audit` 以 provider 账本为正本（`tag` 回退 git tag / GitHub Release），发布门禁接入账本 `readiness`；本地 `release audit` 另含包元数据完整性检查（Rust / Python / Dart），CHANGELOG 版本段缺失时可由 provider revision 账本或 plan 条目按 category 分组生成。
- provider 自身发版：`deploy-provider` 在部署并验证 `/healthz` 后用 `scripts/ci/provider-writeback.sh` 回写本次发布事实（artifact 的 ACR digest、revision、use-case 能力快照与 release 状态）；需 workflow secret `QTCLOUD_DEVOPS_TOKEN`，缺失时跳过并 warning（见 [CI 回写 provider](../dev-guide/ci-writeback.md)）。
- 过渡期如需直接写 provider 发布记录（`POST /releases`、`POST /releases/{id}/publish`、`POST /releases/{id}/yank`），接口说明见 `src/provider/docs/release.md`。

### Step 7：部署（deploy）

- 本地部署能力：`qtcloud-devops deploy init --scope <scope> --domain <域名>` 生成/升级（workflow + terraform）；`deploy status` / `deploy audit` 查看就绪度与配置漂移。
- deployment 记录（版本部署到哪些目标、环境与生效状态：`pending` / `deployed` / `failed` / `retired`）暂无 CLI 上报命令；过渡期用 provider API（`PUT .../deployment`），字段见 [部署登记 API 参考](../api-references/provider/deployment.md)。

### Step 8：维护

```bash
# 规划：查看 scope 下各版本进度；清理已完成条目 / 删除整个版本 plan
qtcloud-devops plan status --scope cli
qtcloud-devops plan clean -v v0.14.0 --scope cli
qtcloud-devops plan delete -v v0.14.0 --scope cli -y

# 契约：读取契约（配置 QTCLOUD_DEVOPS_API_BASE_URL 时从 provider GET /contract 在线读取，
# 失败回退本地缓存 / 自动推断）；在线时同步 registry Scope.package 与本地清单包名
qtcloud-devops contract status
```

以下查询/操作 CLI 尚未提供，过渡期用 provider API：

- 依赖：查谁依赖本 scope（`GET /repos/{repo}/scopes/{scope}/dependents`），见 [依赖关系 API 参考](../api-references/provider/dependency.md)；`qtcloud-devops deps status/check` 规划于 v0.12.1。
- 发布：按 repo / scope / status 过滤查询发布记录（`GET /releases?repo=qtcloud-devops&scope=cli&status=published`），见 `src/provider/docs/release.md`。
- 契约：底层接口 `GET /contract`（CLI 内部即调用该接口；正本在云端 OSS，字段与更新方式见 [契约教程](contract.md)）。

各版本记录的列表接口：`plans` / `revisions` / `artifacts` / `use-cases` / `deployments` / `dependencies`，
均挂在 `/repos/{repo}/scopes/{scope}/` 下，按 `version` 升序返回；单版本资源是对应单数路径（`plan` / `revision` / `artifact` / `use-case` / `deployment`）或 `dependencies`；`use-cases/catalog` 是按 `key` 跨版本聚合的能力全貌读视图（不按版本列出）。

跨实体的账本与云视图：`GET /repos/{repo}/scopes/{scope}/versions/{version}/ledger`（账本 + `readiness`）、`GET /repos/{repo}/scopes/drift`（契约 ↔ registry 漂移）、`POST /audits` + `GET /audits`、`GET /release-audits`、`GET /scopes`、`GET /deployments`（字段与判定规则见 `src/provider/docs/views.md` 与 `audit.md`）。

## 文档

| 文档 | 说明 |
|------|------|
| [认证教程](auth.md) | 用 `qtcloud-devops auth` 登录、查看身份与退出；provider 鉴权语义 |
| [版本规划](plan.md) | 用 `qtcloud-devops plan` 管理版本规划 |
| [开发阶段](develop.md) | 用 `qtcloud-devops develop status` 查看开发状态；revision 登记 |
| [发布教程](release.md) | CLI 侧 tag / GitHub Release / 注册源发布流程 |
| [契约教程](contract.md) | 契约四维结构、获取与更新 |
| [auth CLI 参考](../api-references/cli/auth.md) | auth 命令详解 |
| [plan CLI 参考](../api-references/cli/plan.md) | plan 命令详解 |
| [develop CLI 参考](../api-references/cli/develop.md) | develop status 命令详解 |
| [Provider API 参考](../api-references/provider/plan.md) | provider HTTP 接口模型（plan / revision / artifact / use-case / deployment / dependency / [registry](../api-references/provider/registry.md) / [release](../api-references/provider/release.md) / [views](../api-references/provider/views.md)） |
| [版本发布规范](../dev-guide/version-release.md) | 版本序列、rc 冻结、交付账本与发布收口约定 |
