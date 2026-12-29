# CHANGELOG

## Unreleased

## [0.12.0] - 2026-12-29

### Changed

- `v0.12.0` 正式发布：收口 `v0.12.0-alpha.5` ～ `v0.12.0-rc.1` 的全部变更；破坏性重构与迁移指引见 `[0.12.0-rc.1]` 的「升级指引（v0.12.0 破坏性变更）」（`code` → `develop`、submodule / 本地 ROADMAP·TODO / 本地契约 / `code audit` 下线、`plan` 对接 provider plan API 并新增 `plan export` / `plan import`、`release` 按契约 `sources.release.type` 与 provider 账本对齐）

## [0.12.0-rc.1] - 2026-12-29

### 升级指引（v0.12.0 破坏性变更）

`v0.12.0` 是破坏性重构版本；自 `v0.12.0-alpha.5` 起对外可见的破坏性变更：

- 命令组 `code` 下线：编码阶段命令统一为 `develop`（`develop status`）；`code audit` 下线
- Git 子模块功能全部下线：移除 submodule 状态 / 同步视图与 `--offline` 等子模块参数，跨仓库协作改由 provider registry / dependency 承载
- 本地规划与本地契约不再是正本：`ROADMAP.md` / `TODO.md` 与 `.quanttide/devops/contract.yaml` 不再被 CLI 读取；规划以 provider plan 为准（`plan status/show/init/add/update/done/reopen/remove/clean/delete`），新增 `plan export` / `plan import` 与 ROADMAP / TODO Markdown 双向 DeepSeek 语义互转；契约由 provider `GET /contract` 下发（离线回退本地缓存 / 自动推断）
- `release` 以契约 `sources.release.type` 选定发布事实源：`tag`（默认，git tag + GitHub Release）或 `release`（provider 发布记录 / 版本账本）；新增 `release status --remote` / `release audit --remote`，`release` 事实源下 `release publish` 先校验账本 readiness 并登记 `staged` 再触发 CI
- 旧本地规划命令（`plan doctor` / `plan audit` / `plan todo-from-audit` / `plan roadmap-from-audit`）下线

迁移：删除本地规划 / 契约文件，改用 `qtcloud-devops plan` 与 `contract status`；脚本中的 `code *` 改为 `develop *`；子模块依赖迁移到 provider registry / dependency。

### Changed

- 预发布准备收口：功能冻结（`v0.12.0-beta.3` ～ `v0.12.0-beta.7` 全部交付；其余计划延后至 `v0.12.1`）；provider 路由与契约字段（`sources.release.type`、`stages.release.trigger.status`）对齐；文档清理（`code` 示例、`submodule` 关键词、测试说明）；补齐 `POST /releases` / `ledger` / `release-audits` 离线测试；`docs/dev-guide/version-release.md` 增加 `v0.12.0` 发布前检查项

## [0.12.0-beta.7] - 2026-12-29

### Added

- `plan import`：读取 ROADMAP（`plan import --file <ROADMAP.md|->` 调 `PUT /repos/{repo}/scopes/{scope}/roadmap`）与 TODO（`plan import -v <正式版> --file <TODO.md|->` 调 `PUT .../versions/{version}/todo`）Markdown（DeepSeek 语义解析，需登录）；文本模式打印导入摘要（版本数 / 条目数 / 进度），`--json` 原样输出 `PlanResponse[]`；`--file` 不存在或读取失败本地报错退出 1；401 提示 `auth login`、400 透传版本 / 条目定位（`-v` 预发布版本提示传所属正式版）、`502 llm_error` / `503 llm_unavailable` 提示；写请求不自动重试，504 提示改用直连地址或带 `Idempotency-Key`

## [0.12.0-beta.6] - 2026-12-29

### Added

- `plan export`：导出 ROADMAP（`plan export [--scope <scope>] [-o <file>]` 调 `GET /repos/{repo}/scopes/{scope}/roadmap`）与 TODO（`plan export -v <正式版>` 调 `GET .../versions/{version}/todo`）Markdown（DeepSeek 生成，需登录、按次计费）；缺省写 stdout，`-o/--output` 写 UTF-8 文件，`--json` 以 `?format=json` 输出 `{"markdown":"..."}`；401 提示 `auth login`、400（预发布版本传 `-v`）提示传所属正式版、`503 llm_unavailable` 提示 DeepSeek 未配置、`502 llm_error` 提示上游失败；GET 沿用 502/503/504 与网络错误自动重试

## [0.12.0-beta.5] - 2026-12-29

### Added

- `release publish` 按契约 `sources.release.type` 分流：`release` 时先 `POST /releases` 登记 `staged`（repo / scope / version / 说明 / `reported_by`），再 `gh workflow run <scopes[].ci_workflow> -f version=<完整版本>` 触发 CI；`tag` 保持 tag + push + GitHub Release；登记 / 触发失败仅告警不阻断；新增 `release/remote.rs` 与 `platform::gh::dispatch_workflow`
- `release status --remote` / `release audit --remote`：读 provider `GET .../versions/{version}/ledger`（发布记录状态 / readiness / 计划进度 / 账本四件套）与 `GET /release-audits`（七项合规检查）
- `release publish` CHANGELOG 版本段缺失时优先取 provider revision 账本 `notes`，或按 plan 条目 `category` 分组生成（`### Added` 等），再回退 git log + LLM
- `release audit` 新增包元数据完整性检查：Rust（`Cargo.toml` `description` / `license` / `repository`）、Python（`pyproject.toml` `description` / `readme`）、Dart（`pubspec.yaml` `description` / `homepage`）
- `release-cli.yml` 支持 `workflow_dispatch`（`version` 输入）

### Changed

- `release status` / `release audit` 以契约 `sources.release.type` 选定发布正本：`tag` 走 git tag / GitHub Release，`release` 走 provider 账本；GitHub（`gh`）降为可选适配器，`contract.platform` 不再决定行为
- `release publish` 发布前接入 provider 账本 `readiness` 门禁（plan 完成 + revision / artifact / use-case 已登记），未就绪阻断并列出缺失项
- 文档：`docs/user-guide/release.md`、`docs/api-references/cli/release.md`、`src/cli/docs/release/publish.md`、`docs/user-guide/index.md` 同步

## [0.12.0-beta.4] - 2026-12-28

### Added

- 契约查询方法：`Contract::scopes_by_language()`、`shared_dependencies()`（跨 scope 公共依赖，支持 Cargo.toml / pyproject.toml / package.json / pubspec.yaml / go.mod）、`version_consistency()`（跨 scope tag 与配置版本一致性）
- `build report` / `test report` 阶段产出上报 provider：`--file` 读取 provider PUT 请求体形状 JSON，分别上报 artifact 与 use-case 能力快照，成功后自动上报阶段完成 revision（失败仅告警）；`stage::report` 封装请求模型、路径、版本规范化与目标解析
- `build audit` / `test audit` 审计结果上报：存在 qtcloud-auth 登录令牌时自动 `POST /audits`（失败仅告警）；`build audit --summary` 按 scope 聚合 `cargo check` 警告（逐 Rust scope 运行 cargo check）
- `contract status` 在线时同步 registry `Scope.package` 与本地清单包名（不一致 `PATCH /repos/{repo}/scopes/{scope}`，失败仅告警）；`source::config_file` 新增 `read_package_name()` / `read_dependency_names()`

### Changed

