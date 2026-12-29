# provider

qtcloud-devops 的服务端（provider）：按 `quanttide-core-toolkit` 的 provider 规范骨架，
用 HTTP 暴露并持久化**仓库/scope/版本注册表（registry）**、**版本规划（plan）**、**代码修订（revision）**、**构建制品（artifact）**、**用例（use case）**、**发布记录（release）**、**审计报告（audit）**，提供**版本账本与云视图（views）**，下发**契约（contract）**与**路由目录（routes）**。

## 定位

数据面服务：仓库/scope/版本注册表、版本规划、代码修订、构建制品、用例、发布记录与审计报告由 provider 自己持有（`quanttide-core` 的
`storage` 持久化，`repos` / `scopes` / `versions` / `plans` / `revisions` / `artifacts` / `use_cases` / `releases` / `deployments` / `audits` 集合）；契约正本在云端 OSS（`qtcloud-devops-provider` 桶的 `contract.yaml`），
由 provider 读取并解析下发，**不调用 CLI**。账本（ledger）/ 漂移（drift）/ 发布合规（release-audits）/ scope 状态（scopes）/ 部署就绪与漂移（deployments）都是基于已有记录的只读视图。HTTP 骨架（路由、健康检查、优雅启停、CORS、响应封装、
环境变量读取）来自 `github.com/quanttide/quanttide-core-toolkit/packages/go`：

- `server.App` —— `Mount` / `Healthz` / `Run`（优雅启停、超时）
- `httpx` —— `WriteJSON` / `WriteError` / `CORS`
- `config` —— 环境变量读取
- `storage` —— 持久层（默认 `file` 驱动；`oss` 驱动按需引入）

> provider 全部能力不调用 CLI：发布记录、修订登记、构建制品、用例与契约均由 provider 自身持有/下发。

```
studio Web 端 ──HTTP──▶ provider（/repos 注册表、/…/plan 版本规划、/…/revision 代码修订、/…/artifact 构建制品、/…/use-case 用例、/releases 发布记录、/audits 审计报告、/scopes 与 /deployments 云视图、/contract 契约）
```

## 运行

```bash
cd src/provider
go run ./cmd/server
# 环境变量：
#   QDEV_OPS_ADDR              监听地址（默认 :8080）
#   QDEV_OPS_STORAGE_DRIVER    持久化驱动（默认 file；oss 给生产）
#   QDEV_OPS_STORAGE_PATH       数据目录（默认 data；记录落在 <path>/<集合>/<id>.json；oss 时为桶名）
#   QDEV_OPS_CONTRACT_KEY      契约对象键（默认 contract.yaml）
#   QTCLOUD_OSS_ENDPOINT       OSS 接入点（默认 oss-cn-hangzhou.aliyuncs.com）
#   QTCLOUD_OSS_ACCESS_KEY_ID / QTCLOUD_OSS_ACCESS_KEY_SECRET  OSS 凭证（oss 驱动必填）
#   QDEV_OPS_ALLOWED_ORIGINS   浏览器跨源白名单（逗号分隔）；为空时放行任意来源
#   QDEV_OPS_AUTH_ENABLED      写端点鉴权开关（默认 false；开启后 POST/PUT/PATCH/DELETE 须带 Bearer 令牌）
#   QDEV_OPS_AUTH_ISSUER       身份云基址（默认 https://api.quanttide.com/qtcloud-auth；校验走 {issuer}/userinfo）
#   QDEV_OPS_AUTH_TIMEOUT      令牌校验请求超时（默认 10s）
#   QDEV_OPS_AUTH_CACHE_TTL    校验成功结果缓存时长（默认 5m；<=0 关闭）
#   QDEV_OPS_IDEMPOTENCY_TTL   写端点幂等键去重窗口（默认 24h；<=0 关闭幂等）
#   LLM_API_KEY / DEEPSEEK_API_KEY  DeepSeek API Key（ROADMAP/TODO Markdown 接口；未配置时启动告警、接口 503）
#   LLM_BASE_URL               DeepSeek API 基址（默认 https://api.deepseek.com）
#   LLM_MODEL                  DeepSeek 模型（默认 deepseek-v4-flash）
#   QDEV_OPS_LLM_TIMEOUT       单次 LLM 调用超时（默认 30s）
```

