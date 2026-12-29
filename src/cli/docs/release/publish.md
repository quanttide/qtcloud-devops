# release 命令设计

## 定位

发布管理：版本检测、CHANGELOG 管理、发布记录登记、git tag / GitHub Release / CI 触发、发布合规审计。对应 DevOps 生命周期中的 **Release** 阶段。

发布事实源由契约 `sources.release.type` 决定：`tag`（默认）以 git tag + GitHub Release 为正本；`release` 以 provider 发布记录与版本账本为正本。

## 命令

```
qtcloud-devops release publish                       自动检测版本 + 发布
qtcloud-devops release publish -v cli/v0.10.0-rc.1   指定版本
qtcloud-devops release publish --dry-run              仅预览不执行
qtcloud-devops release publish -y                     跳过确认
qtcloud-devops release publish -f                     强制重新发布（tag 事实源）
qtcloud-devops release publish --registry crates      指定 CI 目标
qtcloud-devops release status                         查看发布状态（按契约事实源）
qtcloud-devops release status --remote                强制读 provider 账本
qtcloud-devops release audit                          发布合规审计（按契约事实源）
qtcloud-devops release audit --scope cli              按 scope 过滤审计
qtcloud-devops release audit --remote                 强制读 provider /release-audits
```

## 模块架构

```
release/
├── mod.rs         re-exports + 工具函数（tag/gh/release 操作、版本/scope 规范化）
├── publish.rs     发布主流程（按事实源分流、readiness 门禁、provider 登记 + workflow_dispatch）
├── audit.rs       发布合规审计（本地对账 / 远程 release-audits；含包元数据检查）
├── status.rs      发布状态查看（本地 / 远程账本）
├── remote.rs      provider 发布事实源客户端与模型（releases / ledger / release-audits）
├── detect.rs      版本自动检测（LLM + fallback heuristic）
└── (source/changelog.rs — CHANGELOG 生成与校验，位于外层 source 模块)
```

## release publish — 发布版本

### 执行流程

```
1. 确定版本号
   ├── 有 -v → 校验格式
   └── 无 -v → detect_version() 自动检测

2. 解析 scope（从版本号提取 scope 名，查契约得到子目录）

3. 构建发布计划
   ├── 配置文件版本号更新（Cargo.toml / pyproject.toml）
   ├── CHANGELOG 段落：
   │   ├── 本地已有非空版本段 → 不更新
   │   ├── 本地 ## Unreleased 有手写条目 → 直接采用
   │   ├── 本地缺失 → provider 账本 revision.notes，或 plan 条目按 category 分组生成
   │   └── 最后回退 git log + LLM
   └── 校验配置一致性与 CHANGELOG

4. release 事实源门禁
   └── GET .../ledger 校验 readiness（plan 完成 + revision / artifact / use-case）
       未就绪 → 阻断并列出缺失项

5. 用户确认（除非 -y）

6. 执行公共写操作
   ├── 写配置文件
   ├── cargo generate-lockfile 同步 Cargo.lock
   ├── 写入 CHANGELOG
   └── git add + commit

7. 按事实源发布
   ├── tag：创建 tag → 推送 → gh release create（预发布加 --prerelease）
   └── release：
       ├── POST /releases 登记 staged（repo / scope / version / notes / reported_by）
       └── gh workflow run <contract.scopes[].ci_workflow> --repo <owner/repo> -f version=<完整版本>
           （登记与触发失败仅告警，不阻断）
```

### 版本号格式

- 有 scope: `cli/v0.1.0`、`cli/v0.1.0-rc.1`
- 无 scope: `v0.1.0`、`v0.1.0-alpha.1`

### 自动版本检测逻辑

1. 读取契约 scope（或自动检测）
2. 获取该 scope 的最新 tag
3. 统计自最新 tag 以来的 commit 数
4. LLM 决策版本增量（major/minor/patch/prerelease）
5. LLM 不可用时用 fallback heuristic

### force 模式（-f）

仅 `tag` 事实源生效：清理已存在的 tag 和 GitHub Release 后重新发布。

### dry-run 模式

仅预览，不执行任何 git / config / provider 写操作。

## release status — 查看发布状态

- 默认（`tag` 正本）：逐 scope 展示本地 tag、未发布提交、CHANGELOG 一致性与发布阶段。
- `--remote` 或契约 `sources.release.type: release`：按 scope 取当前版本（本地最新 tag，其次配置版本）读 `GET .../ledger`，输出发布记录状态、`readiness`、计划进度、账本四件套。

### `ReleaseStatus` 枚举（本地视图）

| 变体 | 标签 | 含义 |
|------|------|------|
| `Unreleased` | 未发布 | scope 未匹配到 tag |
| `Latest` | 已是最新 | tag 存在，无未发布提交，CHANGELOG 一致 |
| `Pending` | 待发布 | 自 tag 以来有新提交 |
| `Inconsistent` | 版本冲突 | CHANGELOG 中缺失对应版本条目 |
| `Unknown` | 状态未知 | git 命令失败 |

## release audit — 发布合规审计

- 本地（`tag` 正本）：版本格式、Release 对账（`gh` 可选）、tag ↔ CHANGELOG、Release body、配置版本、包元数据完整性。
- 包元数据完整性按语言检查：Rust（`Cargo.toml`：`description` / `license` / `repository`）、Python（`pyproject.toml`：`description` / `readme`）、Dart（`pubspec.yaml`：`description` / `homepage`）。
- 远程（`release` 正本或 `--remote`）：读 `GET /release-audits?repo=&scope=`，逐条展示七项检查（`plan` / `revision` / `artifact` / `use_case` / `audit_test` / `audit_build` / `release_status`）。

## 公共 API

```rust
// publish
pub fn publish(
    version: Option<&str>,
    repo_path: &Path,
    yes: bool,
    force: bool,
    dry_run: bool,
    registry: Option<PublishTarget>,
) -> Result<(), Box<dyn std::error::Error>>

// audit
pub fn audit(repo_path: &Path, scope_filter: Option<&str>)
    -> Result<Vec<(String, Vec<AuditItem>)>, String>
pub fn audit_with(repo_path: &Path, scope_filter: Option<&str>, force_remote: bool)
    -> Result<Vec<(String, Vec<AuditItem>)>, String>

// status
pub fn status(repo_path: &Path)
pub fn status_with(repo_path: &Path, force_remote: bool)
pub fn collect_all(repo_path: &Path) -> Vec<ReleaseState>

// mod.rs 公共函数
pub fn validate_version(version: &str) -> bool
pub fn normalize_version(version: &str) -> String
pub fn scope_name_of(version: &str) -> String
pub fn provider_bare_version(version: &str) -> String
pub fn provider_release_version(version: &str) -> String
pub fn precheck_version_changelog(version: &str, changelog_path: &Path) -> Vec<String>
pub fn extract_notes(version: &str, changelog_path: &Path) -> Option<String>
pub fn get_remote_repo(repo_path: &Path) -> Option<String>
pub fn load_scopes_map(repo_path: &Path) -> HashMap<String, String>
pub fn get_latest_tags_by_scope(repo_path: &Path) -> Vec<(String, String)>
pub fn resolve_scope_dir(version: &str, repo_path: &Path) -> PathBuf
```
