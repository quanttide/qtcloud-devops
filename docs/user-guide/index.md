# DevOps 流程

量潮 DevOps 云以 provider 为事实正本：每个版本的记录以 `(repo, scope, version)` 锚定，由 CLI、CI 与 agent 把事实上报到 provider。Git 仍作为代码产物仓库，版本生命周期的事实由 provider 持有。

> 本地示例为 `http://localhost:8080`（`cd src/provider && go run ./cmd/server`）；线上网关为 `https://api.quanttide.com/qtcloud-devops`（`/qtcloud-devops/*` 转发到 provider 根路径，不带 `/api` 前缀）。

## 阶段与 provider 实体

| 阶段 | 实体 | 说明 |
|------|------|------|
| 前置 | registry | 登记仓库 → scope → 版本；后续接口都以已登记版本为前提 |
| 规划 | plan | 该版本要交付什么、每条做完没有（只读计算 `progress`） |
| 开发 | revision | develop 阶段的修订登记与相关 scope 的版本对位 |
| 构建 | artifact | 构建制品元数据（只存元数据，不存二进制） |
| 测试 | use-case | 验收用例、验证结论与证据引用（只读计算 `summary`） |
| 发布 | release | 发布记录状态机 `staged → published → retired` |
| 部署 | deployment | 部署目标、环境与生效状态（只读计算 `summary`） |
| 跨仓库 | dependency | 版本依赖的跨仓库 scope（`code` 直接代码库引用 / `api` API 间接引用） |
| 契约 | contract | 跨阶段规则正本：阶段命令与阈值、版本来源、scope 边界与 `ci_workflow`（见 [契约教程](contract.md)） |

各记录的字段与校验见 [Provider API 参考](../api-references/provider/plan.md)：
[plan](../api-references/provider/plan.md) / [revision](../api-references/provider/revision.md) /
[artifact](../api-references/provider/artifact.md) / [use-case](../api-references/provider/use-case.md) /
[deployment](../api-references/provider/deployment.md) / [dependency](../api-references/provider/dependency.md)。
registry / release / contract 的接口说明见 `src/provider/docs/`（`registry.md` / `release.md` / `contract.md`）。

## 阶段流程

### Step 1：登记版本（registry）

所有阶段都以已登记版本为前提：先登记 仓库 → scope → 版本。

```bash
curl -X POST localhost:8080/repos \
  -H 'Content-Type: application/json' \
  -d '{"name":"qtcloud-devops"}'

curl -X POST localhost:8080/repos/qtcloud-devops/scopes \
  -H 'Content-Type: application/json' \
  -d '{"name":"cli","dir":"src/cli","language":"rust","package":"qtcloud-devops-cli"}'

curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions \
  -H 'Content-Type: application/json' \
  -d '{"version":"v0.14.0"}'
```

- 版本号不带 scope 前缀：`vX.Y.Z` 或 `vX.Y.Z-<prerelease>`；`prerelease` 由版本号自动推导。
- 预发布版本（如 `v0.14.0-rc.1`）同样先登记，与正式版走同一套后续接口。

### Step 2：规划（plan）

用 plan 写清该版本要交付的条目（`category` 对齐 CHANGELOG 分类）；完成后把条目 `done` 置为 `true`，进度由服务端计算。

```bash
# 为版本创建 plan
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"title":"contract 消费对齐云端","category":"changed"}]}'

# 查看 plan（含 items 与 progress）
curl localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan
```

详见 [版本规划教程](plan.md)。

### Step 3：开发（develop）

在 scope 内开发并确保测试通过；完成后上报 revision（`notes` 说明做到哪，`scopes` 记录相关 scope 的版本对位）。

```bash
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/revision \
  -H 'Content-Type: application/json' \
  -d '{
    "notes": "完成 plan / revision API 对接",
    "scopes": [{"scope": "provider", "version": "v0.1.0"}],
    "reported_by": "cli"
  }'
```

跨仓库依赖另行上报 dependency：`PUT /repos/{repo}/scopes/{scope}/versions/{version}/dependencies`（`type` 为 `code` / `api`）。详见 [开发阶段教程](develop.md)。