生产走 OSS 驱动：

```bash
QDEV_OPS_STORAGE_DRIVER=oss QDEV_OPS_STORAGE_PATH=qtcloud-devops-provider \
QTCLOUD_OSS_ACCESS_KEY_ID=... QTCLOUD_OSS_ACCESS_KEY_SECRET=... \
go run ./cmd/server
```

## 部署（FC 容器）

生产由 `.github/workflows/deploy-provider.yml` 在 `provider/**` tag 时发布：
`go vet/test` 与版本/CHANGELOG 对齐校验 → Docker 多阶段构建（`Dockerfile`）→ 镜像推 ACR
（`quanttide/qtcloud-devops-provider`，不可变 tag `<版本>-<短 commit>`）→
`terraform apply`（`manifests/terraform/provider.tf`，FC 3.0 `custom-container` + HTTP 触发器）→
回读 `/healthz` → CI 回写 provider（`scripts/ci/provider-writeback.sh`：artifact digest / revision /
use-case 能力快照 / release published，需 workflow secret `QTCLOUD_DEVOPS_TOKEN`，缺失时跳过并 warning）。
前置：ACR 仓库由主账号创建（PUBLIC，FC 免凭证直拉）；
数据桶 `qtcloud-devops-provider` 只存运行时数据（契约 / 发布记录 / 注册表），代码走 ACR 不进桶。

FC 环境变量：`QDEV_OPS_ADDR=:8080`、`QDEV_OPS_STORAGE_DRIVER=oss`、
`QDEV_OPS_STORAGE_PATH=qtcloud-devops-provider`、`QDEV_OPS_AUTH_ENABLED=true`、
`QDEV_OPS_AUTH_ISSUER=https://api.quanttide.com/qtcloud-auth`、`QTCLOUD_OSS_*`（凭证由 workflow secrets 经 `TF_VAR_*` 注入）、
`LLM_API_KEY` / `LLM_BASE_URL` / `LLM_MODEL`（DeepSeek 配置，由 `deploy-provider` secrets `LLM_API_KEY`（缺失回退 `DEEPSEEK_API_KEY`）/ `LLM_BASE_URL` / `LLM_MODEL` 经 `TF_VAR_*` 注入；缺失时启动告警、ROADMAP/TODO 端点返回 503）。
已发布 tag 可用 `workflow_dispatch` 指定 `tag` 重新部署（如新配置 LLM secret 后注入 FC 环境变量，不产生新版本）。

写端点鉴权（Bearer 令牌、错误体、身份推导）详见 `docs/auth.md`；CI 回写流程与能力快照约定见
[../../docs/dev-guide/ci-writeback.md](../../docs/dev-guide/ci-writeback.md)。

## API

线上统一入口是系统级 API 网关 `https://api.quanttide.com/qtcloud-devops`
（`/qtcloud-devops/*` 转发到 provider 根路径；路由目录来自 provider `GET /routes`（单一来源），
`scripts/api-gateway/deploy.sh` 动态读取后登记并发布到 `RELEASE`；FC HTTP 触发器只是直连入口，不对外依赖）。

路径直挂，**不带 `/api` 前缀**（生态约定，对齐各 provider）。

写方法（`POST` / `PUT` / `PATCH` / `DELETE`）可带 `Idempotency-Key` 请求头做幂等去重：去重窗口（默认 24h）内同键同请求
重放首次响应（带 `Idempotent-Replayed: true`、不重复执行），同键不同请求返回 409 conflict，5xx 不缓存；
读方法不参与。详见 [docs/idempotency.md](docs/idempotency.md)（网关脚本已透传该头）。

