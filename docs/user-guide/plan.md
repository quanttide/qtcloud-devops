# 版本规划教程

用 `qtcloud-devops plan` 管理一个版本的交付事项，并跟踪交付进度。plan 以版本为锚点，数据保存在 provider；完整命令参数见 [plan CLI 参考](../api-references/cli/plan.md)，接口与字段见 [版本规划 API 参考](../api-references/provider/plan.md)。

## 1. 基本概念

**plan** 是一个版本的交付账本，记录该版本要做哪些事、每条做完没有。以 `(repo, scope, version)` 为唯一键，一个版本至多一个 plan；规划不再是本地文件，也不再维护 `ROADMAP` / `TODO`。

版本必须先登记在 registry（`repo → scope → version`），plan 不创建版本。正式版本与预发布版本使用同一套模型和命令：`v0.14.0-rc.1` 也是一个普通版本，响应中的 `prerelease` 只读返回 `true`，不是 plan 的类型。

**条目**是账本里的一行，由 `title`、可选的 `category`（对齐 CHANGELOG 分类）和 `done` 组成。进度由服务端只读计算：`done` 是已完成条目数，`total` 是条目总数；空 plan 为 `0/0`，表示没有待办条目，而不是未完成。判断一个版本是否收口，看是否还存在 `done=false` 的条目，不只看百分比。

## 2. 开始使用

### 前置条件

先把仓库、scope 与版本登记到 registry，再为版本建 plan（已有登记可跳过）。

> CLI 尚未提供 registry 登记命令；过渡期直接调用 provider API（`POST /repos`、`/repos/{repo}/scopes`、`/repos/{repo}/scopes/{scope}/versions`），字段与校验见 `src/provider/docs/registry.md`。版本号不带 scope 前缀，如 `v0.14.0`。

### 登录

`plan status` 与 `plan show` 是公开读；`init` / `add` / `update` / `done` / `reopen` / `remove` / `clean` / `delete` 是写操作，`plan export`（DeepSeek 导出，按次计费）也需登录，先执行：

```bash
qtcloud-devops auth login
```

登录与令牌说明见 [认证教程](auth.md)。

### 创建 plan

```bash
qtcloud-devops plan init -v v0.14.0 --scope cli
```

创建空 plan。已有条目清单时可用 `--file items.json` 一次性导入（`-` 表示从 stdin 读取）：

```json
[
  {"title": "contract 消费对齐云端", "category": "changed"},
  {"title": "plan status --json", "category": "added", "done": true}
]
```

条目字段与校验见 [版本规划 API 参考](../api-references/provider/plan.md)；同一版本重复创建返回 409，此时改用 `plan show` 查看或 `plan add` 追加。

## 3. 查看规划

```bash
# scope 下各版本规划进度（按 version 升序）
qtcloud-devops plan status --scope cli

# 单个版本 plan 与全部条目（含 item_id 与 progress）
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

`plan show` 会列出全部条目及完整 `item_id`，可直接复制到后续命令；版本没有 plan 时返回 404 并提示 `plan init`。

## 4. 管理规划条目

```bash
# 新增条目
qtcloud-devops plan add -v v0.14.0 --scope cli --title "plan CLI 对接云端" --category added

# 修改条目标题或分类（--category '' 清除分类）
qtcloud-devops plan update <item> -v v0.14.0 --scope cli --title "plan CLI 对齐 provider 字段"

# 标记完成 / 取消完成（重复执行幂等）
qtcloud-devops plan done   <item> -v v0.14.0 --scope cli
qtcloud-devops plan reopen <item> -v v0.14.0 --scope cli

