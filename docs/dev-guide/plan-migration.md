# 规划：本地文件到云端迁移

规划过去基于本地 `ROADMAP` / `TODO` 文件（分别登记正式版本与预发布），现已废弃，迁移为由 provider 统一持有的云端 plan（`(repo, scope, version)` 为唯一键；正式版本与预发布版本同模型、不设 kind，见 [版本规划 API](../api-references/provider/plan.md) 与 [plan CLI](../api-references/cli/plan.md)）。

## 一次性迁移

- 把旧本地文件内容整理为 `plan init --file` 接受的 JSON 数组，按所属版本导入为对应版本的 plan，保留 `done` 状态。
- 模型不记录来源、不区分正式 / 预发布规划类型；迁移后本地文件不再作为正本。

## 旧命令下线

- 本地 ROADMAP/TODO 规划命令随本地规划文件废弃而下线（v0.12.0-alpha.5 移除）：
  `plan doctor` / `plan audit` / `plan todo-from-audit` / `plan roadmap-from-audit` / `plan status` / `plan clean`。
  云端为结构化数据，不需要格式修复；一致性审计不在本命令范围。
- 云端 plan 为唯一正本；CLI 侧 `plan` 子命令随 v0.12.0-beta.1 按 provider plan API 重新对接
  （见 [plan CLI](../api-references/cli/plan.md)），在此之前通过 provider HTTP API 读写。