| 端点 | 说明 |
|------|------|
| `GET /healthz` | 健康检查（`{"status":"ok","version":"..."}`） |
| `GET /routes` | 导出路由目录（`name` / `method` / `path` / `gateway_path` / `query?`）；聚合各服务路由表，是网关与审计清单的单一来源 |
| `GET /repos` | 列出仓库（按名称排序） |
| `POST /repos` | 创建仓库：`{name, default_scope?, description?, url?}`（`default_scope` 缺省 `root`） |
| `GET /repos/{repo}` | 查看仓库 |
| `PATCH /repos/{repo}` | 改名仓库：`{name}`；冲突 409；同步各集合 `repo` 引用（含依赖目标） |
| `DELETE /repos/{repo}` | 删除仓库：存在 scope / release 等关联记录时 409 并列出阻碍；成功 204 |
| `GET /repos/{repo}/scopes` | 列出仓库的 scope（按名称排序） |
| `POST /repos/{repo}/scopes` | 创建 scope：`{name, dir?, language?, package?, ci_workflow?}`（`drift` 为保留名，400） |
| `GET /repos/{repo}/scopes/{scope}` | 查看 scope |
| `PATCH /repos/{repo}/scopes/{scope}` | 修改 scope 元数据与改名：`{name?, dir?, language?, package?, ci_workflow?}`（空串清除；改名同步 versions / plans / releases / 账本证据 / 依赖 / 审计的 scope 引用，默认 scope 同步 Repo.default_scope） |
| `DELETE /repos/{repo}/scopes/{scope}` | 删除 scope：级联清理该 scope 的 versions 与 plans；存在 release / artifact / use-case / dependency / revision / deployment / audit 记录时 409；成功 204 |
| `GET /repos/{repo}/scopes/drift` | contract ↔ registry 漂移检测：比对 `dir` / `language` / `ci_workflow`，返回 `missing` / `extra` / `mismatched` |
| `GET /repos/{repo}/scopes/{scope}/versions` | 列出 scope 的版本（按版本号排序）；支持 `?lifecycle=planned|released|yanked` 过滤 |
| `POST /repos/{repo}/scopes/{scope}/versions` | 创建版本：`{version, lifecycle?}`（如 `v0.12.0`；`lifecycle` 缺省 `planned`） |
| `GET /repos/{repo}/scopes/{scope}/versions/{version}` | 查看版本 |
| `DELETE /repos/{repo}/scopes/{scope}/versions/{version}` | 删除版本：级联删除该版本 plan；存在 release / 账本证据 / 依赖记录时 409；成功 204 |
| `GET /repos/{repo}/scopes/{scope}/versions/{version}/ledger` | 版本账本聚合：plan / revision / artifact / use-case / release + 只读 `readiness` |
| `GET /repos/{repo}/scopes/{scope}/plans` | 列出 scope 下所有版本的规划（按版本号排序） |
| `GET /repos/{repo}/scopes/{scope}/versions/{version}/plan` | 读取版本规划（含 `items`、`progress`）；未创建 404 |
| `POST /repos/{repo}/scopes/{scope}/versions/{version}/plan` | 创建版本规划：`{items?: ItemInput[]}`；已存在 409 |
| `DELETE /repos/{repo}/scopes/{scope}/versions/{version}/plan` | 删除版本规划（含条目）；204 |
| `POST /repos/{repo}/scopes/{scope}/versions/{version}/plan/items` | 新增条目：`{title, category?, use_case_keys?, done?}` |
| `PATCH /repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}` | 修改条目：`{title?, category?, use_case_keys?, done?}` |
| `DELETE /repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}` | 删除条目 |
| `POST /repos/{repo}/scopes/{scope}/versions/{version}/plan/clean` | 清理所有 `done=true` 的条目 |
| `GET /repos/{repo}/scopes/{scope}/roadmap` | 导出 ROADMAP Markdown（scope 下正式版本计划集合，DeepSeek 生成；需登录；`?format=json` 返回 `{"markdown":"..."}`） |
| `PUT /repos/{repo}/scopes/{scope}/roadmap` | 读取 ROADMAP Markdown：`{markdown}`，DeepSeek 语义解析并导入正式版本计划，返回更新后的 `PlanResponse[]` |
| `GET /repos/{repo}/scopes/{scope}/versions/{version}/todo` | 导出 TODO Markdown（某正式版下预发布版本计划集合，DeepSeek 生成；需登录；`?format=json`） |
| `PUT /repos/{repo}/scopes/{scope}/versions/{version}/todo` | 读取 TODO Markdown：`{markdown}`，DeepSeek 解析并导入该正式版下预发布版本计划，返回更新后的 `PlanResponse[]` |
| `GET /repos/{repo}/scopes/{scope}/revisions` | 列出 scope 下所有版本的 Revision（按版本号排序） |
| `GET /repos/{repo}/scopes/{scope}/versions/{version}/revision` | 读取版本 Revision；未登记 404 |
| `PUT /repos/{repo}/scopes/{scope}/versions/{version}/revision` | 上报/覆盖登记：`{notes?, scopes?, reported_by?}`（幂等 upsert） |
| `DELETE /repos/{repo}/scopes/{scope}/versions/{version}/revision` | 删除版本 Revision；204 |
| `GET /repos/{repo}/scopes/{scope}/artifacts` | 列出 scope 下所有版本的 Artifact（按版本号排序） |
| `GET /repos/{repo}/scopes/{scope}/versions/{version}/artifact` | 读取版本 Artifact；未登记 404 |
| `PUT /repos/{repo}/scopes/{scope}/versions/{version}/artifact` | 上报/覆盖登记：`{artifacts?, reported_by?}`（幂等 upsert） |
| `DELETE /repos/{repo}/scopes/{scope}/versions/{version}/artifact` | 删除版本 Artifact；204 |
| `GET /repos/{repo}/scopes/{scope}/use-cases` | 列出 scope 下所有版本的 UseCase（按版本号排序） |
| `GET /repos/{repo}/scopes/{scope}/use-cases/catalog` | 跨版本能力全貌：按 `key` 聚合（最新状态与证据、覆盖版本、`missing_versions` 缺口、`warnings`） |
| `GET /repos/{repo}/scopes/{scope}/versions/{version}/use-case` | 读取版本 UseCase（含 `cases`、`summary`）；未登记 404 |
| `PUT /repos/{repo}/scopes/{scope}/versions/{version}/use-case` | 上报/覆盖登记：`{cases?, reported_by?}`（幂等 upsert） |
| `DELETE /repos/{repo}/scopes/{scope}/versions/{version}/use-case` | 删除版本 UseCase；204 |
| `GET /repos/{repo}/scopes/{scope}/deployments` | 列出 scope 下所有版本的 Deployment（按版本号排序） |
| `GET /repos/{repo}/scopes/{scope}/versions/{version}/deployment` | 读取版本 Deployment（含 `targets`、`summary`）；未登记 404 |
| `PUT /repos/{repo}/scopes/{scope}/versions/{version}/deployment` | 上报/覆盖登记：`{targets?, updated_by?}`（幂等 upsert） |
| `DELETE /repos/{repo}/scopes/{scope}/versions/{version}/deployment` | 删除版本 Deployment；204 |
| `GET /repos/{repo}/scopes/{scope}/dependencies` | 列出 scope 下所有版本的 Dependency（按版本号排序） |
| `GET /repos/{repo}/scopes/{scope}/versions/{version}/dependencies` | 读取版本依赖登记（含 `deps`）；未登记 404 |
| `PUT /repos/{repo}/scopes/{scope}/versions/{version}/dependencies` | 上报/覆盖登记：`{deps?: [{repo, scope, type, version?}], updated_by?}`（幂等 upsert） |
| `DELETE /repos/{repo}/scopes/{scope}/versions/{version}/dependencies` | 删除版本依赖登记；204 |
| `GET /repos/{repo}/scopes/{scope}/dependents` | 反向查询：谁依赖本 scope（跨 repo 全量扫描） |
| `GET /releases` | 列出发布记录（发布记录正本）；可选 `?repo=qtcloud-devops&scope=cli&status=published` 过滤 |
| `POST /releases` | 记录一条发布：`{repo?, scope?, version, notes?, status?, reported_by?}`；`repo` 缺省 `qtcloud-devops`（须已登记）；`status` 省略为 `staged`，直发 `published` 需账本四件套齐全 |
| `GET /releases/{id}` | 单条发布记录 |
| `POST /releases/{id}/publish` | 流转 `staged → published`（需账本四件套齐全，否则 409 列出缺项） |
| `POST /releases/{id}/yank` | 流转 `published → yanked`（状态回写 registry `lifecycle`） |
| `GET /audits` | 审计报告聚合：`{total, passed, failed, reports}`；支持 `?repo=&scope=&version=&kind=` 过滤 |
| `POST /audits` | 上报一条审计报告：`{repo?, scope, version?, kind, passed?, items?, reported_by?}`（`kind`：`test` / `build`） |
| `GET /release-audits` | 发布合规审计云视图：逐条 release 输出检查项（四件套 + test/build 审计 + 发布状态）与 `passed` |
| `GET /scopes` | scope 状态云视图（?repo=）：版本 lifecycle 计数、最新版本、最新发布记录 |
| `GET /deployments` | deploy 就绪度/漂移云视图（?repo=&scope=）：Deployment 响应 + `ready` + `drift` |
| `GET /contract` | 下发契约 JSON（YAML 的 `scopes` 映射转为带 `name` 的有序数组；未知 YAML 键以 `warnings` 返回）；不存在 404，读取/解析失败或枚举非法 502 |

