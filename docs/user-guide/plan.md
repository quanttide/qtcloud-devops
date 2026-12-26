# 版本规划教程

用 provider 的 plan API 管理「某个版本要交付什么、做完没有」。规划以版本为锚点：正式版本与预发布版本使用同一套接口，一个版本至多一个 plan。

> 当前 provider 已实现 plan 的创建、查看、推进、清理与删除；下文用 `curl` 直接调用 provider HTTP API。
> 本地示例为 `http://localhost:8080`（`cd src/provider && go run ./cmd/server`）；线上网关为 `https://api.quanttide.com/qtcloud-devops`（`/qtcloud-devops/*` 转发到 provider 根路径，不带 `/api` 前缀）。

## 前置：登记 repo / scope / version

plan 不创建版本：先把仓库、scope 与版本登记到 registry，再为版本建 plan（已有登记可跳过）。

```bash
# 仓库
curl -X POST localhost:8080/repos \
  -H 'Content-Type: application/json' \
  -d '{"name":"qtcloud-devops"}'

# scope
curl -X POST localhost:8080/repos/qtcloud-devops/scopes \
  -H 'Content-Type: application/json' \
  -d '{"name":"cli","dir":"src/cli","language":"rust","package":"qtcloud-devops-cli"}'

# 版本（不带 scope 前缀）
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions \
  -H 'Content-Type: application/json' \
  -d '{"version":"v0.14.0"}'
```

## 创建版本 plan

```bash
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan \
  -H 'Content-Type: application/json' \
  -d '{"items":[
        {"title":"contract 消费对齐云端","category":"changed"},
        {"title":"code status --json","category":"added","done":true}
      ]}'
```

- `items` 可省略（默认空数组）；每个条目为 `{title, category?, done?}`，`id` 与时间戳由服务端生成。
- `title` 必填，去首尾空白后非空；`category` 可选；`done` 默认 `false`。
- 同一 `(repo, scope, version)` 只允许一个 plan，重复创建返回 409 `conflict`。

`category` 枚举（对齐 CHANGELOG 分类）：

| 值 | 含义 |
|----|------|
| `added` | 新增 |
| `changed` | 变更 |
| `fixed` | 修复 |
| `removed` | 移除 |
| `deprecated` | 弃用 |
| `security` | 安全 |

响应包含只读计算的 `progress`：

```json
{"done": 1, "total": 2}
```

## 查看规划

```bash
# 单个版本 plan（含 items 与 progress）；未创建返回 404
curl localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan

# scope 下所有版本的 plan（按 version 升序）
curl localhost:8080/repos/qtcloud-devops/scopes/cli/plans
```

## 推进条目

所有条目写操作都返回更新后的完整 Plan（含重算的 `progress`），无需二次查询。`item_id` 取自 plan 响应中的条目 `id`。

```bash
# 新增条目
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan/items \
  -H 'Content-Type: application/json' \
  -d '{"title":"plan CLI 对接云端","category":"added"}'

# 修改条目（按需提供字段；category 传空串表示清除分类）
curl -X PATCH localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan/items/<item_id> \
  -H 'Content-Type: application/json' \
  -d '{"title":"plan CLI 对齐 provider 字段"}'

# 标记完成 / 取消完成（AI Agent 交付后同样只 PATCH 该字段）
curl -X PATCH localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan/items/<item_id> \
  -H 'Content-Type: application/json' -d '{"done":true}'

# 删除条目
curl -X DELETE localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan/items/<item_id>
```

## 清理与删除

```bash
# 一次性删除所有 done=true 的条目；plan 本身保留（没有已完成条目时原样返回）
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan/clean

# 删除整个版本 plan（含全部条目）；204 无响应体
curl -X DELETE localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan
```

## 预发布版本

预发布不是 plan 的类型：`v0.14.0-rc.1` 也是一个版本，同样直接建 plan；响应中 `prerelease` 只读返回 `true`。

```bash
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0-rc.1/plan \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"title":"rc 回归验证","category":"fixed"}]}'
```

## 常见错误

错误体统一为 `{"error":{"code":"...","message":"..."}}`。

| HTTP | code | 场景 |
|------|------|------|
| 400 | `invalid_request` | 请求体不是合法 JSON / 含未知字段；`title` 为空；`category` 非法 |
| 404 | `not_found` | 仓库 / scope / 版本不存在；plan 不存在；条目不存在 |
| 409 | `conflict` | 该版本已存在 plan |
| 500 | `internal_error` | 存储读写失败等 |

- 请求体只接受 `items` / `title` / `category` / `done`；`id`、`repo`、`scope`、`version`、`prerelease`、`progress` 与时间戳均为服务端字段，出现在请求中会按未知字段 400 拒绝。
- 完整模型与校验口径见 [版本规划 API 参考](../api-references/provider/plan.md)。