- 契约模型对齐 provider 扩展：新增 `sources.release`（`type: tag | release`，缺省 `tag`）与 `stages.release.trigger`（`status: staged | published`，缺省 `published`，scope 级浅覆盖）；`Scope.release` 改为按字段浅覆盖全局（`changelog` / `pre_publish` / `trigger`）；`contract status` 展示 release 事实源与 trigger，`docs/user-guide/contract.md` 与 `src/cli/docs/contract/*` 同步（`test.threshold` 缺省修正为 80）
- 拆除 `quanttide-devops` toolkit 依赖：契约模型（`Contract` / `Stage` / `Platform` / `Source` / `Scope` 与默认值、scope 覆盖、语言解析、版本一致性工具）、`source`（`changelog` / `config_file` / `git::tag` / `git::repo`）与 `stage`（`build` / `test` / `release` 类型）内化到 CLI 自有模块，`parse-changelog` 显式声明、`jiff` 对齐 0.2
- provider 客户端新增 `PUT` / `put_json`（写请求不自动重试）
- 测试环境隔离：CLI 集成测试默认移除 `QTCLOUD_DEVOPS_TOKEN` 并指向不存在的本地凭据文件，避免自动上报误连线上

## [0.12.0-beta.2] - 2026-12-27

### Added

- `auth` 命令组对接 qtcloud-auth 设备授权（RFC 8628）：`qtcloud-devops auth login` 展示确认页与短码、轮询换取登录态令牌并创建长期令牌（PAT），写入本地凭据文件（0600，与 `qtcloud-auth` CLI 共用 `~/.config/quanttide/credentials.json`）；`auth status` 展示身份与令牌有效期（不打印令牌明文）；`auth logout` 在身份云撤销令牌并清除本地凭据
- `ProviderClient` 自动附带 `Authorization: Bearer <token>`：令牌解析优先级 `QTCLOUD_DEVOPS_TOKEN` 环境变量 → 本地凭据文件；401/403 文本模式追加 `auth login` 登录指引，`--json` 保留 provider 原始错误体；写请求不自动重试
- 文档：新增用户指南《认证教程》与 `auth` CLI 参考；同步 `user-guide/index.md`、`plan` 文档与 `assets/skills/qtcloud-devops/SKILL.md`（写操作前先登录；`QTCLOUD_DEVOPS_TOKEN` / `QTCLOUD_DEVOPS_API_BASE_URL` 说明）

### Changed

- `auth` 登录对齐 qtcloud-auth 客户端：设备授权与令牌轮询携带 `client_id=qtcloud-devops-cli`；身份云地址 `QTCLOUD_AUTH_BASE_URL` 可覆盖（默认网关）

## [0.12.0-beta.1] - 2026-12-27

### Added

- provider HTTP 客户端底座：`ProviderClient`（`QTCLOUD_DEVOPS_API_BASE_URL`，默认线上网关；超时、4xx/5xx 错误映射与 JSON 编解码；仅 `GET` 对 502/503/504 与网络错误自动重试（默认 12 次、退避封顶 500ms，覆盖网关 / FC 冷启动窗口）；写请求不自动重试以避免网关 504 超时后 FC 已写入造成重复提交；传输层可注入以便离线单测）
- `plan` 子命令回归并对接 provider plan API：`status / show / init / add / update / done / reopen / remove / clean / delete`（读写云端 plan，`--json` 透传 provider 原生 JSON；条目引用支持 item_id 与标题；`plan delete` 交互确认 / `-y`）
- 新增 `develop` 命令与最小 `develop status`：按契约 scope 展示语言 / 构建工具、配置版本与工作区状态（替代已退役的 `code` 命令；`deps` / `consistency` 深化见 v0.12.1）
- `contract::load` 在配置 `QTCLOUD_DEVOPS_API_BASE_URL` 时优先请求 provider `GET /contract`，失败回退本地缓存（`$XDG_CACHE_HOME/qtcloud-devops/contract.json`，`QTCLOUD_DEVOPS_CACHE_DIR` 可覆盖目录）再回退仓库结构自动推断；未配置时保持离线自动推断

### Changed

- Studio `cli_client` 与 ScanPage 改为调用/解析 `qtcloud-devops develop status`（scope 开发状态），替换已下线的 `code status` 子模块视图
- `release-cli` CI 构建矩阵移除 macOS（`aarch64-apple-darwin`）：避免 macOS runner 排队超时导致 `publish-crate` / `publish-pypi` 被跳过

### Removed

- 下线 `code audit` 与 `code` 命令 / 模块：移除 `code/audit.rs`（9 项文本级检查、`AuditPlan` JSON 输出）、`code` 子命令与 `--json` 输出，以及相关测试 / 文档 / 技能口径；代码质量门禁归 CI 与 `qtcloud-code` 等外部工具

## [0.12.0-alpha.5] - 2026-12-27

### Changed

- 根 scope 名由 `(root)` 改为 `root`（仓库默认 scope）：无 scope 前缀的版本归入 `root`，与云端 registry 口径一致；`release` / `build` / `plan` / `test` 输出与契约自动推断同步
- skill 合并为单一 `qtcloud-devops` 技能：`qtcloud-devops-build` / `-deploy` / `-plan` / `-test` 四个子技能的内容并入 `assets/skills/qtcloud-devops/SKILL.md`，`assets/skills/` 只保留一个目录

### Removed

- 下线 Git 子模块（submodule）全部功能：移除 `source/git/submodule.rs`（`.gitmodules` 解析、`determine_submodule_status`、`scan_all_submodules`）、`code status` 组件同步视图与 `--offline` 参数、`release/status.rs` 的 `count_unreleased_in_submodule` 子模块特判，以及相关测试与文档；跨仓库协作改由 provider registry / dependency 承载
- 下线本地 ROADMAP/TODO 规划：移除 `plan` 子命令（`plan doctor` / `plan audit` / `plan todo-from-audit` / `plan roadmap-from-audit` / `plan status` / `plan clean`）与 `source/roadmap.rs`；规划正本迁 provider plan API
- 下线 `code audit --json` 到本地 `plan todo-from-audit` 的写入流水线；`--json` 改为供 CI / agent 消费
- 下线仓库内 `.quanttide/devops/contract.yaml` 加载路径：`contract::load` 按仓库结构自动推断（provider `GET /contract` 对接见 v0.12.0-beta.1）
- 下线 `qtcloud-devops-code` 技能，并同步 `qtcloud-devops` 技能中的组件同步 / 子模块 / 本地 ROADMAP 等旧口径描述

## [0.12.0-alpha.4] - 2026-12-13

### Changed

- CHANGELOG 的结构与落位规则下沉到工具箱 `quanttide-devops` 0.5：可自行实现的 `insert_version_entry` / `fill_empty_section` / `unreleased_body` / `normalize_generated_content` / `collect_git_log` / `versions_equal` 等壳函数已删，改为直接调工具箱；发布层只剩编排与调 LLM
- 新增验收测试 `tests/acceptance_release.rs`：在多 scope 夹具仓里真跑一次 `release publish`，断言版本段落位、正文非空、内容不跳 scope、Unreleased 清空
- 清掉恒真断言（`assert!(r.is_ok() || r.is_err())`），改成对真实结果的断言

## [0.12.0-alpha.3] - 2026-12-12

### Fixed

- CHANGELOG 新版本段不再追加到文件末尾：原来靠「第一个 `## [版本]`」定位，首段是 `## Unreleased` 这种不带方括号的标题时定位失败就退化成追加到文件末；现在改成本地定位，插到已有版本段之前
- `## Unreleased` 有手写条目时直接采用为本版正文（不再调 LLM），发布后清空该段，不再把手写条目永远悬置在 Unreleased
- Release 正文为空不再发生：LLM 输出会把分类标题写成 `## Added`，`##` 在 CHANGELOG 里是版本段分隔符，于是版本段正文被括空、Release 正文跟着为空。现在生成后统一归整为 `###` 并丢弃空分类；打 tag 前再校验一次正文，空则拒绝发布
- 自动生成的变更不再混入别的 scope：git log 改用本 scope 最新 tag 作起点并按 scope 目录限定路径，不再用全仓最新 tag 扫全仓提交

