# 构建制品（artifact）API 设计

> 版本在 build 阶段的制品登记，以版本为锚点，由 CI / agent 上报；build 只作阶段名，实体名用可数名词 Artifact。
> provider 自己读写（`quanttide-core` storage），不调用 CLI；与 Git / GitHub 解绑：不登记 commit，不记录 branch / ref 等版本控制概念，只存制品元数据不存二进制。
> 路由直挂，不带 `/api` 前缀。

## 1. 建模

- Artifact 是一个版本在 build 阶段的制品登记，记录该版本构建出的制品清单及其元数据（名称、类型、摘要、位置、大小）。
- 与 Plan / Revision / Release 同为版本锚定记录：唯一键 `(repo, scope, version)`，一个版本至多一份当前 Artifact 登记；版本必须先存在于 registry，Artifact 不创建版本。
- build 只作为阶段名，实体名用可数名词 `Artifact`，不设 `Build` 实体。
- 只登记元数据，不存二进制本体；制品文件存放在制品库、对象存储或注册源，`location` 只记引用。
- 与 Plan / Revision / Release 独立：Artifact 不驱动它们的状态，反向亦然；后续发布闸门可读取 Artifact 判断制品是否齐备。
- 数据来源：CI / agent 上报（`PUT` 整份登记）；`reported_by` 记录来源。

## 2. 数据结构

### 2.1 Artifact

| 字段 | 类型 | 语义 |
|------|------|------|
| `id` | string (UUID) | 标准字段；由 `repo.Collection.Create` 分配 |
| `repo` | string | 仓库名（registry `repo.name`） |
| `scope` | string | scope 名（registry `scope.name`） |
| `version` | string | registry 版本号，不带 scope 前缀：`vX.Y.Z` 或 `vX.Y.Z-<prerelease>` |
| `prerelease` | bool | 只读；由 `version` 推导，口径同 `registry.IsPrerelease` |
| `artifacts` | ArtifactItem[] | 制品清单；响应恒为数组（无条目时 `[]`） |
| `reported_by` | string | 可选；上报来源（如 `ci` / `agent`，不做枚举限制） |
| `reported_at` | time | 只读；最后一次上报时间（`PUT` 时由服务端写 UTC 时间） |
| `created_at` | time | 标准字段；首次创建时间，不可变 |
| `updated_at` | time | 标准字段；任何 `PUT` 都会刷新 |

### 2.2 ArtifactItem

| 字段 | 类型 | 必填 | 语义 |
|------|------|------|------|
| `name` | string | 是 | 制品名；trim 后非空，同一 Artifact 内唯一 |
| `kind` | string | 否 | 制品类型（如 `binary` / `package` / `bundle` / `static-site`）；不做枚举限制 |
| `digest` | string | 是 | 内容摘要（如 `sha256:...`）；trim 后非空，用于标识制品身份 |
| `location` | string | 否 | 制品位置引用（OSS 对象键、注册源地址、URL 等）；不存本体 |
| `size` | int64 | 否 | 制品字节数；提供时 ≥ 0 |

### 2.3 响应示例

```json
{
  "id": "d1e2f3a4-0000-4000-8000-000000000001",
  "repo": "qtcloud-devops",
  "scope": "cli",
  "version": "v0.15.0",
  "prerelease": false,
  "artifacts": [
    {
      "name": "qtcloud-devops-cli-linux-amd64",
      "kind": "binary",
      "digest": "sha256:9f2c0e...",
      "location": "oss://quanttide-artifacts/cli/v0.15.0/qtcloud-devops-cli-linux-amd64",
      "size": 33554432
    },
    {
      "name": "qtcloud-devops-cli",
      "kind": "package",
      "digest": "sha256:4a7b1d...",
      "location": "crates.io:qtcloud-devops-cli@0.15.0"
    }
  ],
  "reported_by": "ci",
  "reported_at": "2026-12-25T10:05:00Z",
  "created_at": "2026-12-25T10:00:00Z",
  "updated_at": "2026-12-25T10:05:00Z"
}
```

## 3. HTTP 接口

路径参数（均取自 registry）：

- `{repo}`：仓库名
- `{scope}`：scope 名
- `{version}`：registry 版本号，不带 scope 前缀（如 `v0.15.0`、`v0.15.0-rc.1`）

| 方法 | 路径 | 成功 | 行为 |
|------|------|------|------|
| `GET` | `/repos/{repo}/scopes/{scope}/artifacts` | 200 | 列出该 scope 下所有版本的 Artifact（完整对象数组，按 `version` 升序） |
| `GET` | `/repos/{repo}/scopes/{scope}/versions/{version}/artifact` | 200 | 读取版本 Artifact；未登记 404 |
| `PUT` | `/repos/{repo}/scopes/{scope}/versions/{version}/artifact` | 200/201 | 上报 / 覆盖登记：不存在创建（201），存在整份替换（200） |
| `DELETE` | `/repos/{repo}/scopes/{scope}/versions/{version}/artifact` | 204 | 删除版本 Artifact（不存在 404） |

