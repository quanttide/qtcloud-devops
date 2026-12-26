# 部署登记（deployment）API 设计

> 版本在 deploy 阶段的部署登记，以版本为锚点，由 CI / agent 上报；deploy 只作阶段名，实体名用可数名词 Deployment，不设 Deploy 实体。
> provider 自己读写（`quanttide-core` storage），不调用 CLI；与 Git / GitHub 解绑：不登记 commit，不记录 branch / ref 等版本控制概念。
> 路由直挂，不带 `/api` 前缀。
> 术语统一使用 scope，不使用 component。

## 1. 建模

- Deployment 是一个版本在 deploy 阶段的部署登记：记录该版本被部署到哪些目标、每个目标的环境、生效状态、访问入口与证据引用。
- 与 Plan / Revision / Artifact / UseCase / Release 同为版本锚定记录：唯一键 `(repo, scope, version)`，一个版本至多一份当前 Deployment 登记；版本必须先存在于 registry，Deployment 不创建版本。
- deploy 只作为阶段名，实体名用可数名词 `Deployment`，不设 `Deploy` 实体。
- **与 Release 的分工**：Release 是版本层面「发没发、退没退」的状态机（`staged → published → retired`）；Deployment 是「版本实际部署到了哪里、生效没有」的事实快照。两者独立，不互相驱动状态：可以先部署到 staging（`pending` / `deployed`）再发布；也可以已发布但尚未部署（Deployment 缺位由就绪度视图体现）。
- **可多目标 / 多环境**：同一个版本可以部署到多个目标或环境（如静态站的 `production` 与 `staging`、Web 与 app store、provider 的 FC 与网关）。目标以 `targets` 数组表达，一个目标一条 `DeploymentTarget`；同一 Deployment 内以 `name` 唯一（推荐写法 `<scope>-<environment>`，如 `site-prod`；名字本身只要求唯一，不做格式校验）。
- **多环境**：`environment` 为可选自由文本（如 `production` / `staging`），不做枚举限制，便于跨仓库使用。
- **不定义部署执行器语义**：provider 不生成 workflow、不调 CI、不调云厂商 API、不探测 `endpoint` 可达性、不校验 `evidence` 指向对象是否存在；只持有上报的部署事实。
- **不设状态机**：与 Release 不同，Deployment 是当前快照，`PUT` 即整份覆盖（重试 / 重新部署 / 下线都通过再次 `PUT` 表达）；服务端不校验状态流转。目标状态只做枚举校验，`summary` 只做计数。
- 数据来源：CI / agent 上报（`PUT` 整份登记）；`created_by` / `updated_by` 记录来源。

## 2. 数据结构

### 2.1 Deployment

| 字段 | 类型 | 语义 |
|------|------|------|
| `id` | string (UUID) | 标准字段；由 `repo.Collection.Create` 分配 |
| `repo` | string | 仓库名（registry `repo.name`） |
| `scope` | string | scope 名（registry `scope.name`） |
| `version` | string | registry 版本号，不带 scope 前缀：`vX.Y.Z` 或 `vX.Y.Z-<prerelease>` |
| `prerelease` | bool | 只读；由 `version` 推导，口径同 `registry.IsPrerelease` |
| `targets` | DeploymentTarget[] | 部署目标清单；响应恒为数组（无条目时 `[]`） |
| `summary` | object | 只读计算，见 2.3；仅响应返回，不持久化 |
| `created_by` | string | 可选；首次上报来源（如 `ci` / `agent`，不做枚举限制）；首次创建时取自 `updated_by`，此后不可变 |
| `created_at` | time | 标准字段；首次创建时间，不可变 |
| `updated_by` | string | 可选；最后一次上报来源（`PUT` 时置为请求提供的值，不做枚举限制） |
| `updated_at` | time | 标准字段；最后一次上报时间（`PUT` 时由服务端写 UTC 时间）；任何 `PUT` 都会刷新 |

时间字段只有 `created_at` / `updated_at` 两个标准字段：`PUT` 是整份上报，二者在「每次写入都是上报」的现状下同源同值，另设 `reported_at` 属过度设计（已移除）。来源字段同样沿用标准字段 `created_by` / `updated_by`：`created_by` 记录首次上报者、不可变，`updated_by` 记录最后一次上报者。

