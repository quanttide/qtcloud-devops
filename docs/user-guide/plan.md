# 版本规划教程

用 `qtcloud-devops plan` 通过 provider 的版本规划 API 管理「某个版本要交付什么、做完没有」。规划以版本为锚点：正式版本与预发布版本使用同一套命令，一个版本至多一个 plan。

> `qtcloud-devops plan` 是 provider plan API 的命令行封装（完整参数与输出见 [plan CLI 参考](../api-references/cli/plan.md)）。
> 默认基址为线上网关 `https://api.quanttide.com/qtcloud-devops`（`/qtcloud-devops/*` 转发到 provider 根路径，不带 `/api` 前缀）；本地联调可设 `QTCLOUD_DEVOPS_API_BASE_URL=http://localhost:8080`（`cd src/provider && go run ./cmd/server`）。
> `plan status` / `plan show` 是公开读；其余写命令（`init` / `add` / `update` / `done` / `reopen` / `remove` / `clean` / `delete`）需要先登录：`qtcloud-devops auth login`（见 [认证教程](auth.md)）。

## 前置：登记 repo / scope / version

plan 不创建版本：先把仓库、scope 与版本登记到 registry，再为版本建 plan（已有登记可跳过）。

> CLI 尚未提供 registry 登记命令；过渡期直接调用 provider API 登记仓库 → scope → 版本（`POST /repos`、`/scopes`、`/versions`，字段与校验见 `src/provider/docs/registry.md`）。版本号不带 scope 前缀，如 `v0.14.0`。

## 创建版本 plan

```bash
# 创建空 plan
qtcloud-devops plan init -v v0.14.0 --scope cli

# 一次性导入初始条目（--file 为 JSON 数组；- 表示从 stdin 读取）
qtcloud-devops plan init -v v0.14.0 --scope cli --file items.json
```

`items.json` 示例：

```json
[
  {"title": "contract 消费对齐云端", "category": "changed"},
  {"title": "code status --json", "category": "added", "done": true}
]
```

- 每个条目为 `{title, category?, done?}`，`id` 与时间戳由服务端生成。
- `title` 必填，去首尾空白后非空；`category` 可选；`done` 默认 `false`。
- 同一 `(repo, scope, version)` 只允许一个 plan，重复创建返回 409 `conflict`（CLI 提示改用 `plan show` 或 `plan add`）。

`category` 枚举（对齐 CHANGELOG 分类）：

| 值 | 含义 |
|----|------|
| `added` | 新增 |
| `changed` | 变更 |
| `fixed` | 修复 |
| `removed` | 移除 |
| `deprecated` | 弃用 |
| `security` | 安全 |

响应包含只读计算的 `progress`（如 `{"done": 1, "total": 2}`）；`--json` 时 stdout 原样输出 provider 的 Plan / Plan[] 结构。

## 查看规划

```bash
# scope 下各版本规划进度（按 version 升序）
qtcloud-devops plan status --scope cli

# 单个版本 plan 与全部条目（含完整 item_id 与 progress）；未创建返回 404 并提示 plan init
qtcloud-devops plan show -v v0.14.0 --scope cli
```

`plan status` 输出示例：

```
规划状态 — qtcloud-devops/cli
────────────────────────────────────────
  v0.14.0        1/2  50%
  v0.13.0        2/2 100%
  v0.14.0-rc.1   0/1   0%
```

## 推进条目

条目写操作成功后 CLI 打印更新后的摘要；`--json` 返回更新后的完整 Plan（含重算的 `progress`），无需二次查询。

`update` / `done` / `reopen` / `remove` 的 `<item>` 支持两种引用：

1. **完整 `item_id`**（`plan show` 展示，推荐脚本与 AI Agent 使用）；
2. **标题**：先按 `id` 精确匹配，未命中再按 `title` 精确匹配；唯一命中才执行，多个命中报歧义并列出候选 `id` / `title`。

