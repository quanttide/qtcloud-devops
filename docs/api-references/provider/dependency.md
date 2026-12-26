# 依赖关系（dependency）API 设计

> 跨仓库的 scope 依赖登记：一个 scope 的某个版本依赖哪些 scope（及对位版本），由 CLI / CI 上报。
> 版本锚定，与 plan / revision / artifact / use-case / release / deployment 同构。
> 只登记账本内（registry 已登记的 repo + scope）的量潮 scope 之间的依赖；三方依赖不入账本。
> provider 自己读写（`quanttide-core` storage），不解析依赖清单、不调用 CLI；路由直挂，**不带 `/api` 前缀**。
> 术语统一使用 scope，不使用 component。

## 1. 建模

- **Dependency = 一个版本的依赖登记**：记录源 scope 的该版本依赖哪些目标 scope（及对位版本）。
- 唯一键 `(repo, scope, version)`，一个版本至多一份当前登记；版本必须先存在于 registry，Dependency 不创建版本。
- **版本锚定，而非 scope 级静态边**：依赖关系实际按版本 pin（`go.mod` / `package.json` / `Cargo.toml`），
  版本锚定才能回答「该版本 pin 的是哪个版本」「谁还落后」「发版就绪」；与现有版本锚定实体口径一致。
- **区分两种依赖类型**（`DependencyRef.type`，必填）：
  - `code` — 直接代码库引用：依赖目标包版本（清单 / lock 里 pin 的版本，如 Go module / npm 精确版本）；
  - `api` — API 间接引用：不通过代码包版本对位，而是通过 HTTP / API 契约对位目标 scope 的版本
    （调用方适配 / 要求的目标版本，不在任何清单里，由调用方或 agent 显式上报）。
  - 两类同表存储、同一实体与接口，消费侧按 `type` 过滤；不能混为一类：`version` 语义、事实来源、
    影响与门禁、成环规则都不同（见下）。
- **目标版本可省略**：提供了就按 registry 版本校验；省略表示「只声明关系、不 pin」（如未来的契约级依赖）。
  provider 不解析 semver 范围 / 约束表达式：`code` 由 CLI 解析清单与 lockfile 给出已解析版本
  （Go module / npm 为精确版本，Cargo 由 `Cargo.lock` 或 pin 解析），解析不出时省略 `version`；
  `api` 由调用方上报其对位 / 验证过的目标版本。
- **允许同仓跨 scope**（如 `quanttide-auth-toolkit/react` → `quanttide-auth-toolkit/typescript`、
  `qtcloud-auth/lite` → `qtcloud-auth/provider`）；**禁止自依赖**（源 `repo+scope` 与任一同目标
  `repo+scope` 相同 → 400）。
- **只登记账本内的量潮 scope**：目标 `repo` + `scope` 必须在 registry 存在（先登记 repo/scope，再建立依赖）；
  目标 `version` 提供时须已在目标 scope 的 registry 登记；三方依赖（aliyun sdk、gopkg 等）与非量潮包不入账本。
- **与其它实体的边界**：
  - 不是 `revision.scopes`（那是同一发布批次里各 scope 的版本对位，语义不同）；
  - 不在 `contract`（`contract` 是单仓单对象，跨仓关系需要全局实体）；
  - 不驱动 Release 状态机 / Plan；就绪度、漂移、升级清单、兼容矩阵由消费方（CLI / Web）读
    `dependencies` / `dependents` + registry 计算，provider 不重算。
- **环检测只针对 `type=code` 的边**：代码依赖环（构建 / 发布环）不允许，写入时拒绝；
  `type=api` 的边允许成环（服务互调是合法形态），不参与环检测。
- **来源字段沿用标准字段**：`created_by` / `created_at` / `updated_by` / `updated_at`（同 deployment），
  不用 `reported_by` / `reported_at`。
- **与 registry `Scope.package` 配套**（见第 6 节）：把「包名 → `(repo, scope)`」放进 registry，
  CLI 才能把清单里的包名还原成 `code` 依赖目标。
- 数据来源：CLI / CI 上报（`PUT` 整份登记）。

## 2. 数据结构

### 2.1 Dependency