注册表结构与校验见 [docs/registry.md](docs/registry.md)；发布记录结构与状态机见
[docs/release.md](docs/release.md)；版本规划数据模型与接口见
[../../docs/api-references/provider/plan.md](../../docs/api-references/provider/plan.md)；代码修订（revision）设计见
[../../docs/api-references/provider/revision.md](../../docs/api-references/provider/revision.md)；构建制品（artifact）设计见
[../../docs/api-references/provider/artifact.md](../../docs/api-references/provider/artifact.md)；用例（use case）设计见
[../../docs/api-references/provider/use-case.md](../../docs/api-references/provider/use-case.md)；部署（deployment）设计见
[../../docs/api-references/provider/deployment.md](../../docs/api-references/provider/deployment.md)；依赖（dependency）设计见
[../../docs/api-references/provider/dependency.md](../../docs/api-references/provider/dependency.md)；契约来源、扩展字段与校验见 [docs/contract.md](docs/contract.md)；路由目录单一来源与网关生成见 [docs/routes.md](docs/routes.md)；写端点幂等键见 [docs/idempotency.md](docs/idempotency.md)；账本 / 漂移 / 云视图见 [docs/views.md](docs/views.md)；审计报告与发布合规审计见 [docs/audit.md](docs/audit.md)。