# 删除条目
qtcloud-devops plan remove <item> -v v0.14.0 --scope cli
```

`<item>` 可以是完整 `item_id`，也可以是标题（唯一命中才执行，歧义时报错并列出候选）；解析规则见 [plan CLI 参考](../api-references/cli/plan.md)。写操作成功后打印更新摘要，`--json` 返回包含最新 `progress` 的完整 Plan，无需二次查询。

## 5. 维护版本规划

### 清理已完成条目

```bash
qtcloud-devops plan clean -v v0.14.0 --scope cli
```

删除该版本 plan 中所有 `done=true` 的条目，plan 本身保留；没有已完成条目时原样返回。

### 删除 plan

```bash
qtcloud-devops plan delete -v v0.14.0 --scope cli -y
```

删除整个版本 plan 及其全部条目；交互确认，`-y` 跳过。

### 跨版本迁移条目

调整规划时，先在目标版本新增条目，再从原版本删除，避免两份 plan 重复计数：

```bash
qtcloud-devops plan add    -v v0.14.0-rc.1 --scope cli --title "契约 sources.release 消费" --category added
qtcloud-devops plan remove <old_item> -v v0.14.0 --scope cli
```

两步之间同一条目会短暂出现在两份 plan 中，这是迁移窗口；迁移完成后确认原版本没有残留条目，再收口任一版本。整体重写某版本的规划时，用 `plan delete` 后重新 `plan init` 更清楚。

## 6. 版本交付流程

### 预发布版本

功能与破坏性变更落在预发布版本（`vX.Y.Z-alpha.N` → `vX.Y.Z-beta.N` → `vX.Y.Z-rc.N`）；rc 只做预发布准备与阻塞发布的修复，不新增功能。版本节奏、冻结与迁移规则见 [版本发布规范](../dev-guide/version-release.md)。

### 正式版本

预发布序列的收口版本只做发布收口，不承载新功能条目；可以为它建一个空 plan 作为占位（进度显示 `0/0`，代表没有待办），也可以不建 plan。正式版之后的 patch 版本（`vX.Y.(Z+1)`）变更类型不限，修复或功能条目都可按普通版本建 plan 记录。

### 发布收口

交付完成时把条目 `plan done`，收口前确认该版本没有 `done=false` 的条目（空 plan 视为没有待办）。发布状态以 provider 的发布记录与版本 `lifecycle` 为准，不在 plan 里重复记录；收口后可用 `plan status --scope <scope>` 回报各版本进度，需要瘦身账本时再 `plan clean`。

## 7. ROADMAP / TODO Markdown（导出与读取）

provider plan API 可以把云端规划导出为 Markdown（对应我们原来的 ROADMAP 与 TODO），也可以读取 Markdown 语义并转换成我们的 plan 格式；两个方向的转换都由大模型（DeepSeek）完成，不依赖本地 ROADMAP 解析器：

- **ROADMAP**：scope 下正式版本的计划集合
  - CLI 导出：`qtcloud-devops plan export [--scope <scope>] [-o <file>]`（`GET /repos/{repo}/scopes/{scope}/roadmap`）
  - 读取/导入：`PUT /repos/{repo}/scopes/{scope}/roadmap`（CLI `plan import` 规划在 `v0.12.0-beta.7`）
- **TODO**：某个正式版下的预发布版本计划集合（路径 `{version}` 为正式版）
  - CLI 导出：`qtcloud-devops plan export -v <正式版> [--scope <scope>] [-o <file>]`（`GET .../versions/{version}/todo`）
  - 读取/导入：`PUT .../versions/{version}/todo`（CLI `plan import` 规划在 `v0.12.0-beta.7`）

导出示例（需要登录；端点按次计费）：

```bash
# 导出 ROADMAP 到 stdout / 文件
qtcloud-devops plan export --scope cli
qtcloud-devops plan export --scope cli -o ROADMAP.md

# 导出某正式版下预发布版本计划 TODO（-v 须为正式版）
qtcloud-devops plan export -v v0.12.0 --scope cli -o TODO.md

# 结构化输出（?format=json 返回 {"markdown":"..."}）
qtcloud-devops plan export --scope cli --json
```

读取/导入目前直接调用 provider API（需携带 `Authorization: Bearer`）：

```bash
curl -X PUT -H "Authorization: Bearer $QTCLOUD_DEVOPS_TOKEN" -H 'Content-Type: application/json' \
  -d '{"markdown":"# ROADMAP"}' \
  "$QTCLOUD_DEVOPS_API_BASE_URL/repos/qtcloud-devops/scopes/cli/roadmap"

curl -X PUT -H "Authorization: Bearer $QTCLOUD_DEVOPS_TOKEN" -H 'Content-Type: application/json' \
  -d '{"markdown":"# TODO"}' \
  "$QTCLOUD_DEVOPS_API_BASE_URL/repos/qtcloud-devops/scopes/cli/versions/v0.12.0/todo"
```

- 导出默认返回 `text/markdown; charset=utf-8`；`--json`（或 `?format=json`）返回 `{"markdown":"..."}`。
- 没有对应版本 plan 时导出返回空文档（`# ROADMAP` / `# TODO`），不调用 LLM；TODO 的 `-v` / `{version}` 传预发布版本返回 `400`，CLI 提示传其所属正式版。
- 导出需要登录：未登录返回 `401`，CLI 提示先执行 `qtcloud-devops auth login`。
- 未配置 DeepSeek（`LLM_API_KEY` / `DEEPSEEK_API_KEY`）返回 `503 llm_unavailable`，CLI 提示 provider 未配置 DeepSeek；调用失败或解析输出结构不符合约定返回 `502 llm_error`。
- 读取/导入：`PUT` 请求体 `{"markdown":"..."}`，LLM 解析为我们的 plan 格式；只接受已登记且范围匹配的版本（ROADMAP 正式版 / TODO 该正式版下预发布版本），未知版本或非法条目返回 `400` 且不写入；按版本整体替换 items（plan 不存在则创建，Markdown 未出现的版本不变）；响应为更新后的 `PlanResponse[]`；支持 `Idempotency-Key`。
- 字段与格式见 [版本规划 API 参考](../api-references/provider/plan.md) 与 [plan CLI 参考](../api-references/cli/plan.md)。