| 字段 | 类型 | 语义 |
|------|------|------|
| `id` | string (UUID) | 标准字段；由 `repo.Collection.Create` 分配 |
| `repo` | string | 源仓库名（registry `repo.name`） |
| `scope` | string | 源 scope 名（registry `scope.name`） |
| `version` | string | registry 版本号，不带 scope 前缀：`vX.Y.Z` 或 `vX.Y.Z-<prerelease>` |
| `prerelease` | bool | 只读；由 `version` 推导，口径同 `registry.IsPrerelease` |
| `deps` | DependencyRef[] | 依赖目标清单；响应恒为数组（无条目时 `[]`） |
| `created_by` | string | 可选；首次上报来源（如 `ci` / `agent`，不做枚举限制）；首次创建时取自 `updated_by`，此后不可变 |
| `created_at` | time | 标准字段；首次创建时间，不可变 |
| `updated_by` | string | 可选；最后一次上报来源（`PUT` 时置为请求提供的值，不做枚举限制） |
| `updated_at` | time | 标准字段；最后一次上报时间（`PUT` 时由服务端写 UTC 时间）；任何 `PUT` 都会刷新 |

时间字段只有 `created_at` / `updated_at` 两个标准字段（不设 `reported_at`）；来源字段沿用标准字段
`created_by` / `updated_by`，口径同 deployment。

### 2.2 DependencyRef

| 字段 | 类型 | 必填 | 语义 |
|------|------|------|------|
| `repo` | string | 是 | 目标仓库名（registry `repo.name`） |
| `scope` | string | 是 | 目标 scope 名（registry `scope.name`） |
| `version` | string | 否 | 目标 scope 的 registry 版本号，不带 scope 前缀；`code` 为包版本 pin、`api` 为契约 / 对位版本；省略 = 只声明关系、不 pin |
| `type` | string | 是 | 依赖类型：`code`（直接代码库引用）/ `api`（API 间接引用）；必填，缺失或其它值 400 |

- 同一 Dependency 内按 `(repo, scope, type)` 唯一（同一目标允许同时有 `code` 与 `api` 两条边；要换版本
  直接改这一条）；重复 400。
- 条目不带服务端 `id`：跨次上报的对应关系由 `(repo, scope, type)` 承担。

### 2.3 响应示例

```json
{
  "id": "b2c3d4e5-0000-4000-8000-000000000001",
  "repo": "qtcloud-auth",
  "scope": "lite",
  "version": "v0.1.3",
  "prerelease": false,
  "deps": [
    {"repo": "quanttide-auth-toolkit", "scope": "typescript", "version": "v0.1.2", "type": "code"},
    {"repo": "quanttide-auth-toolkit", "scope": "react", "version": "v0.1.2", "type": "code"}
  ],
  "created_by": "ci",
  "created_at": "2026-12-27T08:00:00Z",
  "updated_by": "ci",
  "updated_at": "2026-12-27T08:00:00Z"
}
```

### 2.4 Dependent（`dependents` 反向视图条目）

| 字段 | 类型 | 语义 |
|------|------|------|
| `repo` | string | 依赖方仓库名（源记录） |
| `scope` | string | 依赖方 scope 名（源记录） |
| `version` | string | 依赖方版本号（源记录） |
| `type` | string | 依赖类型：`code` / `api` |
| `target_version` | string | 该源记录里 pin 的目标版本；未 pin 时省略 |

## 3. HTTP 接口

路径参数（均取自 registry）：

- `{repo}`：仓库名
- `{scope}`：scope 名
- `{version}`：registry 版本号，不带 scope 前缀（如 `v0.1.3`、`v0.2.0-rc.1`）

版本级路径用复数 `/dependencies`：一份记录本身就是一份依赖清单（与 `/plan`、`/deployment` 的单数不同）。

| 方法 | 路径 | 成功 | 行为 |
|------|------|------|------|
| `GET` | `/repos/{repo}/scopes/{scope}/dependencies` | 200 | 列出该 scope 下所有版本的依赖登记（完整对象数组，按 `version` 升序） |
| `GET` | `/repos/{repo}/scopes/{scope}/versions/{version}/dependencies` | 200 | 读取版本依赖登记；未登记 404 |
| `PUT` | `/repos/{repo}/scopes/{scope}/versions/{version}/dependencies` | 200/201 | 上报 / 覆盖登记：不存在创建（201），存在整份替换（200） |
| `DELETE` | `/repos/{repo}/scopes/{scope}/versions/{version}/dependencies` | 204 | 删除版本依赖登记（不存在 404） |
| `GET` | `/repos/{repo}/scopes/{scope}/dependents` | 200 | 反向查询：跨 repo 全量扫描，谁依赖本 scope（`Dependent` 数组） |