### Step 4：构建（build）

CI 构建后上报 artifact 元数据（`name` / `digest` 必填；只存元数据与引用，不存二进制）。

```bash
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/artifact \
  -H 'Content-Type: application/json' \
  -d '{
    "artifacts": [
      {
        "name": "qtcloud-devops-cli-linux-amd64",
        "kind": "binary",
        "digest": "sha256:<digest>",
        "size": 20971520
      }
    ],
    "reported_by": "ci"
  }'
```

字段见 [构建制品 API](../api-references/provider/artifact.md)。

### Step 5：测试（test）

CI / agent 上报 use-case 用例与验证结论（`status`：`planned` / `passed` / `failed` / `skipped`），`evidence` 记证据引用。

```bash
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/use-case \
  -H 'Content-Type: application/json' \
  -d '{
    "cases": [
      {"key": "plan-api", "title": "版本规划接口对齐", "status": "passed", "evidence": "ci-run-123"}
    ],
    "reported_by": "ci"
  }'
```

读取时响应附带只读 `summary`（`total` / `planned` / `passed` / `failed` / `skipped`）。字段见 [用例 API](../api-references/provider/use-case.md)。

### Step 6：发布（release）

发布记录状态机 `staged → published → retired`；`version` 带 scope 前缀（如 `cli/v0.14.0`），无前缀的 `v1.0.0` 归默认 scope `root`。

```bash
# 预发布：创建记录（默认 staged）
curl -X POST localhost:8080/releases \
  -H 'Content-Type: application/json' -d '{"version":"cli/v0.14.0-rc.1"}'

# 验证通过：staged → published（正式版也可创建时直接 status=published）
curl -X POST localhost:8080/releases/<id>/publish

# 退役：published → retired（终态，不可逆）
curl -X POST localhost:8080/releases/<id>/retire
```

CLI 侧的 tag / GitHub Release / 注册源发布流程见 [发布教程](release.md)。

### Step 7：部署（deploy）

CI / agent 上报版本部署到哪些目标、环境与生效状态（`pending` / `deployed` / `failed` / `retired`），`deployed_at` 记各目标完成部署的时间。

```bash
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/deployment \
  -H 'Content-Type: application/json' \
  -d '{
    "targets": [
      {
        "name": "cli-prod",
        "environment": "production",
        "kind": "package",
        "status": "deployed",
        "deployed_at": "2026-12-26T13:15:00Z"
      }
    ],
    "updated_by": "ci"
  }'
```

字段见 [部署登记 API](../api-references/provider/deployment.md)。

### Step 8：维护

```bash
# 规划：查看 scope 下各版本进度；清理已完成条目（plan 本身保留）
curl localhost:8080/repos/qtcloud-devops/scopes/cli/plans
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan/clean

# 依赖：查谁依赖本 scope（跨 repo 全量扫描）
curl localhost:8080/repos/qtcloud-devops/scopes/cli/dependents

# 发布：按 scope / status 过滤查询
curl 'localhost:8080/releases?scope=cli&status=published'

# 契约：下发契约 JSON（正本在云端 OSS；不存在 404，读取/解析失败 502）
curl localhost:8080/contract
```

契约的字段与更新方式见 [契约教程](contract.md)。

各版本记录的列表接口：`plans` / `revisions` / `artifacts` / `use-cases` / `deployments` / `dependencies`，
均挂在 `/repos/{repo}/scopes/{scope}/` 下，按 `version` 升序返回；单版本资源是对应单数路径（`plan` / `revision` / `artifact` / `use-case` / `deployment`）或 `dependencies`。

## 文档

| 文档 | 说明 |
|------|------|
| [版本规划](plan.md) | 用 provider plan API 管理版本规划 |
| [开发阶段](develop.md) | 用 provider revision API 登记 develop 阶段的修订 |
| [发布教程](release.md) | CLI 侧 tag / GitHub Release / 注册源发布流程 |
| [契约教程](contract.md) | 契约四维结构、获取与更新 |
| [Provider API 参考](../api-references/provider/plan.md) | plan / revision / artifact / use-case / deployment / dependency |
