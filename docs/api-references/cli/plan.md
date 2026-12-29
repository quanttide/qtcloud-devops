# 版本规划（plan）CLI 设计

## 定位

`qtcloud-devops plan` 是 provider 版本规划 API（见 [provider/plan.md](../provider/plan.md)）的命令行封装：

- 云端 plan 是规划的唯一正本，本地不再维护规划文件，不做 Markdown 解析/格式修复，也不 `git commit`。
- plan 以版本为锚点：正式版本与预发布版本使用同一套命令，不区分类型。
- 所有子命令支持 `--json`，便于 CI 与 AI Agent 直接消费 provider 返回的 Plan 结构。

## 配置与公共参数

| 配置 / 参数 | 说明 |
|-------------|------|
| `QTCLOUD_DEVOPS_API_BASE_URL` | provider 基址；默认 `https://api.quanttide.com/qtcloud-devops`（线上网关），本地联调可设为 `http://localhost:8080`。读命令公开；写命令需要登录令牌（`QTCLOUD_DEVOPS_TOKEN` → 本地凭据，见 [auth](auth.md)） |
| `--repo <name>` | 仓库名；省略时从 git 远程推断，回退为仓库根目录名（对齐 `deploy init`） |
| `--scope <name>` | scope 名；省略时按当前目录自动匹配所在 scope，无法判定时报错提示显式传入 |
| `-v, --version <version>` | 版本号，如 `v0.14.0`、`v0.14.0-rc.1`；也接受 `scope/v0.14.0`（自动拆分 scope，与 `--scope` 冲突则报错） |
| `--json` | 输出 provider 原生 JSON（Plan / Plan[]；`plan delete` 为 `{"deleted":true}`） |

- 版本必须先存在于 registry；plan 子命令不自动登记 repo / scope / version。
- 网关 / FC 冷启动的 `504`（以及 `502` / `503` 与网络错误）属常态：**`GET`（读）**自动重试（默认最多 12 次，首轮等待 250ms，退避封顶 500ms，约覆盖 16 秒冷启动窗口）；**写请求不自动重试**——网关 504 超时后 FC 可能已处理完成，重试会重复提交（如重复创建条目）。写命令遇 504 需重试时，可把 `QTCLOUD_DEVOPS_API_BASE_URL` 指向可直连地址或放宽网关超时。
- 退出码：`0` 成功；`1` 业务/网络错误（含 provider 4xx/5xx、条目歧义）；参数错误由 clap 返回非 0。
- 进度百分比向下取整；空 plan 显示 `0/0 0%`，表示没有待办条目而非未完成（完成判定看是否还有 `done=false` 条目）。
- 写命令未登录或令牌无效时，provider 返回 401，文本模式提示先执行 `qtcloud-devops auth login`；`--json` 原样保留 provider 错误体；写请求不自动重试。provider 开启写鉴权时，plan 响应的 `reported_by` 由登录身份推导。
- `plan export` / `plan import` 调用 DeepSeek 导出 / 导入端点（按次计费，含导出 `GET`），同样需要登录；未登录 401 提示先登录。

## 命令总览

| 命令 | 对应 provider API | 说明 |
|------|-------------------|------|
| `plan status` | `GET /repos/{repo}/scopes/{scope}/plans` | 查看 scope 下各版本规划进度 |
| `plan show` | `GET /repos/{repo}/scopes/{scope}/versions/{version}/plan` | 查看单个版本 plan 与条目 |
| `plan export` | `GET /repos/{repo}/scopes/{scope}/roadmap` / `GET .../versions/{version}/todo` | 导出 ROADMAP（正式版本）或 TODO（正式版下预发布版本）Markdown |
| `plan import` | `PUT /repos/{repo}/scopes/{scope}/roadmap` / `PUT .../versions/{version}/todo` | 读取 ROADMAP（正式版本）或 TODO（正式版下预发布版本）Markdown 并导入 plan |
| `plan init` | `POST /repos/{repo}/scopes/{scope}/versions/{version}/plan` | 创建版本 plan（可带初始条目） |
| `plan add` | `POST /repos/{repo}/scopes/{scope}/versions/{version}/plan/items` | 新增条目 |
| `plan update` | `PATCH .../plan/items/{item_id}` | 修改条目标题/分类 |
| `plan done` | `PATCH .../plan/items/{item_id}`（`done:true`） | 标记条目完成 |
| `plan reopen` | `PATCH .../plan/items/{item_id}`（`done:false`） | 标记条目未完成 |
| `plan remove` | `DELETE .../plan/items/{item_id}` | 删除条目 |
| `plan clean` | `POST .../plan/clean` | 清理所有已完成条目 |
| `plan delete` | `DELETE .../versions/{version}/plan` | 删除整个版本 plan |

（表中 `...` 均指 `/repos/{repo}/scopes/{scope}/versions/{version}`。）

## 命令详解

### plan status — 查看 scope 下规划进度

```bash
qtcloud-devops plan status [--scope <scope>] [--repo <repo>] [--json]
```

调用 provider 列出该 scope 下所有版本的 plan（按 `version` 升序）；无 plan 时输出提示。

