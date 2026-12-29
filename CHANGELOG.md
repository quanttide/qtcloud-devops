# CHANGELOG

## [Unreleased]

### Added

- CLI release 按契约事实源分流（v0.12.0-beta.5）：`release publish` 按 `sources.release.type` 分流——`release` 时先 `POST /releases` 登记 `staged`（含 repo / scope / version / 说明 / `reported_by`），再 `gh workflow run <scopes[].ci_workflow> -f version=<完整版本>` 触发 CI，`tag` 保持 tag + push + GitHub Release；登记 / 触发失败仅告警不阻断；新增 `release/remote` 客户端封装与 `platform::gh::dispatch_workflow`
- CLI release 账本正本与审计增强（v0.12.0-beta.5）：`release status --remote` 读 provider `GET .../ledger`（发布记录状态 / readiness / 计划进度 / 账本四件套），`release audit --remote` 读 `GET /release-audits` 并展示七项合规检查；`release status` / `release audit` 按契约 `sources.release.type` 选择正本（`tag` 回退 git tag / GitHub Release，`release` 用 provider 账本）；`release publish` 前接入账本 `readiness` 门禁（plan 完成 + revision / artifact / use-case 已登记，未就绪阻断并列出缺失项）；CHANGELOG 版本段缺失时优先由 provider revision 账本 `notes` 或 plan 条目按 `category` 分组生成；`release audit` 新增包元数据完整性检查（Rust `description` / `license` / `repository`，Python `description` / `readme`，Dart `description` / `homepage`）；`release-cli.yml` 支持 `workflow_dispatch`（`version` 输入）
- provider ROADMAP/TODO Markdown 导出（LLM，v0.1.0-beta.6）：`GET /repos/{repo}/scopes/{scope}/roadmap` 与 `GET /repos/{repo}/scopes/{scope}/versions/{version}/todo` 由 DeepSeek 按我们的格式生成（`# ROADMAP`/`# TODO`、`## [版本]`、分类标题与 `- [ ]`/`- [x]`）；LLM 端点（含导出 GET）需 Bearer 令牌；无对应 plan 返回空文档不调用 LLM；未配置 `LLM_API_KEY`/`DEEPSEEK_API_KEY` 返回 503 `llm_unavailable`、调用失败返回 502 `llm_error`；新增 `internal/llm` 与 `LLM_API_KEY` / `LLM_BASE_URL` / `LLM_MODEL` / `QDEV_OPS_LLM_TIMEOUT` 配置（默认 DeepSeek），FC 环境变量经 Terraform 注入
- provider registry 删除与改名（v0.1.0-beta.8）：新增 `DELETE /repos/{repo}`、`DELETE /repos/{repo}/scopes/{scope}`、`DELETE /repos/{repo}/scopes/{scope}/versions/{version}` 与 `PATCH /repos/{repo}` 改名；关联记录存在时 409 并列出阻碍；删除 scope 级联清理 versions 与 plans、删除版本级联删除该版本 plan；仓库 / scope 改名同步各集合 `repo` / `scope` 引用（含 release 前缀 version、revision 对位、依赖目标与默认 scope -> `Repo.default_scope`）；路由目录 59 → 63 并同步 `manifests/terraform/outputs.tf`
- provider ROADMAP/TODO Markdown 读取/导入（LLM，v0.1.0-beta.7）：`PUT /repos/{repo}/scopes/{scope}/roadmap` 与 `PUT /repos/{repo}/scopes/{scope}/versions/{version}/todo` 由 DeepSeek 直接解析 Markdown 语义并转换为我们的 plan 格式（不依赖旧 ROADMAP 解析器）；仅接受范围版本（ROADMAP 正式版 / TODO 某正式版下预发布），校验通过后按版本整体替换 `items`（plan 不存在则创建，未出现版本不变），返回更新后的 `PlanResponse[]`；LLM 输出强制 JSON 结构校验（非法/缺字段 502 `llm_error`），未知版本/非法条目 400 `invalid_request` 且不写入；`PUT` 走写鉴权并支持 `Idempotency-Key`
- CLI 阶段产出上报 provider（v0.12.0-beta.4）：新增 `build report` / `test report`（`--file` 读取 provider PUT 请求体形状 JSON），分别上报 artifact 与 use-case 能力快照，并在阶段完成时自动上报 revision（失败仅告警）；`stage::report` 模块封装路径、版本规范化与请求模型
- CLI 构建 / 测试审计自动上报（v0.12.0-beta.4）：`build audit` / `test audit` 在存在 qtcloud-auth 登录令牌时自动 `POST /audits` 上报检查项（失败仅告警）；`build audit` 新增 `--summary` 按 scope 聚合 `cargo check` 警告（逐 scope 运行 cargo check）
- CLI 契约查询方法（v0.12.0-beta.4）：`Contract::scopes_by_language()`、`shared_dependencies()`（跨 scope 公共依赖）、`version_consistency()`（跨 scope tag 与配置版本一致性）；`contract status` 在线时同步 registry `Scope.package` 与本地清单包名（不一致 `PATCH /repos/{repo}/scopes/{scope}`，失败仅告警）
- provider 写端点幂等支持：`POST` / `PUT` / `PATCH` / `DELETE` 带 `Idempotency-Key` 头时按幂等键去重与重放（去重窗口 `QDEV_OPS_IDEMPOTENCY_TTL` 默认 24h；同键同请求重放首次响应并带 `Idempotent-Replayed: true`，同键不同请求 409，5xx 不缓存；记录存 `idempotency` 集合，ID 为幂等键 SHA-256）；中间件顺序 CORS → 写鉴权 → 幂等，CORS 白名单放行该头，`scripts/api-gateway/deploy.sh` 同步透传 `Idempotency-Key`（需重跑脚本刷网关配置生效）；设计文档 `src/provider/docs/idempotency.md`
- `deploy-provider` CI 回写 provider：新增 `scripts/ci/provider-writeback.sh`，部署并验证 `/healthz` 后上报 artifact（ACR digest）、revision（CHANGELOG 版本段）、use-case（`src/provider/use-cases.json` 能力快照，15 条 provider 能力）与 release 状态（确保 staged 记录并 publish，账本未就绪 409 只 warning）；workflow 输出版本镜像 digest 供回写，secret `QTCLOUD_DEVOPS_TOKEN` 缺失时跳过并 warning；文档 `docs/dev-guide/ci-writeback.md`
- provider 接入系统级 API 网关：`api.quanttide.com/qtcloud-devops` 下登记 55 条 `/qtcloud-devops/*` 路由（新 `scripts/api-gateway/deploy.sh` 幂等脚本，透传 `Authorization` 与 `repo`/`scope`/`status`/`lifecycle`/`version`/`kind` 查询参数；路由目录由 provider `GET /routes` 单一来源生成）；`manifests/terraform/outputs.tf` 记录 `apigateway_domain` 与 `apigateway_apis` 审计清单（由测试校验）
- `use-case` 能力清单精确化：`key` 定为跨版本稳定能力标识（点分命名空间，provider 校验格式）；条目新增可选 `group` 与 `criteria`（`given` / `when` / `then`，至少一条 `then`）；`cases` 顺序即优先级并落库保留，每版本记录按能力清单快照（缺项 = 未验证，旧记录缺字段兼容读取）
- `GET /repos/{repo}/scopes/{scope}/use-cases/catalog`：跨版本能力全貌（按 `key` 聚合最新状态与证据、覆盖版本、`missing_versions` 缺口与同 key 跨版本不一致的 `warnings`）
- `PlanItem` 增加可选 `use_case_keys[]`：关联同 scope 已登记的能力 `key`（创建 / 修改时校验存在），用于“承诺 ↔ 验收”对位
- `assets/skills/qtcloud-devops-release/references/qtcloud.md`：qtcloud 仓的发布差异收进来——六个 scope 的 tag 触发表、Release 正文取哪份 CHANGELOG 的版本差异、只推 tag 不推分支、常见错误表、发布前检查清单；主 `SKILL.md` 加一行指引（不把 119 行塞进主文件，主文件已贴近 200 行体量线）