## [0.12.0-alpha.2] - 2026-12-12

### Added

- skill 迁入 `assets/skills`，统一 `qtcloud-devops` 前缀（首级分发、code/submodule/test 子技能）
- 新增 `qtcloud-devops-deploy`：吸收静态站发布技能，覆盖 `deploy init/status/audit`

### Changed

- 测试去环境依赖：删环境敏感集成测试，意图下沉为 `validate_plan` 单测
- clippy `-D warnings` 全仓归零

### Fixed

- GitHub Release 按版本后缀标预发布：`-alpha`/`-beta`/`-rc` 版本自动带 `--prerelease`，不再需要手动 `gh release edit --prerelease`
- CHANGELOG 空版本段不再静默放过：版本段存在但正文为空时按待补处理，重新生成并就地回填；无新提交可生成时报错而不是写占位句；LLM 返回空内容拒写
- `validate_plan` 新增空版本段拦截：CHANGELOG 版本段为空时拒绝发布（之前只看版本号在不在）
- 版本一致性判断忽略构建号：`pubspec.yaml` 的 `version: 0.1.0+4` 与 tag `studio/v0.1.0` 视为同版，不再误报「版本冲突」（影响 `build status`、`release audit`、`publish` 预检）
- `deploy init` 生成的 workflow 三处止血：terraform 步骤注入云凭据（backend/provider 拿不到 key 直接 400）、变量名对齐 `providers.tf`、模板里 shell 变量误写成 Actions 表达式导致解析期失败

## [0.12.0-alpha.1] - 2026-12-10

### Breaking

- `release audit` 重写为历史发布合规对账：删除 `-v/--version` 参数，不再猜版本做发布预检，改为遍历历史 tag / GitHub Release / CHANGELOG / 契约 scope 判违规
- 删除 `release/precheck.rs`（原仅供 audit 使用）；发布预检语义归 `publish` 的 `validate_plan`

### Changed

- 新增 `gh::list_releases`（`gh api repos/*/releases`），审计全量对账 Release 唯一性、Draft 状态与 body 同步
- 审计分级：违规（❌）影响退出码；预发布登记不全仅警告（⚠）；无远程或 gh 不可用时 Release 对账跳过不判红
- `release publish` 预检新增工作区状态与远程仓库两项警告（不阻断）
- 聚合 `audit` 不再吞掉 release 审计失败，传播退出码

## [0.11.0] - 2026-07-16

### Breaking

- plan status/plan clean/plan doctor scope 参数从位置参数改为 --scope 命名参数
- `source status` 移除，替换为 `doctor status`（环境诊断）

### Added

- code audit --json：以 JSON 格式输出审计结果
- plan todo-from-audit：从审计 JSON 更新 TODO.md（### 代码审计 → #### MUST/SHOULD/MAY）
- plan roadmap-from-audit：从审计 JSON 自动生成 ROADMAP（按检查名聚合为战略目标）
- release publish 前后各跑一次 release status，展示发布前后状态
- `doctor status` 命令：检查外部工具链和命令状态（原 `source status`）
- `source::git::worktree`：stage_files / commit / is_clean 抽象

### Changed

- code.rs 拆分为 code/{mod,status,audit}.rs，按子命令组织
- collect_error_variants 提取 is_error_enum_declaration / extract_variant_name 纯函数（圈复杂度从 19 降至 ~8）
- docs/code/audit.md 同步至当前 9 项检查 + JSON 管道说明
- tag.rs → git_tag.rs，子模块扫描 → git_submodule.rs，gh.rs → platform/gh.rs
- contract.rs 拆分为 contract/{core,platform,source,scope,version,stage}.rs
- resolve_roadmap_path/resolve_roadmap_dir/resolve_plan_dir 合并为统一入口
- source/changelog.rs 反向依赖修复（release::normalize_version → contract::normalize_version）
- release publish 重构为三阶段架构：Plan（只读）→ Confirm → Execute（只写）
- publish.rs 中 git 操作改用 source::git::worktree，消除内联 std::process::Command

### Fixed

- `find_scope_by_path` 签名增加 repo_path 参数，消除路径坐标系歧义
- src/cli/ROADMAP.md 精简为战略级目标，细化规则与门禁对齐
- publish 的 Cargo.lock 未提交缺陷：仅在 config 实际变更时同步，且比较变更前后再 stage
- validate_plan 允许 config_updates 覆盖的版本差异

### Removed

- src/cli/ROADMAP.md 中过细的函数级条目，移至 TODO.md

## [0.10.2] - 2026-07-15

### Added

- 新增 release 模块重构规划文档及模块依赖图
- 新增 ROADMAP.md 并同步待办项

### Changed

- 重构 release 模块：完成四阶段重构，提取 util 子模块，将 detect 迁移至 source
- 将 git.rs 子模块扫描合并到 source/git.rs
- 用 toolkit 的 filter_latest_tag 替代手写逻辑，简化 status 模块实现并压缩测试样板
- 升级 CI 中 checkout/upload-artifact Action 版本以消除 Node.js 20 废弃警告
- 更新 release/publish.md 等文档以与实际代码状态一致

### Fixed

- 修复 tests/cli 中缺失 # ROADMAP header 及 gh_not_found 测试问题
- 修复 tests/code.rs 和 tests/cli.rs 中 category header 缺失的问题

### Removed

- 删除已完成的 TODO.md 和过时的 ROADMAP.md
- 删除旧模块 release/util 和 release/detect 文件

## [0.10.1] - 2026-07-15

### Added

- 新增 ReleaseStatus 结构体
- 新增 provider 样本（Go），参考 qtadmin 结构

### Changed

- 重构 release 模块：提升测试覆盖率至 99%，清理模块结构
- 以 Display trait 替代游离的 status_label 函数
- 规范化 prerelease 条目格式为 ### Added/Changed/Fixed
- 更新 quanttide-devops 依赖至 0.3.3

### Fixed

- 修复 collect_git_log 正确处理库级别的 NoNewCommits 错误

### Removed

- 移除 v0.8.3 过时的 CHANGELOG 条目

## [0.10.0] - 2026-07-07

### Added

- `plan audit` 命令：路径存在性检查、粒度达标检查、孤儿 ROADMAP 条目检查
- `plan doctor` / `plan edit`：ROADMAP + TODO 格式修复（规则修复 + LLM 修复）
- `plan clean` 同时清理 ROADMAP 和 TODO 已完成条目
- `code audit`：代码质量静态分析（import 计数、hotspot 检测）
- `build clean`、`build audit` 命令
- `release audit`：发布前预检审计（6+1 项检查）
- `test review` / `test audit`：质量审查命令
- 顶层 `audit` 命令：聚合 build/test/release 审计
- `help` 命令：按 stage 分组的快速导览
- CHANGELOG LLM 自动生成
- CATEGORIES 新增 `### Refactor` 支持
- `extract_line_paths` 支持 `:N` 行号后缀剥离
- 集成测试覆盖：plan audit、plan status、build audit

### Changed

- `code.rs` 合并为单文件
- `release audit` 拆分为独立模块
- `detect_all_languages` / `auto_detect_contract` / `infer_build_tool` 手写代码委托给 `quanttide-devops` 库
- `status_to` 重构：从 `writeln!` 改为 `push_str` + 多行字符串
- `collect_git_log` / `append_entry` / tag 操作统一为 `Changelog` API
- 升级 `quanttide-devops` 0.2.2 → 0.3.0
- `main()` 拆出 `dispatch()`（190 行 → 41 行）
- `git.rs` 长函数拆分：`scan_single_submodule`（117→54 行）等
- `plan_audit` 路径/粒度/孤儿检查各抽函数（126→52 行）
- `determine_submodule_status` 参数结构化（9 参数 → struct 传参）
- `release/publish.rs` 校验/构建/发布三步拆分（165→52 行）
- 测试覆盖 `contract.rs`、`release/audit.rs` 缺失测试
- 所有 🔴 MUST 级别代码质量问题已解决（10→0）
- 测试覆盖率 ≥ 80%