```
规划状态 — qtcloud-devops/cli
────────────────────────────────────────
  v0.14.0        1/2  50%
  v0.13.0        2/2 100%
  v0.14.0-rc.1   0/1   0%
```

### plan show — 查看单个版本 plan

```bash
qtcloud-devops plan show -v <version> [--scope <scope>] [--repo <repo>] [--json]
```

展示版本进度与全部条目（含完整 `item_id`，可直接复制到后续命令）。plan 不存在（404）时提示先执行 `plan init`。

```
v0.14.0 规划（1/2，50%）
────────────────────────────────────────
  [ ] a1b2c3d4-0000-4000-8000-000000000001  contract 消费对齐云端  [changed]
  [x] a1b2c3d4-0000-4000-8000-000000000002  plan status --json  [added]
```

### plan export — 导出 ROADMAP / TODO Markdown

```bash
qtcloud-devops plan export [-v <正式版>] [-o|--output <file>] [--scope <scope>] [--repo <repo>] [--json]
```

- 省略 `-v`：调 `GET /repos/{repo}/scopes/{scope}/roadmap`，导出 scope 下正式版本计划（ROADMAP）。
- 指定 `-v <正式版>`：调 `GET .../versions/{version}/todo`，导出该正式版下预发布版本计划（TODO）；`-v` 传预发布版本透传 provider `400 invalid_request`，并提示传入其所属正式版。
- 缺省把 Markdown 写到 stdout；`--output <file>` 写入 UTF-8 文件（`--json` 时提取 `markdown` 字段写入），成功后输出 `✓ 已导出到 <file>`；写文件失败退出 1 并给出路径。
- `--json` 以 `?format=json` 请求，stdout 原样输出 `{"markdown":"..."}`（同时给 `--output` 时文件写 Markdown、stdout 输出 JSON）。
- 导出端点按次计费，需登录（`qtcloud-devops auth login` 或 `QTCLOUD_DEVOPS_TOKEN`）。
- 网关 / FC 冷启动的 `502` / `503` / `504` 与网络错误沿用 `GET` 自动重试；重试耗尽后，`502 llm_error` 提示 LLM 上游失败，`503 llm_unavailable` 提示 provider 未配置 DeepSeek。

### plan import — 读取 ROADMAP / TODO Markdown

```bash
qtcloud-devops plan import --file <ROADMAP.md|-> [-v <正式版>] [--scope <scope>] [--repo <repo>] [--json]
```

- 省略 `-v`：读取 ROADMAP Markdown 并调 `PUT /repos/{repo}/scopes/{scope}/roadmap`，导入 scope 下正式版本计划。
- 指定 `-v <正式版>`：调 `PUT .../versions/{version}/todo`，导入该正式版下预发布版本计划；`-v` 传预发布版本透传 provider `400 invalid_request`，并提示传其所属正式版。
- `--file` 必填：本地 Markdown 文件路径，`-` 表示从 stdin 读取；文件不存在或读取失败本地报错退出 1（不发请求）。
- 导入由 provider 语义解析并按版本整体替换 `items`（plan 不存在则创建，Markdown 未出现的版本不变）；版本范围或条目非法返回 `400` 且不写入。
- 文本模式打印导入摘要（涉及版本数、条目数、各版本进度）；`--json` 原样输出 provider 返回的 `PlanResponse[]`。
- 写请求（`PUT`）需要登录；不自动重试：遇 `504` 提示改用直连地址或带 `Idempotency-Key`，`401` 提示 `auth login`，`502 llm_error` / `503 llm_unavailable` 提示 LLM 上游失败 / 未配置。

### plan init — 创建版本 plan

```bash
qtcloud-devops plan init -v <version> [--file <items.json|->] [--scope <scope>] [--repo <repo>] [--json]
```

- 调用 `POST .../plan`；`--file` 为 JSON 数组（每项 `{title, category?, done?}`），`-` 表示从 stdin 读取；省略则创建空 plan。
- 适合一次性导入/迁移；已存在 plan 时返回 409，提示改用 `plan show` / `plan add`。

`--file` 示例：

```json
[
  {"title": "contract 消费对齐云端", "category": "changed"},
  {"title": "plan status --json", "category": "added", "done": true}
]
```

```
✓ 已创建 v0.14.0 的 plan（2 条）
```

### plan add — 新增条目

```bash
qtcloud-devops plan add -v <version> --title <title> [--category <category>] [--done] \
  [--scope <scope>] [--repo <repo>] [--json]
```

- 调用 `POST .../plan/items`；`category` 取值 `added` / `changed` / `fixed` / `removed` / `deprecated` / `security`；`--done` 默认不传（即 `false`）。
- 写操作成功后在 stdout 打印变更摘要，`--json` 返回更新后的完整 Plan（含新条目 ID 与 `progress`）。

```
✓ 已添加 a1b2c3d4-0000-4000-8000-000000000003：契约消费对齐云端（进度 1/3）
```

### plan update — 修改条目标题或分类

```bash
qtcloud-devops plan update <item> -v <version> [--title <title>] [--category <category>] \
  [--scope <scope>] [--repo <repo>] [--json]
```