语义约定：

版本必须先存在：路由按 `repo → scope → version` 解析 registry，任一不存在返回 404；Artifact 接口不隐式创建版本。

`PUT` 是幂等 upsert：请求体即整份登记（`artifacts` / `reported_by`），未提供的可选字段按清空处理（整份替换，不做字段级合并）。`id`、`created_at` 保留；每次 `PUT` 都由服务端刷新 `reported_at` 与 `updated_at`（UTC 当前时间）。一个版本只保留一份当前 Artifact，`(repo, scope, version)` 唯一；历史构建不保留，后续若需历史另开集合 / 接口。

空登记允许：`PUT` 请求体 `{}` 合法（占位登记，响应中 `artifacts` 为 `[]`），也可用于表达“构建未产出制品”。`artifacts` 内 `name` 重复一律 400 `invalid_request`，不隐式去重。

只登记元数据：不存二进制、不校验 `digest` 与文件是否一致、不重算；`location` 由上报方提供，provider 不访问该地址。Artifact 不驱动 Plan / Revision / Release 状态，反向亦然。

不接受版本控制字段：`commits` / `sha` / `branch` / `ref` / `base` / `head` / `url` / `author` 等一律按未知字段 400 拒绝（`location` / `digest` 为制品字段，不属于版本控制字段）。

错误体统一为嵌套形状（`httpx.Nested`）：

```json
{"error":{"code":"invalid_request","message":"..."}}
```

错误码：

| HTTP | code | 场景 |
|------|------|------|
| 400 | `invalid_request` | 请求体不是合法 JSON / 含未知字段（含 commit 等版本控制字段）；`name` / `digest` 为空；`name` 重复；`size` 为负 |
| 404 | `not_found` | 仓库 / scope / 版本不存在；Artifact 不存在 |
| 500 | `internal_error` | 存储读写失败等 |

## 4. 校验与约定

JSON 请求体上限 1 MiB，`DisallowUnknownFields`（未知字段 400）。请求体只接受 `artifacts` / `reported_by`，以及 `artifacts` 条目的 `name` / `kind` / `digest` / `location` / `size`；`id`、`repo`、`scope`、`version`、`prerelease`、`reported_at`、`created_at`、`updated_at` 均为服务端字段，出现在请求中按未知字段拒绝。

`version` 校验复用 registry 口径（`registry.ValidateVersion`，不带 scope 前缀），`prerelease` 复用 `registry.IsPrerelease`；路径中的 `version` 已由 registry 前置保证存在。

字段 trim：`reported_by` / `artifacts[].name` / `artifacts[].kind` / `artifacts[].digest` / `artifacts[].location`；空字符串视为未提供；`name` / `digest` trim 后为空返回 400。`artifacts[].name` 在同一 Artifact 内唯一（trim 后比较）；`kind` 不做枚举限制；`location` 不做 URL / 路径格式校验；`size` 提供时须 ≥ 0。

`reported_by` 不做枚举限制；`reported_at` 由服务端生成 UTC。服务端不拉取 git、不调 CLI、不存源码与 diff、不存制品本体、不做扫描；不感知任何代码托管平台。

## 5. 持久化与装配

- 走 `quanttide-core` 的 `storage`，集合名 `artifacts`，键为 `artifacts/<id>.json`。
- 默认沿用 `QDEV_OPS_STORAGE_DRIVER` / `QDEV_OPS_STORAGE_PATH`，不新增配置项。
- 泛型仓储用 `repo.Collection[Artifact]`：`List / Get / Create / Update / Delete`；`artifacts` 内嵌于 Artifact 一起持久化。
- 每个 `(repo, scope, version)` 唯一：创建前扫描 `artifacts` 集合判重（与 plan / revision / release / registry 的判重方式一致）。
- 对外路由装配走 `server.App.Mount`（`Register(*http.ServeMux)`），在 `handler.NewApp` 中挂载。
- 术语：统一使用 scope，不使用 component。

## 6. 示例

```bash
# 前置：registry 已登记 repo/scope/version（v0.15.0）

# 上报构建制品（不存在创建 201，存在替换 200）
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.15.0/artifact \
  -H 'Content-Type: application/json' \
  -d '{
    "artifacts": [
      {
        "name": "qtcloud-devops-cli-linux-amd64",
        "kind": "binary",
        "digest": "sha256:9f2c0e...",
        "location": "oss://quanttide-artifacts/cli/v0.15.0/qtcloud-devops-cli-linux-amd64",
        "size": 33554432
      }
    ],
    "reported_by": "ci"
  }'

# 读取版本 Artifact
curl localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.15.0/artifact

# 查看 scope 下所有版本的 Artifact
curl localhost:8080/repos/qtcloud-devops/scopes/cli/artifacts

# 占位登记 / 构建未产出制品
curl -X PUT localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.15.0-rc.1/artifact \
  -H 'Content-Type: application/json' -d '{}'

# 删除版本 Artifact
curl -X DELETE localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.15.0/artifact
```