### 2.2 DeploymentTarget

| 字段 | 类型 | 必填 | 语义 |
|------|------|------|------|
| `name` | string | 是 | 部署目标名；trim 后非空，同一 Deployment 内唯一；跨次上报用它对应同一目标 |
| `environment` | string | 否 | 环境（如 `production` / `staging`）；不做枚举限制 |
| `kind` | string | 否 | 部署形态（如 `static-site` / `container` / `package` / `docs`）；不做枚举限制 |
| `status` | string | 否 | 部署状态：`pending` / `deployed` / `failed` / `retired`；省略或空字符串按 `pending` 处理 |
| `endpoint` | string | 否 | 部署生效后的访问入口（URL / 地址，如 `https://api.quanttide.com/qtcloud-devops`）；不校验可达性与格式 |
| `artifact` | string | 否 | 部署所用制品引用（Artifact 的 `name` 或 `digest`）；只存引用，不校验指向对象是否存在 |
| `evidence` | string | 否 | 部署结果证据引用（CI run ID、探测请求结果、报告地址等）；不做格式限制 |
| `deployed_at` | time | 否 | 该目标完成部署的时间（RFC3339，UTC，由上报方提供；服务端不校验与当前时钟的关系） |

> `endpoint` 刻意不叫 `url`：`url` 在其它实体里属于被拒绝的版本控制字段，这里用 `endpoint` 明确表示部署生效入口。

条目不带服务端 `id`：跨次上报的对应关系由上报方提供的 `name` 承担。

`deployed_at` 是本设计除 `created_at` / `updated_at` 之外**唯一新增的时间字段**，保留理由：

- 它记录的是**执行方**的事实（该目标何时完成部署），与**上报方**把事实写进账本的时刻（`updated_at`）不是同一件事：CI 秒级上报时接近，人工补录或延迟上报时相差很远；两者数值一旦分离就各有意义。
- 同一版本可以有多个目标（如 prod / staging），各目标部署完成时刻不同，而 `updated_at` 只有一个（整份记录最后一次被写的时刻），无法表达逐目标时间。
- 由上报方提供、按 RFC3339（含可选小数秒）解析后归一化为 UTC 存储；服务端不校验它与 `updated_at` 的先后关系；省略时不出现在响应中。

### 2.3 Summary（只读计算）

```json
{"total": 2, "pending": 0, "deployed": 1, "failed": 1, "retired": 0}
```

- `total` = `len(targets)`；`pending` / `deployed` / `failed` / `retired` 为各状态条目计数；空 `targets` 全为 0。
- 仅出现在响应中；请求体带 `summary` 会被拒绝（未知字段）。

### 2.4 响应示例

```json
{
  "id": "e1f2a3b4-0000-4000-8000-000000000001",
  "repo": "qtcloud-devops",
  "scope": "provider",
  "version": "v0.1.0-alpha.4",
  "prerelease": true,
  "targets": [
    {
      "name": "provider-prod",
      "environment": "production",
      "kind": "container",
      "status": "deployed",
      "endpoint": "https://qtcloudprovider-yqmmfkuehl.cn-hangzhou.fcapp.run",
      "artifact": "sha256:26663681fc31ba3e8887c2262736b37c3095a6827fb70fe0f20a7af7c271c391",
      "evidence": "https://github.com/quanttide/qtcloud-devops/actions/runs/51952670256",
      "deployed_at": "2026-12-26T13:15:00Z"
    },
    {
      "name": "provider-staging",
      "environment": "staging",
      "kind": "container",
      "status": "failed",
      "evidence": "https://github.com/quanttide/qtcloud-devops/actions/runs/51900000000"
    }
  ],
  "summary": {"total": 2, "pending": 0, "deployed": 1, "failed": 1, "retired": 0},
  "created_by": "agent",
  "created_at": "2026-12-26T13:16:00Z",
  "updated_by": "agent",
  "updated_at": "2026-12-26T13:16:00Z"
}
```

## 3. HTTP 接口

路径参数（均取自 registry）：