语义约定：

- **版本必须先存在**：路由按 `repo → scope → version` 解析 registry，任一不存在返回 404；Dependency 接口不隐式创建版本。
- **`PUT` 是幂等 upsert**：请求体即整份登记（`deps` / `updated_by`），未提供的可选字段按清空处理
  （整份替换，不做字段级合并）。`id`、`created_at`、`created_by` 保留（`created_by` 在首次创建时取自
  `updated_by` 的值，此后不可变）；每次 `PUT` 都由服务端刷新 `updated_at`（UTC 当前时间），并把 `updated_by`
  置为请求提供的值（空串即清空）。一个版本只保留一份当前登记，`(repo, scope, version)` 唯一；
  不保留依赖历史。
- **空登记允许**：`PUT` 请求体 `{}` 合法（占位登记，响应中 `deps` 为 `[]`），后续上报再补齐。
- **无条目级 PATCH**：改某个目标需整份 `PUT`，跨次对应靠 `(repo, scope, type)`。
- **不重算、不验证**：provider 不解析依赖清单、不校验目标版本是否已发布 / 是否最新 / 是否可达、
  不读仓库清单、不调 CLI；只做登记与引用完整性校验（目标 scope / 版本存在、去重、自依赖、
  `type` 合法、`code` 边不成环）。
- **`dependents`**：目标仓库 / scope 按 registry 解析（不存在 404）；扫描全部 `dependencies` 记录，
  返回 `deps` 中含该 `(repo, scope)` 的边（同一源记录同一目标的不同 `type` 各一行）；按
  `repo` / `scope` / `version` / `type` 升序。只看到已登记记录；未上报的依赖不出现。不按
  `target_version` 过滤（客户端自行筛选）。
- **不接受版本控制字段**：`commit` / `sha` / `branch` / `ref` / `head` / `url` / `author` 等一律按未知字段 400 拒绝。

错误体统一为嵌套形状（`httpx.Nested`）：

```json
{"error":{"code":"invalid_request","message":"依赖成环: qtcloud-auth/lite → qtcloud-auth/provider → qtcloud-auth/lite"}}
```

错误码：

| HTTP | code | 场景 |
|------|------|------|
| 400 | `invalid_request` | 请求体不是合法 JSON / 含未知字段（含 commit 等版本控制字段）；目标 `repo` / `scope` 名非法；`type` 缺失或非法；目标重复（`(repo, scope, type)`）；自依赖；`version` 格式错；目标 repo/scope 未登记为 scope；目标版本未在目标 scope 的 registry 登记；`type=code` 的依赖成环 |
| 404 | `not_found` | 仓库 / scope / 版本不存在；Dependency 不存在；`dependents` 的仓库 / scope 不存在 |
| 500 | `internal_error` | 存储读写失败等 |

## 4. 校验与约定

- JSON 请求体上限 1 MiB，`DisallowUnknownFields`（未知字段 400）。请求体只接受 `deps`（条目的 `repo` /
  `scope` / `version` / `type`）与 `updated_by`；`id`、`repo`、`scope`、`version`、`prerelease`、
  `created_by`、`created_at`、`updated_at` 均为服务端字段，出现在请求中按未知字段拒绝（旧字段名
  `reported_by` / `reported_at` 同样按未知字段 400）。
- 字段 trim：`updated_by` / `deps[].repo` / `deps[].scope` / `deps[].version` / `deps[].type`；
  空字符串视为未提供。
- `deps[].repo` / `deps[].scope` 复用 `registry.ValidName` 校验；`deps[].version` 复用
  `registry.ValidateVersion`（不带 scope 前缀）。
- **`type` 必填**，仅接受两个小写枚举值 `code` / `api`：缺失、空串或其它值一律 400 `invalid_request`
  （不做默认，避免漏报者静默错类）。