## 目录

```
src/provider/
├── Dockerfile             多阶段构建（FC 容器镜像）
├── cmd/server/main.go       装配：读配置 → 建存储 → NewApp → Run
└── internal/
    ├── config/config.go     环境变量（core config）
    ├── version/version.go   版本常量
    ├── handler/router.go    NewApp：server.App + CORS + /healthz + 各资源路由
    ├── idempotency/         写端点幂等键去重（Idempotency-Key 中间件 + tests）
    ├── registry/            仓库 / scope / 版本注册表（model / service / tests）
    ├── plan/                版本规划（model / service / tests）
    ├── revision/            代码修订登记（model / service / tests）
    ├── artifact/            构建制品登记（model / service / tests）
    ├── usecase/             用例登记（model / service / tests）
    ├── release/             发布记录（model / service / tests）
    ├── deployment/          部署登记（model / service / tests）
    ├── dependency/          跨仓库 scope 依赖登记（model / service / tests）
    ├── readiness/           发布就绪判定（账本四件套，release / ledger 共用）
    ├── ledger/              版本账本聚合视图（只读）
    ├── drift/               contract ↔ registry 漂移检测视图（只读）
    ├── audit/               审计报告 + 发布合规审计云视图
    ├── view/                scope 状态与 deploy 就绪度/漂移云视图（只读）
    ├── contract/            契约下发（model / service / tests）
    ├── routes/              路由目录单一来源（Routes() 声明（同源挂载）与 GET /routes 导出）
    └── versiontag/          版本标签校验、比较与 scope 推导（release / registry / view 共用）
```

## 测试

```bash
go vet ./...
go test ./...
```