### Fixed

- `release publish` 从 monorepo root 执行误检测 scope
- `gh release create` 超时无重试
- `plan clean/status` scope 路径解析：无 contract 时只搜索 scope 子目录
- release 后主仓库子模组指针未自动更新
- CHANGELOG 生成：无新提交时（阶段晋级）自动生成占位条目而非报错
- LLM 调用前检查 `base_url` 非空
- `code audit` 移除非 actionable 的 hotspots 指标
- `code audit` 跳过自动生成的 codegen 文件

### Removed

- `test run` / `test clean`（本地测试清理由 cargo 管理）
- `code sync` / `git editor` 命令
- 未用依赖：`regex`、`uuid`

## [0.10.0-rc.2] - 2026-07-07

### Fixed

- 修复 release publish 中 stage promotion 时 CHANGELOG 生成的问题

### Added

- 在 TODO 中添加关于 release publish CHANGELOG 改进的条目

## [0.10.0-rc.1] - 2026-07-07

### Changed

- 阶段晋级：beta → rc，代码质量评审通过（🔴 MUST 清零），覆盖率 ≥ 80%

## [0.10.0-beta.8] - 2026-07-07

### Added

- 为计划审计、构建审计、计划状态等模块添加 CLI 集成测试和覆盖率测试

### Changed

- 对计划编辑功能进行批量清理与重构优化

## [0.10.0-beta.7] - 2026-07-07

### Fixed

- 修复计划审计工具中发现的问题
- 修正 ROADMAP 中 plan edit 与 plan doctor 的错误命名

### Changed

- 根据代码审查与手动审计结果更新 ROADMAP 和 TODO 文档
- 优化 v0.10.0 计划项，完善 TODO.md 内容
- 将 plan upgrade 内容合并至 v0.10.0 的 ROADMAP 与 TODO 中

## [0.10.0-beta.6] - 2026-07-07

### Added

- 新增对 GitHub 认证状态的检查，用于聚合状态判断

### Changed

- 将 `plan edit` 命令重命名为 `plan doctor`，并扩展其处理范围至 ROADMAP 和 TODO 文件
- 移除了代码中不必要的 `unwrap`/`expect` 密度检查

### Fixed

- 使用离线模式处理聚合状态，修复相关逻辑问题

## [0.10.0-beta.5] - 2026-07-06

### Fixed

- 使用 Git CLI 进行网络操作，修复发布流程中的相关问题

## [0.10.0-beta.4] - 2026-07-06

### Added

- 审计功能新增导入计数和热点检查

### Changed

- 在 AGENTS.md 和 audit.md 中记录 DevOps 与代码的边界

### Fixed

- 跳过生成的代码生成文件，避免审计误报
- 移除不可操作的代码热点指标

## [0.10.0-beta.3] - 2026-07-06

### Changed

- 整合 Git 模块与 release/util 相关工具，并扩展代码审计功能

## [0.10.0-beta.2] - 2026-07-06

### Fixed

- LLM 调用前检查 `llm_base_url` 和 `llm_model`，避免 API key 有值时默认 base URL 阻塞（涉及 plan edit、release changelog、release detect）

## [0.10.0-beta.1] - 2026-07-06

### Breaking

- `doctor` → `source`（`doctor status` 改为 `source status`，无向后兼容）
- `plan doctor` → `plan edit`
- `test review` → `test audit`
- `code sync` 移除
- `test run` / `test clean` 移除

### Added

- 新增 `audit` 命令（顶层聚合 build/test/release 审计）
- 新增 `build audit` / `build clean` — 构建配置审计、产物清理
- 新增 `test audit` — 测试覆盖率与错误变体覆盖审计
- 新增 `release audit` — 版本/配置/CHANGELOG/工作区/tag/远程/GH Release 6+1 项预检
- 新增 `plan audit` — ROADMAP vs TODO 关系审计
- 新增 `code audit` — TODO/FIXME 密度、语法检查
- 新增 `help` 命令 — 按 stage 分组快速导览
- 新增 `docs/architecture.md` — status/audit/action 三层架构文档

### Changed

- 升级 quanttide-devops 0.2.3 → 0.3.0（`latest_tag` 返回原始 tag + `latest_version` 标准化版本）
- `release publish` 内部预检使用 `release audit` 模块
- `parse_roadmap` 改用 toolkit 的 `RoadmapVersion`/`RoadmapChecklistItem` 数据模型
- `collect_git_log` / `append_entry` / tag 操作委托给 toolkit
- 代码总量减少 854 行

### Removed

- `code sync` / `git editor` — 组件同步功能移除
- `test run` / `test clean` — 测试执行功能移除
- 删除 `publish.rs` 中的死代码（重复的 `audit` 函数和 `AuditItem`）

### Fixed

- Issue #14：`release publish --force` 推送标签失败

## [0.10.0-alpha.2] - 2026-07-06

## [0.10.0-alpha.1] - 2026-07-06

### Added

- 新增 contract 模块，实现四维契约模型，支持自动推断 scope、版本检测和状态命令
- 新增 plan 命令（status/clean/doctor），支持 ROADMAP 状态诊断、自动清理和工具链检查
- 新增 release status / build status / test status 命令，支持多语言版本检测、覆盖率展示和 CI 状态
- 新增 code sync 支持 rebase 双向同步，以及 test run 的 Docker 容器执行
- 新增 release publish 的 --force 自动清理、--dry-run 和自动版本检测功能

### Changed

- 重构底层 Git 操作，使用 gix 和 git2 替代大量 CLI git 调用，提升性能和可测试性
- 重构命令结构，将 release、code、plan 等拆分为独立子命令模块，消除冗余代码
- 升级依赖 quanttide-devops 至 0.2.1，委托部分逻辑至 toolkit，清理手写实现
- 重构测试基础设施，提取共享测试工具，消除重复的 git_init/git_commit 样板代码
- 改进输出格式，println 改为 writeln 提升可测试性，优化模块文档和注释

### Fixed

- 修复多语言项目识别（pyproject.toml + Cargo.toml 共存）和配置文件版本检测逻辑
- 修复 plan clean 自动提交、doctor 非标准格式诊断、gix::Tree 多级路径查找等行为
- 修复 publish/release 相关幂等性问题（push_tag、create_release、create_tag 跳过重复）
- 修复 ensure_changelog 写入后自动提交、相对路径和版本格式匹配问题
- 修复并行测试竞争、缺失导入（如 RepoState）、ROADMAP 文件污染等编译和运行时错误

### Removed

- 删除旧的 detect_all_languages、auto_detect_contract 等手写代码，改用 scope.language 和 toolkit
- 删除 test_support.rs 和部分测试辅助函数，改用 git2 模拟替代 CLI git
- 删除冗余文档（default.md、contract.yaml 等）和过期配置（如旧版 contract.yaml 格式）
- 删除 cancel 命令（v0.4.0 起移除）和 prerelease tag 检查相关代码
- 删除死代码、不再需要的依赖（如 git2 在某次重构中被完全替换）和自动生成的 API 引用

## [0.9.3] - 2026-07-05

### Added

- 新增 `doctor` 命令，支持系统依赖检查、多语言开发工具检测（Python/Go/Flutter/Node/uv/dart/npx）及按项目语言过滤。
- 新增 `status` 命令，聚合所有二级状态（contract status、release status、code status 等），按生命周期排序输出。
- 新增 `contract` 模块，实现四维契约模型，支持自动推断 scope 及无文件时自动检测。
- 新增 `release status` 命令，支持多语言配置文件版本检测、GitHub Release 检测和按 scope 分组展示。
- 新增 `plan` 命令（status/clean/doctor）及 `contract status` 子命令。