- `--title`、`--category` 至少提供一个；`--category ''` 表示清除分类。
- `<item>` 解析规则见"条目引用解析"；只 PATCH 提供的字段。

### plan done / plan reopen — 标记完成状态

```bash
qtcloud-devops plan done   <item> -v <version> [--scope <scope>] [--repo <repo>] [--json]
qtcloud-devops plan reopen <item> -v <version> [--scope <scope>] [--repo <repo>] [--json]
```

- `plan done` → `PATCH {done:true}`；`plan reopen` → `PATCH {done:false}`。
- 重复执行幂等（服务端返回 200）；写操作返回最新 Plan，`progress` 同步重算。

```
✓ 已完成 a1b2c3d4-0000-4000-8000-000000000001：contract 消费对齐云端（进度 2/2）
```

### plan remove — 删除条目

```bash
qtcloud-devops plan remove <item> -v <version> [--scope <scope>] [--repo <repo>] [--json]
```

调用 `DELETE .../plan/items/{item_id}`；条目不存在（404）报错，`--json` 返回更新后的 Plan。

### plan clean — 清理已完成条目

```bash
qtcloud-devops plan clean -v <version> [--scope <scope>] [--repo <repo>] [--json]
```

调用 `POST .../plan/clean`，删除该版本 plan 中所有 `done=true` 的条目；plan 本身保留。不执行任何本地 git 操作。

```
✓ 已清理 2 条已完成条目（剩余 1 条）
```

### plan delete — 删除版本 plan

```bash
qtcloud-devops plan delete -v <version> [-y|--yes] [--scope <scope>] [--repo <repo>] [--json]
```

- 破坏性操作：交互式确认，传 `-y/--yes` 跳过；非交互环境未传 `-y` 时中止并返回非 0。
- 调用 `DELETE .../plan`；`--json` 输出 `{"deleted":true}`。

## 条目引用解析

`plan update` / `plan done` / `plan reopen` / `plan remove` 的 positional `<item>` 支持两种引用：

1. **完整 `item_id`**：精确匹配，推荐脚本与 AI Agent 使用；
2. **标题**：先按 `item.id` 精确匹配，未命中则按 `title` 精确匹配；唯一命中才执行，0 个命中报「条目不存在」，多个命中报歧义并列出候选 `id`/`title`，要求改用 `id`。

解析前会先 `GET .../plan`，不需要用户额外查询。

## 输出与错误

- 人类可读输出为简洁摘要；`--json` 时 stdout 仅输出 JSON，错误信息写到 stderr。
- `--json` 下错误以 provider 原始嵌套错误体写到 stderr：
  ```json
  {"error":{"code":"not_found","message":"plan 不存在"}}
  ```
- 常见错误与提示：

| 场景 | CLI 行为 |
|------|----------|
| provider 不可达 | 报错 `<base_url> 无法连接`，退出 1 |
| repo / scope / version 不存在 | 透传 provider 404，提示先完成 registry 登记 |
| 版本 plan 已存在（409） | 提示 `plan show` 查看或 `plan add` 追加条目 |
| `plan export` 未登录（401） | 提示先执行 `qtcloud-devops auth login`，退出 1 |
| `plan export` 的 `-v` 为预发布版本（400） | 透传 provider `invalid_request`，并提示传其所属正式版 |
| provider 未配置 LLM（503 `llm_unavailable`） | 提示 provider 未配置 DeepSeek（`LLM_API_KEY` / `DEEPSEEK_API_KEY`） |
| LLM 调用失败（502 `llm_error`） | 提示上游失败并透传 provider 消息 |
| `plan import` 的 `--file` 不存在 / 读取失败 | 本地报错退出 1（含路径），不发请求 |
| `plan import` 未登录（401） | 提示先执行 `qtcloud-devops auth login`，退出 1 |
| `plan import` 的 `-v` 为预发布版本（400） | 透传 provider `invalid_request`，并提示传其所属正式版 |
| `plan import` 写入内容不合法（400） | 透传 provider `invalid_request`（含版本 / 条目定位） |
| `plan import` 遇 504 | 写请求不自动重试，提示改用直连地址或带 `Idempotency-Key` |
| `title` 为空、`category` 非法 | 本地/服务端校验失败，退出非 0 |
| 条目歧义或不存在 | 退出 1，歧义时列出候选 |

## 工作流示例

```bash
# 查看 scope 下所有版本进度
qtcloud-devops plan status --scope cli

# 为正式版本创建 plan 并导入初始条目
qtcloud-devops plan init -v v0.14.0 --scope cli --file items.json

# AI Agent 按标题完成任务并取回最新进度
qtcloud-devops plan done "contract 消费对齐云端" -v v0.14.0 --scope cli --json

# 预发布版本同一套命令
qtcloud-devops plan show -v v0.14.0-rc.1 --scope cli

# 清理已完成条目、删除整个版本 plan
qtcloud-devops plan clean -v v0.14.0 --scope cli
qtcloud-devops plan delete -v v0.14.0 --scope cli -y
```
