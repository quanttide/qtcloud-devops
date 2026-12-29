# 版本发布规范

本仓库的版本节奏、功能冻结与交付收口约定。plan 命令用法见 [版本规划教程](../user-guide/plan.md)，plan 数据模型见 [版本规划 API](../api-references/provider/plan.md)。

## 版本序列

版本按“预发布推进、正式版收口”的节奏发布：`vX.Y.Z-alpha.N` → `vX.Y.Z-beta.N` → `vX.Y.Z-rc.N` → `vX.Y.Z`；正式版之后的后续变更走 patch `vX.Y.(Z+1)`，patch 不限定变更类型（问题修复与功能条目均可）；变更体量大或含破坏性变更时，仍按下一版本的预发布序列推进。

## 阶段分工

- alpha / beta：承载新功能与破坏性变更，条目写入对应预发布版本的 plan。
- rc：功能冻结，只承载预发布准备与阻塞发布的修复；新增功能回到下一批 beta。
- 正式版收口：预发布序列的收口版本（`vX.Y.Z`）只做发布收口，不承载新功能条目；plan 可为空，也可以不建。
- patch：正式版之后的后续版本（`vX.Y.(Z+1)`）承载修复或功能条目均可，不要求先走预发布序列；plan 按普通版本维护。

rc 的预发布准备条目通常包括：功能冻结与依赖对齐、破坏性变更与迁移指引、文档与路由清单对齐、契约测试全量覆盖、存量数据校准、发布演练与发布清单。

## 交付账本

- plan 是该版本交付事项的正本：条目标题写清判定条件（路由、字段、状态枚举、错误码），`category` 对齐 CHANGELOG。
- 交付完成后用 `plan done` 置为完成，进度由服务端计算，不手工算进度；版本收口时该版本 plan 应无未完成条目。
- 决定变更先改 plan 条目（`plan update`）再改代码；改动后用 `plan status --scope <scope>` 回报进度。
- 本地 `ROADMAP` / `TODO` 不再作为正本，迁移说明见 [plan-migration](plan-migration.md)。

## 完成判定

版本“交付完成”指不存在未完成条目（`progress.done == progress.total`）；空 plan（`total = 0`）表示没有待办，同样满足完成判定。空 plan 在 CLI 中显示 `0/0 0%` 是显示惯例，不代表未完成；不要为凑 100% 往正式版 plan 写入无关条目。

## 跨版本迁移

跨版本压缩或调整时，先在目标版本 `plan add`，再从原版本 `plan remove`。两步之间同一条目会短暂出现在两份 plan 中，这是允许的迁移窗口；迁移完成后确认原版本没有残留条目，再收口版本。当前不提供原子迁移命令。整体重写某版本的规划时，用 `plan delete` 后重新 `plan init`。

## 发布收口

收口前确认目标版本没有 `done=false` 的条目（空 plan 视为没有待办）。发布事实以 provider 的发布记录与版本 `lifecycle` 为准，不在 plan 中重复记录发布状态；已完成条目默认保留作为交付记录，需要瘦身时用 `plan clean`。

## v0.12.0 发布前检查项

- `cargo test` 全通过（单元 / 集成 / doctest）。
- 版本三处对齐：`src/cli/Cargo.toml`、`src/cli/pyproject.toml`、`src/cli/Cargo.lock` 同为 `0.12.0`。
- `qtcloud-devops plan status --scope cli` / `plan show -v v0.12.0` 无未完成条目（正式版 plan 为空视为无待办）。
- `GET /contract` 可读且无 `warnings`（`QTCLOUD_DEVOPS_API_BASE_URL` 指向线上或直连 provider）；`GET /repos/qtcloud-devops/scopes/drift` 返回 `in_sync: true`。
- 契约 `sources.release.type` 与发布流程一致（当前为 `tag`：git tag + GitHub Release 为发布事实源；`release` 事实源下 `release publish` 先校验账本 readiness 并登记 `staged`）。
- 已知遗留：`tag` 事实源下 CLI 不回写 provider `releases` 记录与 `Version.lifecycle`，历史 tag 与二者不一致；存量回填记入 `v0.12.1`。

## v0.1.0（provider）发布前检查项

- Go 侧：`cd src/provider && go vet ./... && go test ./...` 全通过。
- 仓库契约测试：`.venv/bin/python -m pytest -q` 全通过，含全路由覆盖（`tests/test_route_coverage.py` 对 `GET /routes` 目录 63 条全覆盖、写路由无令牌 401）与 LLM 路由（`tests/test_llm_routes.py`）。
- 版本三处对齐：`src/provider/internal/version/version.go`、`src/provider/CHANGELOG.md` 段标题、tag `provider/v0.1.0-rc.1` 一致（`version-gate` 校验）。
- 部署后：FC `/healthz` 返回目标版本、`/routes` 共 63 条；运行 `bash scripts/api-gateway/deploy.sh`（幂等）后网关 `/routes` 同为 63。
- 契约与账本对齐：`GET /contract` 无 `warnings`；`GET /repos/qtcloud-devops/scopes/drift` 返回 `in_sync: true`；全部 release 记录状态与 registry `Version.lifecycle` 一一对齐。
- LLM 配置：FC 环境注入 `LLM_API_KEY` / `LLM_BASE_URL` / `LLM_MODEL`；`GET .../roadmap` 与 `GET .../versions/{version}/todo` 可用；未配置时返回 503 `llm_unavailable`。
- 镜像 tag 不可变；provider ↔ CLI 兼容矩阵见 [DevOps 流程](../user-guide/index.md#provider--cli-兼容矩阵)。

### 存量校准留档（rc.1 前）

- release 记录实际 15 条；其中 root scope 的 `v0.1.0` / `v0.2.0` 为 `published` 但 registry `Version.lifecycle` 仍为 `planned`，已回填为 `released`；回填后 15 条 release ↔ lifecycle 全部对齐。
- 6 个 scope 的 `ci_workflow` 已回填，`scopes/drift` 返回 `in_sync: true`；`GET /contract` 无 `warnings`。
- 回填方式为一次性临时 Go 测试（调用 `registry.NewService(st).SetLifecycle(...)`，已删除）；provider 当前**没有 lifecycle 校准 / 回填的 HTTP 或 CLI 入口**，该缺口记入 provider `v0.1.1` 规划。