### Changed

- 全面使用 `gix` 和 `git2` 库替代 CLI git 命令，提升性能和可靠性（包括 dirty/fetch/tag 操作等）。
- 重构 `push` 操作保持 CLI（因 git2 不支持非 bare 仓库），`tag` 操作改用 git2，并重构 `test run` 容器逻辑剥离到独立脚本。
- 重构 `doctor` 命令按工具链分组显示，提取共享测试工具消除重复，并采用 `writeln!` 提升可测试性。
- 重构 `code` 模块，拆分 `sync_to_parent`、`run_code` 等函数，消除 MUST 代码坏味。
- 版本检测和发布流程改进：`publish` 支持自动检测 prerelease、`--dry-run` 和 `--force` 自动清理已存在 tag/Release。

### Fixed

- 修复多语言项目识别（pyproject.toml + Cargo.toml 共存）和自动检测阈值引用问题。
- 修复 `ensure_changelog` 写入后自动提交、`git add` 使用相对路径以及 `extract_notes` 跳过格式问题。
- 修复 `push_tag` 和 `create_release` 的幂等性（远端已存在时跳过）。
- 修复覆盖率按语言分发（Rust/Python/Go/Dart/TS）以及无覆盖率报告时的提示生成。
- 修复 `gix::Tree::find_entry` 仅查单层 name 的问题，改用 `lookup_entry` 支持多级路径；修复 `dirty/fetch` 的 CLI 替代问题。

### Removed

- 移除 `test_support.rs`，用 git2 替代测试中的 CLI git 调用。
- 移除冗余 ARG 代理参数和 `--build-arg` 传递。
- 删除 `contract.yaml` 旧格式及 `default.md` 文档，清理旧格式解析代码。
- 移除死代码并收紧可见性，清理临时文件和过时文档。

## [0.9.3-alpha.4] - 2026-07-05

### Changed

- 全面重构 git 模块：`CommitHash` → `gix::ObjectId`，gix 替代 CLI 读操作，
  git2 替代 CLI 写操作
- 测试 `git_init`/`git_commit` 从 CLI 换成 git2，消除 7 份重复
- `parse_gitmodules` 手写解析 → `gix::submodule::File`
- `fmt_oid` 手写截断 → `gix::hash::Prefix`
- `today()` 从 `date` CLI → `jiff`
- `get_remote_repo` / `create_tag` / `delete_tag` 从 CLI → gix/git2

### Removed

- `git_output` 通用 CLI 封装函数删除（零调用）
- `test_support.rs` 删除（7 份 git2 内联替代共享模块）

## [0.9.3-alpha.3] - 2026-07-05

### Fixed

- `DetectResult` 移除未使用的 `scope` 和 `project_type` 字段，消除 dead_code warning
- `with_mock_env` 加全局锁串行化，消除 mock 测试 flaky 失败

## [0.9.3-alpha.2] - 2026-07-05

### Added

- release publish 命令 `-v` 参数变为可选，省略时自动检测版本；新增 `--dry-run` 选项用于预演发布流程。

### Changed

- 更新 ROADMAP 及相关文档，说明自动版本检测和 `--dry-run` 的使用方式。

## [0.9.3-alpha.1] - 2026-07-05

### Changed

- 修复 test run OOM: repo_path 限制到 crate 根，test/coverage 分离
- 修复 test status 误触发编译：改为读缓存
- 提升测试覆盖率至 86.7%（test.rs +85%、detect.rs +80%）
- 新增 test clean 子命令
- 新增性能/边界测试 45 个

## [0.9.2] - 2026-07-04

### Added

- 新增 `doctor` 命令，支持系统依赖检查和开发工具（Python/Go/Flutter/Node/dart/npx）检测，并按工具链分组显示。
- 新增 `plan` 命令，包含 status、clean、doctor 子命令，采用 LLM 优先架构并输出状态诊断。
- 新增 `contract` 模块，实现四维契约模型（语言汇总、自动推断 scope、platform 字段对齐），包括 contract status 命令。
- 新增 `test run` 命令，支持多语言覆盖率测试（Rust/Python/Go/Dart/TS），自动按语言分发报告。
- 新增 `release publish --force` 选项，自动清理已存在的 tag/Release 后重新发布；新增聚合状态命令 `status`。

### Changed

- 重构 publish API，简化参数（移除 `pre_release`），支持自动检测 prerelease 版本并合并 `stage` 命令。
- 重构代码模块为三子领域（code ↔ git ↔ release），拆分同步逻辑，提升可测试性和可维护性。
- 重构 doctor 输出，按工具链分组显示，并将 `println` 替换为 `writeln` 以支持测试。
- 重构 contract 模块，清理重复代码并委托 toolkit 库，`contract.yaml` 配置文件移至 `.quanttide/devops/`。
- 将 Python 包结构调整为 `packages/python/`，分离 Rust/Python 构建配置。

### Fixed

- 修复多语言项目识别问题，支持 `pyproject.toml` 与 `Cargo.toml` 共存时的自动检测。
- 修复 `plan clean` 命令不能自动提交的问题，以及 `plan status` 诊断输出的非标准格式提示。
- 修复发布相关命令的幂等性问题（`create_tag`/`create_release` 跳过已存在的 tag/release）。
- 修复覆盖率报告按语言分发不准确的问题，以及无覆盖率报告时提示生成命令。
- 修复 `gh-auth` 命令作为 `gh` 子条目并显示完整账户信息，增加登录状态检查。

### Removed

- 移除旧格式解析代码（OldContractYaml），全面采用四维架构新格式。
- 移除 `contract.yaml` 配置文件（已被自动检测机制完全覆盖）。
- 移除 `cancel` 命令及相关功能（已被 `publish --pre-release` 替代）。
- 移除 `build-prerelease` CI 工作流（整合到发布流程中）。
- 移除废弃的测试辅助模块和不再需要的文档文件（STATUS.md、TODO.md 等）。

## [0.9.1] - 2026-07-04

### Added

- release status 命令支持子模组计数

### Fixed

- release publish 命令自动同步 Cargo.lock

## [0.9.0] - 2026-07-04

### Added

- 新增 contract 模块，支持四维契约模型和自动推断 scope
- 新增 doctor 命令，检查系统依赖和开发工具（Python/Go/Flutter/Node），按项目语言过滤
- 新增 status 命令，聚合所有二级状态（code/release/contract）
- 新增 test run 命令，支持多语言测试和覆盖率
- 新增 release status 命令，支持多语言版本检测和 GitHub Release 检测

### Changed

- 重构 doctor 命令，按工具链分组显示，新增 uv/dart/npx 检测
- 重构 code 模块，拆分为 code↔git↔release 三子领域，API 重设计
- 重构 publish 命令，合并 stage 到 --pre-release，支持自动检测 prerelease
- 使用 quanttide-devops toolkit v0.1 替代本地实现，提升可测试性
- 优化 plan 命令，提取 print_progress 并采用 LLM-first 架构

### Fixed

- 修复 plan clean 自动提交问题
- 修复 auto_detect 阈值引用默认值而非硬编码
- 修复多语言项目识别（pyproject.toml + Cargo.toml 共存）
- 修复覆盖率按语言分发（Rust/Python/Go/Dart/TS）
- 修复 ensure_changelog git add 使用相对路径，以及多路径问题

### Removed

- 移除 cancel 命令
- 移除旧 contract 格式解析代码（OldContractYaml）
- 移除 test_support 模块和死代码，收紧可见性
- 删除 contract.yaml（auto-detect 已覆盖）
- 移除自动生成的 STATUS.md 和 TODO.md