- `{repo}`：仓库名
- `{scope}`：scope 名
- `{version}`：registry 版本号，不带 scope 前缀（如 `v0.1.0-alpha.4`、`v0.15.0-rc.1`）

| 方法 | 路径 | 成功 | 行为 |
|------|------|------|------|
| `GET` | `/repos/{repo}/scopes/{scope}/deployments` | 200 | 列出该 scope 下所有版本的 Deployment（完整对象数组，按 `version` 升序） |
| `GET` | `/repos/{repo}/scopes/{scope}/versions/{version}/deployment` | 200 | 读取版本 Deployment（含 `targets`、`summary`）；未登记 404 |
| `PUT` | `/repos/{repo}/scopes/{scope}/versions/{version}/deployment` | 200/201 | 上报 / 覆盖登记：不存在创建（201），存在整份替换（200） |
| `DELETE` | `/repos/{repo}/scopes/{scope}/versions/{version}/deployment` | 204 | 删除版本 Deployment（不存在 404） |

语义约定：

版本必须先存在：路由按 `repo → scope → version` 解析 registry，任一不存在返回 404；Deployment 接口不隐式创建版本。

`PUT` 是幂等 upsert：请求体即整份登记（`targets` / `updated_by`），未提供的可选字段按清空处理（整份替换，不做字段级合并）。`id`、`created_at`、`created_by` 保留（`created_by` 在首次创建时取自 `updated_by` 的值，此后不可变）；每次 `PUT` 都由服务端刷新 `updated_at`（UTC 当前时间），并把 `updated_by` 置为请求提供的值（空串即清空）。一个版本只保留一份当前 Deployment，`(repo, scope, version)` 唯一；部署历史不保留，后续若需历史另开集合 / 接口（一次目标的状态变化即一次新的整份 `PUT`）。

条目更新无目标级 PATCH：改某个目标的状态需整份 `PUT`，跨次对应靠 `name`。空登记允许：`PUT` 请求体 `{}` 合法（占位登记，响应中 `targets` 为 `[]`、`summary` 全为 0），后续上报再补齐。`targets` 内 `name` 重复一律 400 `invalid_request`，不隐式去重。

不设状态流转校验：任意合法状态可被 `PUT` 直接写成（含 `failed` → `deployed` 的重试、`deployed` → `retired` 的下线）；服务端不做跨状态机校验，也不跨版本判断「谁该退役」。`status` 为空按 `pending`，其余非法值 400。

不重算、不验证：provider 不校验 `endpoint` 可达性、不校验 `artifact` / `evidence` 指向对象是否存在、不判定部署是否真的成功；`summary` 只做计数。Deployment 不驱动 Plan / Revision / Artifact / UseCase / Release 状态，反向亦然。

不接受版本控制字段：`commits` / `sha` / `branch` / `ref` / `base` / `head` / `url` / `author` 等一律按未知字段 400 拒绝（`endpoint` 为部署入口，不属于版本控制字段）。

错误体统一为嵌套形状（`httpx.Nested`）：

```json
{"error":{"code":"invalid_request","message":"..."}}
```

错误码：

| HTTP | code | 场景 |
|------|------|------|
| 400 | `invalid_request` | 请求体不是合法 JSON / 含未知字段（含 commit 等版本控制字段）；`targets[].name` 为空；`name` 重复；`status` 非法；`deployed_at` 不是合法 RFC3339 时间 |
| 404 | `not_found` | 仓库 / scope / 版本不存在；Deployment 不存在 |
| 500 | `internal_error` | 存储读写失败等 |

## 4. 校验与约定

JSON 请求体上限 1 MiB，`DisallowUnknownFields`（未知字段 400）。请求体只接受 `targets` / `updated_by`，以及 `targets` 条目的 `name` / `environment` / `kind` / `status` / `endpoint` / `artifact` / `evidence` / `deployed_at`；`id`、`repo`、`scope`、`version`、`prerelease`、`summary`、`created_by`、`created_at`、`updated_at` 均为服务端字段，出现在请求中按未知字段拒绝（旧字段名 `reported_by` / `reported_at` 同样按未知字段 400）。

`version` 校验复用 registry 口径（`registry.ValidateVersion`，不带 scope 前缀），`prerelease` 复用 `registry.IsPrerelease`；路径中的 `version` 已由 registry 前置保证存在。