### Changed

- provider `v0.1.0-rc.1` 收口准备：`docs/api-references/provider` 新增 registry / release / views 参考页并纳入文档站 TOC；用户指南增加 provider ↔ CLI 兼容矩阵；`docs/dev-guide/version-release.md` 固化 provider `v0.1.0` 发布前检查项并留档存量校准（15 条 release ↔ `Version.lifecycle` 对齐、6 个 scope `ci_workflow`、`/contract` 无 warnings、drift `in_sync`）；契约测试按 `GET /routes` 63 条全路由覆盖（`tests/test_route_coverage.py`）与 LLM 四路由（`tests/test_llm_routes.py`）；provider CHANGELOG 汇总自 `v0.1.0-beta.3` 的破坏性变更与升级指引
- provider 部署 workflow 支持 `workflow_dispatch` 按已发布 tag 重部署（`inputs.tag`，检出该 tag 并按实际 HEAD 生成不可变镜像 tag），LLM secret 改为 `LLM_API_KEY` 优先、回退 `DEEPSEEK_API_KEY`（此前只读 `LLM_API_KEY`，仅配 `DEEPSEEK_API_KEY` 时 FC 取不到密钥）
- CLI 契约模型对齐 provider 契约扩展（v0.12.0-beta.4）：新增 `sources.release`（`type: tag | release`，缺省 `tag`）与 `stages.release.trigger`（`status: staged | published`，缺省 `published`，scope 级浅覆盖）；`Scope.release` 改为按字段浅覆盖全局（`changelog` / `pre_publish` / `trigger`），`contract status` 展示 trigger 与 release 两项；`docs/user-guide/contract.md` 与 `src/cli/docs/contract/*` 同步（含 `test.threshold` 缺省 80）
- cli 拆除 `quanttide-devops` toolkit 依赖（v0.12.0-beta.3）：契约模型（`Contract` / `Stage` / `Platform` / `Source` / `Scope` 与默认值、scope 覆盖、`resolve_language`、版本一致性工具）、`source`（`changelog` / `config_file` / `git::tag` / `git::repo`）与 `stage`（`build` / `test` / `release` 状态类型）内化到 CLI 自有模块（`src/cli/src/contract/`、`source/`、`stage/`），移除 `src/cli/Cargo.toml` 的 `quanttide-devops` 依赖与全部 `quanttide_devops::` 引用；`parse-changelog` 显式声明、`jiff` 对齐 0.2、`serde_yaml` 仅作测试依赖；`cargo test` 全绿（unit 489 + 集成 + doctest）
- 四条重复技能移出本仓：`assets/skills/qtcloud-devops-{commit,submodule,release,review}` 与 `src/cli/skills/` 残留删除，内容收归 qtcloud-github 仓 `assets/skills/`（`qtcloud-github-commit`、`-submodule`、`-release`、`-audit`）

