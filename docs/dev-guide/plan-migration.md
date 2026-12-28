# 规划：本地文件到云端迁移

规划过去基于本地 `ROADMAP` / `TODO` 文件（分别登记正式版本与预发布），现已废弃，迁移为由 provider 统一持有的云端 plan（`(repo, scope, version)` 为唯一键；正式版本与预发布版本同模型、不设 kind，见 [版本规划 API](../api-references/provider/plan.md) 与 [plan CLI](../api-references/cli/plan.md)）。

## 一次性迁移

- 把旧本地文件内容整理为 `plan init --file` 接受的 JSON 数组，按所属版本导入为对应版本的 plan，保留 `done` 状态。
- 模型不记录来源、不区分正式 / 预发布规划类型；迁移后本地文件不再作为正本。

## ROADMAP / TODO Markdown 与云端 plan

- ROADMAP / TODO 不再作为本地正本；provider plan 是唯一正本，本地文件至多是导出产物。
- provider `v0.1.0-beta.6` 起提供 Markdown 导出（`GET /repos/{repo}/scopes/{scope}/roadmap`、`GET /repos/{repo}/scopes/{scope}/versions/{version}/todo`），
  `v0.1.0-beta.7` 起提供读取导入（对应 `PUT` 端点）；导出/读取均由 DeepSeek 语义解析或生成，不依赖旧 `quanttide-devops` ROADMAP 解析器。
- 对应关系：ROADMAP = scope 下正式版本（`prerelease=false`）的计划集合；TODO = 某个正式版（路径 `{version}`）下预发布版本的计划集合。
- 读取导入：`PUT .../roadmap` / `PUT .../versions/{version}/todo`，请求体 `{"markdown":"..."}`；
  仅接受已登记且范围匹配的版本（ROADMAP 正式版 / TODO 该正式版下预发布版本），未知版本或非法条目返回 `400` 且不写入；
  校验全部通过后才写入，按版本整体替换 `items`（plan 不存在则创建，未出现在 Markdown 的版本保持不变），返回更新后的 `PlanResponse[]`。
- LLM 输出强制 JSON 结构校验；非法 JSON / 缺少必填字段返回 `502 llm_error`，未配置密钥返回 `503 llm_unavailable`。
- 旧本地 ROADMAP/TODO 文件可作为导出/迁移文档保留，但不再被当作规划正本，也不恢复本地格式修复/审计命令。

## 旧命令下线

- 本地 ROADMAP/TODO 规划命令随本地规划文件废弃而下线（v0.12.0-alpha.5 移除）：
  `plan doctor` / `plan audit` / `plan todo-from-audit` / `plan roadmap-from-audit` / `plan status` / `plan clean`。
  云端为结构化数据，不需要格式修复；一致性审计不在本命令范围。
- 云端 plan 为唯一正本；CLI 侧 `plan` 子命令随 v0.12.0-beta.1 按 provider plan API 重新对接
  （见 [plan CLI](../api-references/cli/plan.md)），在此之前通过 provider HTTP API 读写。