字段 trim：`updated_by` / `targets[].name` / `targets[].environment` / `targets[].kind` / `targets[].status` / `targets[].endpoint` / `targets[].artifact` / `targets[].evidence`；空字符串视为未提供；`name` trim 后为空返回 400。`targets[].name` 在同一 Deployment 内唯一（trim 后比较）。

`targets[].status` 仅接受四个小写枚举值：`pending`（已计划 / 部署中，尚未生效）、`deployed`（已部署生效）、`failed`（部署失败）、`retired`（已下线 / 已撤回）；省略或空字符串按 `pending` 处理，其它值 400。

`targets[].deployed_at` 提供时须为合法 RFC3339 时间（如 `2026-12-26T13:15:00Z`），服务端归一化为 UTC 后存储；非法格式 400；不校验其早于 / 晚于 `updated_at`。其它字段不做格式限制（`endpoint` 不校验 URL 格式、`artifact` / `evidence` 不校验可达性），也不由 provider 校验。

`updated_by` / `created_by` 不做枚举限制；`created_at` / `updated_at` 由服务端生成 UTC。`updated_by` 在首次上报时同时作为 `created_by`，之后 `created_by` 不可变。服务端不拉取 git、不调 CLI、不调云厂商 API、不探测部署目标、不做扫描；不感知任何代码托管平台与部署执行器。

## 5. 持久化与装配

- 走 `quanttide-core` 的 `storage`，集合名 `deployments`，键为 `deployments/<id>.json`。
- 默认沿用 `QDEV_OPS_STORAGE_DRIVER` / `QDEV_OPS_STORAGE_PATH`，不新增配置项。
- 泛型仓储用 `repo.Collection[Deployment]`：`List / Get / Create / Update / Delete`；`targets` 内嵌于 Deployment 一起持久化。
- `summary` 不持久化，响应由包装类型 `DeploymentResponse` 附加（与 UseCase 的 `UseCaseResponse` 一致）。
- 每个 `(repo, scope, version)` 唯一：创建前扫描 `deployments` 集合判重（与 plan / revision / release / registry 的判重方式一致）。
- 对外路由装配走 `server.App.Mount`（`Register(*http.ServeMux)`），在 `handler.NewApp` 中挂载。
- 术语：统一使用 scope，不使用 component。
- 跨版本聚合视图（如按 target / environment 看「线上各目标当前跑的版本」）不在本设计内，留给 `GET /deployments` 就绪度 / 漂移云视图消费这些记录。

## 6. 示例

```bash
# 前置：registry 已登记 repo/scope/version（v0.1.0-alpha.4）

# 上报部署（不存在创建 201，存在替换 200）
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.1.0-alpha.4/deployment \
  -H 'Content-Type: application/json' \
  -d '{
    "targets": [
      {
        "name": "provider-prod",
        "environment": "production",
        "kind": "container",
        "status": "deployed",
        "endpoint": "https://qtcloudprovider-yqmmfkuehl.cn-hangzhou.fcapp.run",
        "artifact": "sha256:26663681fc31ba3e8887c2262736b37c3095a6827fb70fe0f20a7af7c271c391",
        "evidence": "https://github.com/quanttide/qtcloud-devops/actions/runs/51952670256",
        "deployed_at": "2026-12-26T13:15:00Z"
      }
    ],
    "updated_by": "agent"
  }'

# 读取版本 Deployment（含 summary）
curl localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.1.0-alpha.4/deployment

# 查看 scope 下所有版本的 Deployment
curl localhost:8080/repos/qtcloud-devops/scopes/provider/deployments

# 部署中 / 失败 / 下线：再次整份 PUT（同 name 覆盖，status 改值）
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/site/versions/v0.1.0-alpha.1/deployment \
  -H 'Content-Type: application/json' \
  -d '{"targets":[{"name":"site-prod","environment":"production","kind":"static-site","status":"pending"}]}'

# 占位登记（允许空体，后续上报补齐）
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.1.0-rc.1/deployment \
  -H 'Content-Type: application/json' -d '{}'

# 删除版本 Deployment
curl -X DELETE localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.1.0-alpha.4/deployment
```