### Fixed

- `release publish` 的 Release 正文改取 scope 自己的 `CHANGELOG.md`，缺失时才回退仓根；此前一律读仓根，导致 scope 发版拿到根里同号那一段、根里无同号段就是空正文。

### Removed

- 各 scope 的 `ROADMAP.md` 移除（`src/cli/ROADMAP.md`、`src/provider/ROADMAP.md`）：规划正本迁至 provider plan，存量未完成条目已逐条导入对应版本 plan（cli `v0.11.1` / `v0.11.2` / `v0.12.0` / `v0.13.0` / `v0.14.0`，provider `v0.1.0`）

## [0.2.0] - 2026-07-16

### Added

- 发布流程支持 publish 前后各执行一次 status 检查
- 新增 `plan roadmap-from-audit` 命令，从审计 JSON 自动生成 ROADMAP
- 引入 `code audit --json` 及 `plan todo-from-audit` 流水线，支持 JSON 输出和待办自动生成
- 合并 `code.rs` 中的函数级与模块级检测指标，统一审计检查项

### Changed

- 重构 CLI 命令结构：拆分 source 模块（git/submodule/tag）、contract 模块（按 platform/source/scope/version/stage 分解）、build/test/plan 等模块，并组织为子命令文件夹
- 重构发布流程为两阶段架构（Plan→Confirm→Execute），调整 `release/status/publish` 及 `code/audit` 等模块
- 重构数据模型与依赖：git 操作归入 `source/git/worktree`，子模块数据模型下沉至 toolkit，切换依赖至 crates.io，更新 gix 版本
- 更新 ROADMAP 与 TODO 文档：精简为战略级目标，门禁对齐，去除重复，并同步文档与实际审计实现（9 项检查 + ScannedFile/RuleResult）
- 重构审计模块：拆分 `count_markers` 上帝函数为每个检查返回 `RuleResult` 的独立函数，提取纯辅助函数

### Fixed

- 修复 `publish` 对 `Cargo.lock` 的处理缺陷
- 修复 `source→doctor` 重命名后未更新集成测试的问题
- 修复 `source→release` 反向依赖，提取 `diagnostics` 模块解决循环依赖
- 修复 `resolve_roadmap_path` 未相对化 `current_dir` 导致无法匹配 auto-detected scope 的问题

## [0.1.0] - 2026-05-22

### Added

- docs/index.md：产品文档首版，定位"量潮发布规范封装"
- src/cli：qtcloud-devops-cli v0.1.0 发布到 PyPI
- AGENTS.md CLI 设计规则固化
- ROADMAP.md 优先级体系建立