## [0.8.4] - 2026-07-04

### Fixed

- publish 全流程幂等（push_tag 远端已存在时跳过）

## [0.8.3] - 2026-07-04

### Added

- contract 自动推断（无 contract.yaml 时扫描 src/* packages/* apps/* 自动生成 scope）
- monorepo 默认布局规范
- 文档：contract/ 模块文档（auto-detect、config、model、monorepo、scope、version）
- 教程：monorepo 入门

### Changed

- println → writeln(writer) 重构，提升可测试性
- repo_path() 自动查找 git 根目录，支持 monorepo 子目录运行

### Fixed

- release publish scope 子目录被当作独立 git 仓库的问题
- release publish 版本号更新时序（先更新、再检查）
- plan doctor/status/clean 多格式检测和级联清理
- contract.yaml 字段名与模型不匹配（platforms→platform, ci→pipeline）
- test status 重复加载 contract.yaml
- eprintln 暴露原始 OS 错误

### Removed

- 仓库中的 contract.yaml（auto-detect 已覆盖）

## [0.8.2] - 2026-07-03

### Added

- `plan doctor` 接入 LLM 修复（基于 `quanttide-agent`）
  - 规则修复：v 前缀、分类大小写、checkbox 格式
  - LLM 修复：复杂格式问题（`LLM_API_KEY` 已配置时自动触发）

### Fixed

- `plan doctor` 从只读验证改为实际修复

## [0.8.1] - 2026-07-02

### Fixed

- `is_version_line` 支持 `## [X.Y.Z] — 已发布` 等后缀格式
  - `plan status`：正确识别带后缀的版本标题
  - `plan clean`：正确清理带后缀的空版本标题
  - `plan doctor`：正确检测带后缀的 v 前缀问题

## [0.8.0] - 2026-07-02

### Added

- `plan status / clean / doctor` 三个子命令
  - status: 解析 ROADMAP.md 展示 scope 规划进度（95.64% 覆盖）
  - clean: 删除已完成条目，级联清理空分类/空版本
  - doctor: 只读格式验证（v 前缀、分类大小写、checkbox 格式）
- `contract status` 命令：查看四维契约完整配置
- `contract.rs` and `plan.rs` 输出函数重构为 `_to(writer)` 模式，支持测试

### Changed

- 整体测试覆盖率 87.44% 行 / 89.55% 函数
  - contract.rs: 90.98%
  - plan.rs: 95.64%

## [0.7.1] - 2026-07-02

### Changed

- 生产代码 `Command::new("git")` 全部替换为 git2 API
  - `git tag` / `git rev-list` / `git log` / `git status` / `git remote` 共 11 处
  - 新代码可被 llvm-cov 插桩追踪，不再被子进程屏蔽
- test.yaml 契约格式适配 toolkit v0.1.3（`sources` 复数、枚举小写、scope 映射格式）

### Added

- 纯函数提取：`parse_gh_run_list` / `check_command` / `test_command` 等 6 个
  - I/O 编排与逻辑分离，核心逻辑可单元测试
- `extract_kv` / `extract_json_version` / `extract_kv_yaml` 单元测试（15 个）
  - 发现并修复 `extract_json_version` 单行 JSON 返回 `None` 的 bug
- PATH mock 编排层测试（21 个）
  - `build status`: gh 6 场景（未安装/空/success/failure/cancelled/未知）+ cargo 2 场景
  - `test status`: cargo 2 场景
  - `release status`: 真实 git 3 场景 + gh release view 5 场景
  - `release publish`: gh release create 3 场景
- `contract.rs` version_status 错误回退测试（git 异常路径）
- 测试覆盖率：
  - llvm-cov 87.81% 行 / 90.75% 函数
  - contract.rs 100% 覆盖

### Fixed

- `extract_json_version` 行首匹配改为搜索匹配，支持单行 JSON

## [0.7.0] - 2026-07-02

### Added

- `contract.rs` 全面委托 `quanttide-devops` toolkit v0.1.1
  - 类型定义与 YAML 解析由 toolkit 统一管理
  - 删除 ~160 行重复代码
- `release/status.rs` 从 0% → 71% 行覆盖率
  - 提取 `collect_latest_tags` 纯函数 + 7 个单元测试
  - PATH mock 覆盖 `gh` 命令 + 3 个集成测试
- 全局测试覆盖率 80.20%（+7pp）
- 自举发布验证通过

### Changed

- `Registry` → `PublishTarget` 改名（消除与 toolkit 的命名冲突）
- `release status` 不再过滤 prerelease tag
  - 正确显示最新 tag（含 prerelease），而非最新稳定版
- `release/util.rs` validate_version/normalize_version 委托到 toolkit

### Fixed

- `release publish`: git add 使用 scope 相对路径而非裸文件名
  - 修复 `src/cli/Cargo.toml` 等 scoped 文件无法被 git add 的问题
- `test status`: parse_test_summary 改为累加而非覆盖
  - 修复多条 `test result:` 行时最后一条 doc-test `0 passed` 覆盖前面计数的问题
- `extract_json_version` 修复单行 JSON 解析 bug

## [0.7.0-rc.2] - 2026-07-02

### Changed

- contract.rs 全面委托 `quanttide-devops` toolkit v0.1.1
  - 删除 toolkit 已提供的 6 个函数（~160 行）
  - `Registry` → `PublishTarget` 改名
  - `release/status.rs` 从 0% → 71% 行覆盖率
- 提取 `collect_latest_tags` 纯函数并加 7 个单元测试
- `with_mock_cmd` PATH mock 覆盖 `gh` 命令，加 3 个集成测试

## [0.7.0-beta.4] - 2026-07-02

### Changed

- 重构评审通过，beta.4 为正式版候选

## [0.7.0-beta.3] - 2026-07-02

### Fixed

- `build status` CI 检查：workflow 名回退路径改为 `build-{scope}`（之前裸用 scope 名）
- `build status` CI 检查：number JSON 解析改用 `take_while(is_ascii_digit)`（修复 `#36}]` 脏数据）
- 提取 `resolve_workflow` 纯函数并加 4 个测试

## [0.7.0-beta.2] - 2026-07-02

### Added

- `build status` 版本检查：扫描 scope 下所有配置文件（Cargo.toml/pyproject.toml/package.json/pubspec.yaml）
- `release publish` 发布前预检所有配置文件版本一致

### Fixed

- `version_status()` 不再只检查 scope.language 对应的单一文件

## [0.7.0-beta.1] - 2026-07-02

### Added

- `build status` 命令：三路检查（CI/本地编译/版本一致性）
  - CI 状态：`gh run list --workflow`，支持 `ci_workflow` 配置
  - 本地编译：多语言语法校验（Rust/Python/Go/Dart/TS）
  - 版本一致：`contract::version_status()`
  - 工作区脏状态检测
- `test status` 命令：测试结果与覆盖率
  - 多语言测试运行（Rust/Python/Go/Dart/TS）
  - lcov/Cobertura 覆盖率解析
  - 阈值从契约读取（scope 级 → 全局默认）
- 四维契约模型（`contract` 模块）
  - Stages / Platforms / Sources / Scopes 四维架构
  - `scope_release()`、`scope_test_threshold()` 便捷函数
  - `find_scope_by_path()` 按路径自动匹配 scope
  - `ci_workflow` scope 字段

### Changed

- `release publish`/`release status` 改用 contract 模块替代手写 YAML 解析
- `contract.yaml` 从旧格式迁移到四维架构新格式
- 枚举重命名：按文件/工具/行为命名（如 `SourceType::Pyproject`）

### Removed

- 旧格式 YAML 解析代码（`OldContractYaml`）
- `validate` 模块（功能已合并至 contract/preflight）

## [0.6.1] - 2026-06-28

### Added

- `release status` 命令：按 scope 分组展示发布状态
  - GitHub Release 存在性和 body 同步检测
  - 多语言配置文件版本检测（Rust/Python/JS/Dart/Go）
  - scope→子目录映射（`.quanttide/devops/contract.yaml`）
  - 未发布提交按 scope 子目录过滤

### Fixed

- `extract_notes`: 同版本 `## [` 跳过，不同版本 `break`（修复吞 CHANGELOG bug）
- `publish`: 自动更新 `Cargo.toml`/`pyproject.toml` 版本号
- `publish`: 从 `contract.yaml` 解析 scope 子目录
- CHANGELOG 生成 prompt: 合并同类提交为概括性条目，用中文

### Changed

- 依赖更新（`quanttide-agent`）

### Fixed

- 修复 `release status` 命令的多项问题：按 scope 分组展示 tag 与未发布提交、子目录检查回退、配置文件检测优化、以 tag 为事实源等。
- 修复 `extract_notes` 对版本标题行的处理逻辑（跳过 `## [` 而非 break），并支持 `v` 前缀格式。
- 修复 `ensure_changelog` 跳过检查时同时兼容 `[0.1.0]` 和 `[v0.1.0]` 两种格式。

## [0.6.0] - 2026-06-26

### Added

- CHANGELOG 自动生成：`release publish` 内置 LLM 调用（`quanttide-agent` 库），
  CHANGELOG 缺失当前版本时自动从 git 提交记录生成
  - 环境变量 `LLM_API_KEY` 配置，未配置时降级为提示文本，不阻塞发布
  - 写入后自动 `git add + git commit`，确保标签包含 CHANGELOG 修改
  - 版本号自动 normalize（去掉 scope 和 `v` 前缀），与预检查格式一致

### Fixed

- `write_changelog` 版本号 normalize 后写入，与 `precheck_version_changelog` 搜索格式一致
- `ensure_changelog` 写入后自动提交，避免标签创建时遗漏 CHANGELOG 修改
- `pyproject.toml` 版本与 `Cargo.toml` 同步，修复 CI validate-version 失败

## [0.6.0-rc.3] - 2026-06-26

### Changed

- Bumped version to v0.6.0-rc.3.

## [0.6.0-rc.2] - 2026-06-26

### Fixed

- CHANGELOG 自动生成：版本号 normalize 后写入，与 precheck 搜索格式一致

## [0.6.0-rc.1] - 2026-06-26

### Added

- CHANGELOG 自动生成：`release publish` 内置 LLM 调用（`quanttide-agent`），
  CHANGELOG 缺失当前版本时自动从 git 提交记录生成
- `llm_changelog` 集成到发布流程，环境变量 `LLM_API_KEY` 配置
  - 未配置时降级为提示文本，不阻塞发布

## [0.5.0-rc.2] - 2026-06-10

### Fixed

- Cargo.toml / pyproject.toml 版本同步 rc 版本号，修复 CI version mismatch

## [0.5.0-rc.1] - 2026-06-10

测试 CI 构建与发布流程（build-cli → publish-crate / publish-pypi）。无功能变更。

## [0.5.1] - 2026-06-11

### Fixed

- `code sync` 改为双向同步：先 fetch + rebase 子模块远程更新，再 push 子模块、更新父指针、push 父仓库
- 父仓库 push 失败后自动回滚父仓库提交

## [0.5.0] - 2026-06-10

### Breaking

- 模块结构重构：`commands/` + `model/` → `code/` + `git/` + `release/` 三子领域
- 删除 `release stage` 命令，只保留 `release publish`
- 删除 `release retire`、`code retire`、`release status` 命令
- 删除 release 状态跟踪（`ReleaseStatus` 枚举、`FileStorage` journal 持久化）
  - `ReleaseStatus`、`ReleaseRecord`、`TransitionError` 移入 `packages/toolkit`
- `pub use git::submodule` 移除（外部引用需改为 `git::submodule::*`）
- `HealthIssue.status` 从 `SubmoduleStatus` 枚举改为 `String`
- `RepoState.parent_dirty` 字段移除

### Added

- `code::status()` 返回业务类型 `StatusReport`（`SyncStatus` 四态）
- `code::sync()` / `code::sync_all()` 封装 sync 原语
- `RepoState::scan_offline()` 支持跳过 fetch
- `SyncStatus::label()` 中文标签输出
- 测试覆盖率从 65.3% 提升至 77.85%

### Fixed

- `--offline` 标志实际生效
- `sync` 签名从 `repo.signature()` 读取，原子化三阶段，前序 fetch
- `python.rs` 绑定和语法错误修复
- `release publish` API 简化，移除 `--pre-release` 参数
- Cargo.toml / pyproject.toml 版本同步

### Changed

- `sync` 跳过 detached HEAD 和无远程场景
- `preflight.sh` 增加 `--features python` 验证

### Breaking

- 模块结构重构：`commands/` + `model/` → `code/` + `git/` + `release/` 三子领域
- 删除 `release stage` 命令，只保留 `release publish`
  - `code/`：业务层，纯抽象，不暴露 git 概念
  - `git/`：事实源底层，所有 git 操作
  - `release/`：发布子领域
- 删除 `release retire` 命令
- 删除 `code retire` 命令
- 删除 `release status` 命令
- 删除 release 状态跟踪（`ReleaseStatus` 枚举、`FileStorage` journal 持久化）
  - `ReleaseStatus`、`ReleaseRecord`、`TransitionError` 移入 `packages/toolkit`
- `pub use git::submodule` 移除（外部引用需改为 `git::submodule::*`）
- `HealthIssue.status` 从 `SubmoduleStatus` 枚举改为 `String`
- `RepoState.parent_dirty` 字段移除

### Added

- `code::status()` 返回业务类型 `StatusReport`（`SyncStatus` 四态：Synced/PendingPush/PendingPull/Conflict）
- `code::sync()` / `code::sync_all()` 封装 sync 原语
- `RepoState::scan_offline()` / `scan_with_options(offline)` 支持跳过 fetch
- `SyncStatus::label()` 中文标签输出
- 测试覆盖率从 65.3% 提升至 77.85%

### Fixed

- `--offline` 标志实际生效（跳过子模块 fetch）
- `sync` 提交作者从 `repo.signature()` 读取，替代硬编码 `"kse" <kse@local>`
- `sync` 三个阶段原子化：push_parent 失败时 revert parent commit
- `sync` 前先 fetch，确保远端状态最新
- `python.rs` `retire_submodule` 绑定移除、语法错误修复
- `release publish` API 简化：移除 `--pre-release` 参数，确认仅依赖 `-y`
- `src/cli/AGENTS.md` 同步更新 CLI 设计规则

### Changed

- `sync` 推送跳过 detached HEAD 和无远程场景
- `preflight.sh` 包含 `cargo build --features python` 验证

## [0.4.3] - 2026-05-25

### Fixed

- `release stage`/`release publish` 强制检查 CHANGELOG，缺失对应版本记录时拒绝执行

### Added

- 新增 6 个测试覆盖 CHANGELOG 拒绝场景（单元 + 集成 + CLI 子进程三层）
- `src/cli/AGENTS.md` 新建，与子模组级 AGENTS 拆分职责

## [0.4.2] - 2026-05-25

### Fixed

- `code status` fetch 子模块而非主仓库，确保 remote_head 实时

## [0.4.1] - 2026-05-25

### Fixed

- CLI 命令重组：`stage`/`publish`/`retire` 移入 `release` 子命令组
  - 旧：`qtcloud-devops stage -v ...`
  - 新：`qtcloud-devops release stage -v ...`
- `publish` 不再要求先 `stage`，正式版可直接发布
- `create_tag`、`create_release` 幂等（tag/Release 已存在时跳过）

## [0.4.1-rc.1] - 2026-05-25

## [0.4.0] - 2026-05-25

### Breaking

- `cancel` 命令移除
- `stage` 仅接受预发布版本（含 `-rc.N`、`-alpha.N` 等后缀）
- `stage` 改为推送 tag + 创建 GitHub Release

### Added

- `publish --registry <name>` 指定发布目标
- `code status --offline` 跳过 fetch
- CLI 集成测试（13 个）

### Fixed

- `code status` 先 fetch 再扫描，确保 remote_head 实时
- `sync` 输出改为单行聚合格式

### Changed

- `--dry-run` 下放到 `sync`/`retire` 子命令级别

## [0.4.0-rc.2] - 2026-05-25

### Breaking

- `cancel` 命令移除
- `stage` 仅接受预发布版本（含 `-rc.N`、`-alpha.N` 等后缀）
- `stage` 改为推送 tag（不再只是写 journal）

### Added

- `publish --registry <name>` 指定发布目标
- `code status --offline` 跳过 fetch
- CLI 集成测试（13 个）

### Fixed

- `code status` 先 fetch 再扫描，确保 remote_head 实时
- `sync` 输出改为单行聚合格式

### Changed

- `--dry-run` 下放到 `sync`/`retire` 子命令级别

## [0.3.4] - 2026-05-25

### Fixed

- `code status` Dirty 误判（ahead_count > 0 时不标 Dirty）
- `code status` 默认 fetch，确保 remote_head 实时
- `sync` 输出改为单行聚合格式

### Changed

- `--dry-run` 下放到 `code sync`/`code retire` 子命令级别
- `cancel` 标记为废弃（v0.4.0 将移除）

### Added

- `code status --offline` 跳过 fetch

## [0.3.3] - 2026-05-25（CI 失败，未发布）

## [0.3.2] - 2026-05-25

### Added

- `release status` 命令：从 journal 查询发布状态

### Changed

- `release-status` → `release status`（`Release` 子命令组）

### Fixed

- Python 构建修复：`python.rs` 适配新的 `model::code` 模块结构

## [0.3.1] - 2026-05-25（CI 失败，未发布）

## [0.3.0] - 2026-05-24

### Added

- 发布状态机：`stage` / `publish` / `cancel` / `retire` 四个命令（BREAKING）
- 事件溯源持久化：`.quanttide/devops/release-journal.jsonl` 追加写
- 多平台 CI 构建（Linux x86_64 / macOS arm64 / Windows x86_64）
- 发布 CI（build-cli → publish-crate + publish-pypi）
- `scripts/preflight.sh`、`scripts/validate-version.sh`、`scripts/validate-changelog.sh`
- 安装文档、发布教程、BUGS.md

### Changed

- 纯 Rust CLI，移除 Python 入口（BREAKING：`release --version` → `stage -v` + `publish -v`）
- PyPI 包降级为 native 库分发渠道
- `pyo3` 从无条件依赖改为 optional（`python` feature）
- Cargo.toml / pyproject.toml 构建配置分离
- `src/qtcloud_devops_cli/` → `packages/python/`
- AGENTS.md 补充发布纪律

### Fixed

- git 命令通过 `git -C <repo_path>` 执行，不再污染 CWD
- Windows 构建：添加 `build.rs` 链接 `advapi32`
- macOS 构建：`pyo3` optional 修复
- CI 版本校验：tag 版本正确比对 Cargo.toml + pyproject.toml

## [0.3.0-rc.8] - 2026-05-24

修复 crates.io license, PyPI dist path: --allow-dirty, maturin build direct（pyproject.toml 回到项目根目录），Windows 构建添加 build.rs。

## [0.3.0-rc.5] - 2026-05-24

修复 pyo3 无条件编译问题（macOS 构建失败），CI 重测。

## [0.3.0-rc.3] - 2026-05-24

重测 CI，移除 build 流程中的 `cargo test`，修复 pyo3 无条件编译问题。

## [0.3.0-rc.2] - 2026-05-24

重测 CI，移除 build 流程中的 `cargo test`。

## [0.3.0-rc.1] - 2026-05-24

测试 CI 构建与发布流程（build-cli → publish-crate / publish-pypi）。无功能变更。

完整变更日志待 v0.3.0 正式版补充。

## [0.2.3] - 2026-05-24

### Fixed

- CI: wheel 用 `--auditwheel skip` 构建，上传到 GitHub Release 作为附件
- CI: sdist 单独用 `uv build --sdist` 构建并发布到 PyPI
- 版本从 0.2.2 升到 0.2.3 绕过 PyPI 文件重名限制

## [0.2.2] - 2026-05-24

### Fixed

- CI: 改用 `PyO3/maturin-action@v1` 构建 wheel，支持 manylinux

## [0.2.1] - 2026-05-24

### Fixed

- 添加 `manylinux = "2_28"` 修复 PyPI 发布时 wheel 平台标签不被接受的问题

## [0.2.0] - 2026-05-24

Rust 原生子模块管理引擎（`code` 命令）。

### Added

- `code status` 命令：三路 commit 比对 + 7 种子模块状态分类，格式化表格输出
- `code sync` 命令：端到端子模块同步（推送子模块 → 更新父指针 → 推送父仓库）
- `code retire` 命令：自动化反注册（deinit + .gitmodules + index 清理）
- `code status` 输出 `parent_dirty` 字段，无子模块时退化到普通 git 状态检测
- Rust 64 个测试（48 单元 + 6 二进制 + 10 集成），Python 88 个测试
- 覆盖率（Python 94%, Rust 95.8%）记录到 STATUS.md
- 子模组管理文档 docs/code.md

### Changed

- Python 包名 `python` → `qtcloud_devops_cli`，native 模块改为 `._native` 子模块
- `app/` 目录重组为 `src/`，Rust 代码移至 `src/` 根目录
- `sync` 从只更新本地指针改为完整端到端同步（含 push）
- 测试目录分组：`tests/python/`、`tests/rust/`、`integrated_tests/`

### Fixed

- `code.py` sync/retire 函数改为 try/except 返回 dict（之前返回 None 导致 TypeError）
- `#[pymodule]` 函数名与 `module-name` 不匹配导致的 ImportError
- 子模块 orphaned 判定中 `merge_base` 无共同祖先时应为 orphaned

## [0.1.0] - 2026-05-22

CLI 接口重构与文档体系建立。

### Added

- `--tag-only` / `--release-only` 参数，支持分开执行 tag 和 GitHub Release
- 从 `git remote get-url origin` 自动检测 GitHub 仓库，移除 `--repo` 参数
- AGENTS.md CLI 设计规则固化
- README.md、docs/index.md、docs/commands.md、docs/low-level-api.md 文档体系

### Changed

- 默认行为：标签 + GitHub Release（之前仅标签）
- Tag 已存在时默认模式跳过 tag 创建继续发 release

### Fixed

- `--release-only` 预检查验证 tag 必须存在
- 默认模式预检查不再因 tag 已存在而拒绝

## [0.0.2] - 2026-05-21

### Fixed

- 版本号格式校验支持 scope 前缀（`cli/vX.Y.Z` / `python/vX.Y.Z`）
- CHANGELOG 版本提取逻辑修正，scope 前缀版本不再影响查询

### Added

- STATUS.md：记录工具已知盲区（依赖完整性、uv.lock 同步等）

## [0.0.1] - 2026-05-21

初始版本。

### Added

- `release` 命令：预检查、发布前确认、执行发布、验证、回滚全流程自动化
- `release --version/-V`：版本号参数
- `release --dry-run`：仅检查不执行
- `release -y`：跳过确认直接发布
