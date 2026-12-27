# 发布记录（release）设计

> 依据：CLI 的 release 设计（`src/cli/src/release`、`docs/api-references/release.md` 状态机、
> `src/cli/src/model/release.rs` 历史模型）。
> 约束：provider 自己持有发布记录，**不调用 CLI**；路由直挂，**不带 `/api` 前缀**。

## 1. 记录结构

一条发布记录属于一个仓库（`repo`），对应一个版本号：`scope/vX.Y.Z(-prerelease)` 或仓库默认 scope 的 `vX.Y.Z`。

| 字段 | 类型 | 来源 / 说明 |
|------|------|-------------|
| `id` | UUID | 标准字段；由 `repo.Collection.Create` 分配 |
| `repo` | string | 仓库名（registry `repo.name`）；创建时缺省 `qtcloud-devops`，存量记录缺 `repo` 按 `qtcloud-devops` 读取 |
| `scope` | string | 从 `version` 提取的 scope；无前缀时取仓库 registry 的 `default_scope`（本仓为 `root`，不再硬编码） |
| `version` | string | 版本号（`cli/v0.12.0-alpha.4`、`v1.0.0`） |
| `prerelease` | bool | 是否预发布（`-alpha` / `-beta` / `-rc` 后缀） |
| `status` | string | 生命周期：`staged` / `published` / `retired` |
| `notes` | string? | 发布说明（CHANGELOG 版本段），可省略 |
| `created_at` | time | 标准字段；创建时间，不可变 |
| `updated_at` | time | 标准字段；最后状态变更时间 |

- 创建记录时仓库须已在 registry 登记（否则 `404 not_found`）；无 scope 前缀版本的 `scope` 取自仓库 `default_scope`。
- 同一版本号只允许在**同一仓库**下存在一条记录，重复创建返回 `409 conflict`；不同仓库允许同版本号。
- 版本号校验（`ValidateVersion`）与预发布判断（`IsPrerelease`）复用 `versiontag` 口径
  （`contract::validate_version` / `is_prerelease`）。

## 2. 状态机

```
staged ──publish──▶ published ──retire──▶ retired（终态，不可逆）
```

| 状态 | 含义（对齐 CLI 设计） |
|------|----------------------|
| `staged` | 版本已标记（预发布），等待验证 |
| `published` | 版本已正式上线 |
| `retired` | 版本已退役，终态 |

- 创建即可为 `staged`（默认）或 `published`（正式版直发，对齐 CLI 正式版无需先 stage）。
- 创建时为 `retired` 被拒绝（只能由 `published` 流转得到）。
- 非法流转返回 `409 conflict`（如对 `published` 再次 publish、对 `staged` 直接 retire）。
- 同一 `(repo, version)` 只允许一条记录，重复创建返回 `409 conflict`。

## 3. HTTP 接口

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/releases` | 列出记录，新的在前；支持 `?repo=`、`?scope=`、`?status=` 过滤 |
| `POST` | `/releases` | 记录一条发布：`{repo?, version, notes?, status?}`（`repo` 缺省 `qtcloud-devops`，须已登记） |
| `GET` | `/releases/{id}` | 单条记录 |
| `POST` | `/releases/{id}/publish` | `staged → published` |
| `POST` | `/releases/{id}/retire` | `published → retired` |

启用写鉴权（`QDEV_OPS_AUTH_ENABLED=true`）后，上表写方法需携带 `Authorization: Bearer <PAT>`，读方法保持公开；错误体与鉴权细节见 `auth.md`。

错误体统一为嵌套形状（`httpx.Nested`）：

```json
{"error":{"code":"conflict","message":"版本 cli/v0.1.0 不处于 staged 状态（当前: published）"}}
```

错误码：`invalid_request`（400）、`not_found`（404，记录或仓库不存在）、`conflict`（409）、`internal_error`（500）。

## 4. 持久化

- 走 `quanttide-core` 的 `storage`，集合名 `releases`，键为 `releases/<id>.json`；
  默认 `file` 驱动（`QDEV_OPS_STORAGE_DRIVER` / `QDEV_OPS_STORAGE_PATH`）。
- 泛型仓储用 `repo.Collection[Release]`：`List / Get / Create / Update`。
- 对外的路由装配走 `server.App.Mount`（`Register(*http.ServeMux)`）。

## 5. 示例

```bash
curl -X POST localhost:8080/releases \
  -H 'Content-Type: application/json' \
  -d '{"repo":"qtcloud-devops","version":"cli/v0.12.0-alpha.4","notes":"### Added\n- ..."}'

curl -X POST localhost:8080/releases/<id>/publish
curl 'localhost:8080/releases?repo=qtcloud-devops&scope=cli&status=published'
```
