# 规划：本地文件到云端迁移

规划过去基于本地 `ROADMAP` / `TODO` 文件（分别登记正式版本与预发布），现已废弃，迁移为由 provider 统一持有的云端 plan（`(repo, scope, version)` 为唯一键；正式版本与预发布版本同模型、不设 kind，见 [版本规划 API](../api-references/provider/plan.md) 与 [plan CLI](../api-references/cli/plan.md)）。

## 一次性迁移

- 把旧本地文件内容整理为 `plan init --file` 接受的 JSON 数组，按所属版本导入为对应版本的 plan，保留 `done` 状态。
- 模型不记录来源、不区分正式 / 预发布规划类型；迁移后本地文件不再作为正本。

## 旧命令下线

- `plan doctor` / `plan audit` / `plan todo-from-audit` / `plan roadmap-from-audit` 随本地规划文件废弃而下线：
  云端为结构化数据，不需要格式修复；一致性审计不在本命令范围。
- `plan status` / `plan clean` 保留名称，语义改为操作云端 plan；`plan clean` 不再自动 `git commit`。