- **目标必须已登记**：`deps[].repo` + `deps[].scope` 须在 registry 存在（否则 400 `invalid_request`，
  提示先登记 repo/scope）；`deps[].version` 提供时须在目标 scope 的 registry 版本列表中存在（否则 400，
  提示先登记版本）。路径中的源 `repo` / `scope` / `version` 已由 registry 前置保证存在。
- `deps[].(repo, scope, type)` 在同一 Dependency 内唯一（trim 后比较），重复 400。
- **自依赖**：源 `repo+scope` 与任一 `deps[].repo+scope` 相同 → 400 `invalid_request`。
- **成环（只对 `type=code`）**：`PUT` 时以全量依赖登记中 `type=code` 的边构建有向图（节点为
  `(repo, scope)`，边为源 → 目标；含本次写入替换后的记录），若图中存在环则 400 `invalid_request`，
  消息给出环路径（如 `qtcloud-auth/lite → qtcloud-auth/provider → qtcloud-auth/lite`）；旧版本记录不再
  使用的边可用 `DELETE` 该版本记录解除。`type=api` 的边不入图、允许成环（服务互调）；自依赖单独按上述拒绝。
- 不做发布状态校验：不校验目标版本是否已发布 / 已退役 / 是否最新；不校验依赖清单与代码是否一致。
- `created_at` / `updated_at` 由服务端生成 UTC；`updated_by` 在首次上报时同时作为 `created_by`，
  之后 `created_by` 不可变。服务端不拉取 git、不调 CLI、不调云厂商 API、不做扫描。

## 5. 持久化与装配

- 走 `quanttide-core` 的 `storage`，集合名 `dependencies`，键为 `dependencies/<id>.json`。
- 默认沿用 `QDEV_OPS_STORAGE_DRIVER` / `QDEV_OPS_STORAGE_PATH`，不新增配置项。
- 泛型仓储用 `repo.Collection[Dependency]`：`List / Get / Create / Update / Delete`；`deps` 内嵌于
  Dependency 一起持久化。
- 每个 `(repo, scope, version)` 唯一：创建前扫描 `dependencies` 集合判重（与 plan / revision / release /
  registry 的判重方式一致）。
- `dependents` 反向视图与 `code` 成环检测均扫描 `dependencies` 集合（全量量小，不建二级索引）。
- 对外路由装配走 `server.App.Mount`（`Register(*http.ServeMux)`），在 `handler.NewApp` 中挂载。
- 术语：统一使用 scope，不使用 component。
- 网关与审计清单同步：新增 5 条路由后，`scripts/api-gateway/deploy.sh` 与
  `manifests/terraform/outputs.tf` 的 `/qtcloud-devops/*` 路由及 root CHANGELOG 计数一并更新
  （41 → 46）。

## 6. 配套：registry Scope 增加 `package` 元数据

跨仓依赖的包名无法从 `(repo, scope)` 推导（如 `quanttide-auth-toolkit/typescript` 的 npm 包名是
`quanttide-auth`、`react` 是 `react-quanttide-auth`），需在 registry 补一个可选字段作为正本映射：

- `Scope` 增加可选字段 `package`（string；空则不对外发布）：该 scope 对外发布的包标识——
  Go module path / npm 包名 / crate 名 / pub 包名 / PyPI 发行名。
  示例：`quanttide-core-toolkit/go` → `github.com/quanttide/quanttide-core-toolkit/packages/go`；
  `quanttide-auth-toolkit/typescript` → `quanttide-auth`；`quanttide-auth-toolkit/react` →
  `react-quanttide-auth`。
- 校验：trim；不做枚举 / 格式限制；**同一 `language` 下唯一**（已登记在同一 `language` 的其它 scope 上 →
  409 `conflict`；不同语言允许同名，如 npm / crates / PyPI 的 `quanttide-core`）；`PATCH` 传空串清除。
- 接口变化：
  - `POST /repos/{repo}/scopes`：`{name, dir?, language?, package?}`
  - `PATCH /repos/{repo}/scopes/{scope}`：`{dir?, language?, package?}`（按需提供，空串清除；其余按未知字段 400）
- 文档同步：`src/provider/docs/registry.md` 的字段表与 `PATCH` 说明。

## 7. 数据来源与消费方（非 provider 职责）