```bash
# 新增条目
qtcloud-devops plan add -v v0.14.0 --scope cli --title "plan CLI 对接云端" --category added

# 修改条目（至少提供 --title / --category 之一；--category '' 表示清除分类）
qtcloud-devops plan update <item> -v v0.14.0 --scope cli --title "plan CLI 对齐 provider 字段"

# 标记完成 / 取消完成（AI Agent 交付后同样只改该字段；重复执行幂等）
qtcloud-devops plan done   <item> -v v0.14.0 --scope cli
qtcloud-devops plan reopen <item> -v v0.14.0 --scope cli

# 删除条目
qtcloud-devops plan remove <item> -v v0.14.0 --scope cli
```

## 清理与删除

```bash
# 一次性删除所有 done=true 的条目；plan 本身保留（没有已完成条目时原样返回）
qtcloud-devops plan clean -v v0.14.0 --scope cli

# 删除整个版本 plan（含全部条目）；交互确认，-y 跳过确认
qtcloud-devops plan delete -v v0.14.0 --scope cli -y
```

## 预发布版本

预发布不是 plan 的类型：`v0.14.0-rc.1` 也是一个版本，同样直接建 plan；响应中 `prerelease` 只读返回 `true`。

```bash
qtcloud-devops plan init -v v0.14.0-rc.1 --scope cli
qtcloud-devops plan add  -v v0.14.0-rc.1 --scope cli --title "rc 回归验证" --category fixed
```

## 与 provider API 的对应

| CLI 命令 | provider API |
|----------|--------------|
| `plan status` | `GET /repos/{repo}/scopes/{scope}/plans` |
| `plan show` | `GET /repos/{repo}/scopes/{scope}/versions/{version}/plan` |
| `plan init` | `POST /repos/{repo}/scopes/{scope}/versions/{version}/plan` |
| `plan add` | `POST .../plan/items` |
| `plan update` / `plan done` / `plan reopen` | `PATCH .../plan/items/{item_id}` |
| `plan remove` | `DELETE .../plan/items/{item_id}` |
| `plan clean` | `POST .../plan/clean` |
| `plan delete` | `DELETE .../plan` |

（表中 `...` 均指 `/repos/{repo}/scopes/{scope}/versions/{version}`。）
provider HTTP 接口的请求与响应口径见 [版本规划 API 参考](../api-references/provider/plan.md)。

## 常见错误

CLI 退出码：`0` 成功；`1` 业务 / 网络错误（含 provider 4xx / 5xx、条目歧义）；参数错误由 clap 返回非 0。

| 场景 | CLI 行为 / 提示 |
|------|-----------------|
| provider 不可达 | 报 `<base_url> 无法连接`，退出 1 |
| 读请求遇 502 / 503 / 504 或网络错误 | 自动重试（默认最多 12 次，约覆盖 16 秒冷启动窗口） |
| 写请求遇 504 | 不自动重试（网关超时后 FC 可能已处理完成，重试会重复写入）；需重试时可把 `QTCLOUD_DEVOPS_API_BASE_URL` 指向直连地址或放宽网关超时 |
| repo / scope / version 不存在（404） | 透传 provider 404，提示先完成 registry 登记 |
| 版本 plan 已存在（409） | 提示 `plan show` 查看或 `plan add` 追加条目 |
| `title` 为空 / `category` 非法（400） | 校验失败，退出非 0 |
| 条目歧义或不存在 | 退出 1，歧义时列出候选 |

- provider 错误体统一为 `{"error":{"code":"...","message":"..."}}`；`--json` 时 stdout 只输出 JSON，错误体原样写到 stderr。
- 请求体只接受 `items` / `title` / `category` / `done`（以及 `items` 条目的字段）；`id`、`repo`、`scope`、`version`、`prerelease`、`progress` 与时间戳均为服务端字段。
- 完整模型与校验口径见 [版本规划 API 参考](../api-references/provider/plan.md)。