- **CLI 上报（`code`）**：扫描各 scope 清单（`go.mod` / `package.json` / `Cargo.toml` /
  `pubspec.yaml` / `pyproject.toml`）中的量潮依赖 → 以 registry `Scope.package` 反查 `(repo, scope)`
  → `PUT` 本 scope 该版本的依赖登记（`type=code`）；解析不出已解析版本时省略 `version`；映射不到的
  量潮包告警「先登记 repo / scope / package」；三方依赖直接跳过。
- **API 依赖上报（`api`）**：不在任何清单里，由调用方（CLI / agent / CI）显式上报调用关系与对位版本
  （如 `qtcloud-auth/studio` → `qtcloud-auth/provider` 的管理端点）。
- **CI 回写**：发版构建后随 revision / artifact / use-case 一并上报当前版本的 dependencies。
- **消费侧**：按 `type` 分图——`code` 用于升级漂移 / 构建拓扑（目标版本已发布 / 未退役）；`api` 用于
  兼容矩阵 / 破坏性影响面 / 协调发版顺序（先客户端适配、服务端后收紧，目标版本已部署 / 契约兼容）；
  均由消费方读 `dependencies` / `dependents` + registry 计算，provider 不提供就绪度判定。
- **环检测**在 provider 写入侧且只针对 `code` 边（见第 4 节）。

## 8. 示例

```bash
# 前置：registry 已登记源与目标（quanttide-auth-toolkit/typescript、react 的 v0.1.2 等）

# 上报 code 依赖（直接代码库引用；不存在创建 201，存在替换 200）
curl -X PUT localhost:8080/repos/qtcloud-auth/scopes/lite/versions/v0.1.3/dependencies \
  -H 'Content-Type: application/json' \
  -d '{
    "deps": [
      {"repo": "quanttide-auth-toolkit", "scope": "typescript", "version": "v0.1.2", "type": "code"},
      {"repo": "quanttide-auth-toolkit", "scope": "react", "version": "v0.1.2", "type": "code"}
    ],
    "updated_by": "ci"
  }'

# 上报 api 依赖（API 间接引用；最终版本 / 对位版本按调用方上报）
curl -X PUT localhost:8080/repos/qtcloud-auth/scopes/studio/versions/v0.1.2-alpha.1/dependencies \
  -H 'Content-Type: application/json' \
  -d '{
    "deps": [
      {"repo": "qtcloud-auth", "scope": "provider", "version": "v0.1.5-alpha.2", "type": "api"}
    ],
    "updated_by": "agent"
  }'

# 读取版本依赖登记
curl localhost:8080/repos/qtcloud-auth/scopes/lite/versions/v0.1.3/dependencies

# 查看 scope 下所有版本的依赖登记
curl localhost:8080/repos/qtcloud-auth/scopes/lite/dependencies

# 反向：谁依赖 quanttide-auth-toolkit/typescript
curl localhost:8080/repos/quanttide-auth-toolkit/scopes/typescript/dependents
# → [{"repo":"qtcloud-auth","scope":"lite","version":"v0.1.3","type":"code","target_version":"v0.1.2"},
#    {"repo":"quanttide-auth-toolkit","scope":"react","version":"v0.1.2","type":"code","target_version":"v0.1.2"}]

# 只声明关系、不 pin 目标版本（省略 version）
curl -X PUT localhost:8080/repos/quanttide-core-toolkit/scopes/react/versions/v0.1.0-alpha.1/dependencies \
  -H 'Content-Type: application/json' \
  -d '{"deps":[{"repo":"quanttide-core-toolkit","scope":"typescript","type":"code"}]}'

# 同仓跨 scope（react → typescript）允许；自依赖与 code 成环 400
curl -X PUT localhost:8080/repos/quanttide-auth-toolkit/scopes/react/versions/v0.1.2/dependencies \
  -H 'Content-Type: application/json' \
  -d '{"deps":[{"repo":"quanttide-auth-toolkit","scope":"typescript","version":"v0.1.2","type":"code"}],"updated_by":"ci"}'

# 空占位登记（后续上报补齐）
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/provider/versions/v0.2.0/dependencies \
  -H 'Content-Type: application/json' -d '{}'

# 删除版本依赖登记
curl -X DELETE localhost:8080/repos/qtcloud-auth/scopes/lite/versions/v0.1.3/dependencies
```
