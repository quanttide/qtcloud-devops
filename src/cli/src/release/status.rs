//! 发布状态查询
//!
//! 提供查看仓库当前发布状态的能力：按 scope（组件）列出最新标签、
//! 未发布提交数、CHANGELOG 版本一致性和发布生命周期阶段。
//!
//! 状态枚举 [`ReleaseStatus`] 和状态快照 [`ReleaseState`] 定义在
//! `crate::stage::release`（v0.12.0-beta.3 起内化自 quanttide-devops toolkit）。
//! 本模块的 [`collect_all`] 组合 scope 配置、git 标签、CHANGELOG 检查等逻辑，
//! 产出各 scope 的 [`ReleaseState`] 快照。

use std::path::Path;

use crate::contract::ReleaseSourceType;
use crate::provider::ProviderClient;

pub use crate::stage::release::{ReleaseState, ReleaseStatus};

/// 收集仓库中所有 scope 的发布状态。
pub fn collect_all(repo_path: &Path) -> Vec<ReleaseState> {
    let scopes_map = super::load_scopes_map(repo_path);
    let latest_tags = super::get_latest_tags_by_scope(repo_path);
    let mut states = collect_tagged_states(repo_path, &latest_tags);
    states.extend(collect_untagged_states(&scopes_map, &latest_tags));
    states
}

fn collect_tagged_states(repo_path: &Path, latest_tags: &[(String, String)]) -> Vec<ReleaseState> {
    let mut states = Vec::new();
    for (scope, tag) in latest_tags {
        let scope_dir = super::resolve_scope_dir(tag, repo_path);
        let scope_path = scope_dir
            .strip_prefix(repo_path)
            .map(|p| p.to_string_lossy().to_string())
            .unwrap_or_else(|_| ".".into());
        let version_consistent = check_changelog_consistency(&scope_dir.join("CHANGELOG.md"), tag);
        let (status, pending_commits) = match count_unreleased_in_dir(repo_path, tag, &scope_dir) {
            None => (ReleaseStatus::Unknown, 0),
            Some(n) if version_consistent == Some(false) => (ReleaseStatus::Inconsistent, n),
            Some(n) if n > 0 => (ReleaseStatus::Pending, n),
            Some(n) => (ReleaseStatus::Latest, n),
        };
        let mut builder = ReleaseState::builder()
            .status(status)
            .scope(scope.clone())
            .scope_path(scope_path)
            .current_version(tag.clone())
            .pending_commits(pending_commits);
        if let Some(vc) = version_consistent {
            builder = builder.version_consistent(vc);
        }
        states.push(builder.build());
    }
    states
}

fn collect_untagged_states(
    scopes_map: &std::collections::HashMap<String, String>,
    latest_tags: &[(String, String)],
) -> Vec<ReleaseState> {
    let tagged_scopes: std::collections::HashSet<&str> =
        latest_tags.iter().map(|(s, _)| s.as_str()).collect();
    let mut states = Vec::new();
    for (scope, dir) in scopes_map {
        if !tagged_scopes.contains(scope.as_str()) {
            states.push(
                ReleaseState::builder()
                    .status(ReleaseStatus::Unreleased)
                    .scope(scope.clone())
                    .scope_path(if scope == "root" {
                        "".to_string()
                    } else {
                        dir.clone()
                    })
                    .build(),
            );
        }
    }
    states
}

fn check_changelog_consistency(changelog_path: &Path, tag: &str) -> Option<bool> {
    if !changelog_path.exists() {
        return Some(false);
    }
    match crate::source::changelog::Changelog::from_path(changelog_path) {
        Ok(cl) => {
            let ver = super::normalize_version(tag);
            Some(cl.contains_version(&ver))
        }
        Err(_) => None,
    }
}

/// 打印发布状态到标准输出。
///
/// 委托给 [`status_to`]，忽略 I/O 错误。
pub fn status(repo_path: &Path) {
    let mut stdout = std::io::stdout();
    status_to(&mut stdout, repo_path).ok();
}

/// 向指定 writer 写入发布状态报告。
///
/// 调用 [`collect_all`] 获取数据后格式化输出。
///
/// # 输出格式
///
/// ```text
/// 发布状态
/// ────────────────────────────────────────
///   [qtcloud-core]
///     状态:         待发布
///     路径:         apps/qtcloud-core
///     最新标签:     v2.1.0
///     未发布提交:   3
///     变更日志:     CHANGELOG.md
///     版本一致:     是
///
///   [root]
///     状态:         已是最新
///     路径:         .
///     最新标签:     v5.0.0
///     未发布提交:   0
///     变更日志:     CHANGELOG.md
///     版本一致:     是
/// ```
pub fn status_to(writer: &mut impl std::io::Write, repo_path: &Path) -> std::io::Result<()> {
    let states = collect_all(repo_path);

    writeln!(writer, "发布状态")?;
    writeln!(writer, "{}", "─".repeat(40))?;

    for s in &states {
        write!(writer, "{}", s)?;
    }

    Ok(())
}

/// 按契约 `sources.release.type` 选择发布状态正本；`--remote` 可强制读 provider 账本。
pub fn status_with(repo_path: &Path, force_remote: bool) {
    if force_remote || super::release_source_type(repo_path) == ReleaseSourceType::Release {
        let client = ProviderClient::from_env();
        let rows = collect_remote_states(repo_path, &client);
        let mut stdout = std::io::stdout();
        render_remote_status_to(&mut stdout, &rows).ok();
    } else {
        status(repo_path);
    }
}

/// 远程账本发布状态行。
#[derive(Debug, Clone)]
pub struct RemoteReleaseState {
    pub scope: String,
    pub version: String,
    pub ledger: Option<super::remote::Ledger>,
    pub error: Option<String>,
}

/// 收集各 scope 当前版本在 provider 账本中的状态。
///
/// 版本取本地最新 tag（优先）或配置文件中声明的版本，再换算为 provider 裸版本。
pub(crate) fn collect_remote_states(
    repo_path: &Path,
    client: &ProviderClient,
) -> Vec<RemoteReleaseState> {
    let scopes_map = super::load_scopes_map(repo_path);
    let latest_tags: std::collections::HashMap<String, String> =
        super::get_latest_tags_by_scope(repo_path)
            .into_iter()
            .collect();
    let repo = crate::plan::resolve_repo(None, repo_path);

    let mut names: Vec<String> = scopes_map.keys().cloned().collect();
    names.sort();

    names
        .into_iter()
        .map(|scope| {
            let dir = scopes_map.get(&scope).cloned().unwrap_or_default();
            let scope_dir = if dir.is_empty() || dir == "." {
                repo_path.to_path_buf()
            } else {
                repo_path.join(&dir)
            };
            let raw_version = latest_tags.get(&scope).cloned().or_else(|| {
                crate::source::config_file::read_config_versions(&scope_dir)
                    .into_iter()
                    .find_map(|(_, v)| v)
            });
            let version = match raw_version {
                Some(v) => super::provider_bare_version(&v),
                None => {
                    return RemoteReleaseState {
                        scope,
                        version: "(无)".into(),
                        ledger: None,
                        error: Some("无本地 tag 且配置未声明版本".into()),
                    };
                }
            };
            match super::remote::fetch_ledger(client, &repo, &scope, &version) {
                Ok(ledger) => RemoteReleaseState {
                    scope,
                    version,
                    ledger: Some(ledger),
                    error: None,
                },
                Err(e) => RemoteReleaseState {
                    scope,
                    version,
                    ledger: None,
                    error: Some(format!("{}", e)),
                },
            }
        })
        .collect()
}

/// 向 writer 渲染远程账本发布状态。
pub(crate) fn render_remote_status_to(
    writer: &mut impl std::io::Write,
    rows: &[RemoteReleaseState],
) -> std::io::Result<()> {
    writeln!(writer, "发布状态（provider 账本）")?;
    writeln!(writer, "{}", "─".repeat(40))?;

    for row in rows {
        writeln!(writer, "  [{}] {}", row.scope, row.version)?;
        if let Some(err) = &row.error {
            writeln!(writer, "    错误:         {}", err)?;
            continue;
        }
        let ledger = match &row.ledger {
            Some(l) => l,
            None => continue,
        };
        let release_status = ledger
            .release
            .as_ref()
            .map(|r| r.status.as_str())
            .unwrap_or("—");
        writeln!(writer, "    发布记录:     {}", release_status)?;
        if ledger.readiness.ready {
            writeln!(writer, "    发布就绪:     是")?;
        } else {
            let missing = if ledger.readiness.missing.is_empty() {
                "未知".to_string()
            } else {
                ledger.readiness.missing.join(", ")
            };
            writeln!(writer, "    发布就绪:     否（缺少 {}）", missing)?;
        }
        let progress = ledger
            .plan
            .as_ref()
            .map(|p| {
                let (done, total) = match &p.progress {
                    Some(pr) => (pr.done, pr.total),
                    None => {
                        let total = p.items.len() as u32;
                        let done = p.items.iter().filter(|i| i.done).count() as u32;
                        (done, total)
                    }
                };
                format!("{}/{}", done, total)
            })
            .unwrap_or_else(|| "—".to_string());
        writeln!(writer, "    计划进度:     {}", progress)?;
        writeln!(
            writer,
            "    账本:         plan {} · revision {} · artifact {} · use-case {}",
            yes_no(ledger.plan.is_some()),
            yes_no(ledger.revision.is_some()),
            yes_no(ledger.artifact.is_some()),
            yes_no(ledger.use_case.is_some()),
        )?;
    }
    Ok(())
}

fn yes_no(present: bool) -> &'static str {
    if present {
        "✓"
    } else {
        "✗"
    }
}

/// 统计 scope 目录中自指定标签以来的未发布提交数。
///
/// 返回 `Some(n)` 表示成功，`None` 表示 git 命令失败。
/// 在 `repo_path` 主仓库中用 `git rev-list --count tag..HEAD -- scope_dir` 统计。
fn count_unreleased_in_dir(repo_path: &Path, tag: &str, scope_dir: &Path) -> Option<usize> {
    let rel = scope_dir.strip_prefix(repo_path).unwrap_or(scope_dir);
    let rel_str = rel.to_string_lossy().trim_start_matches('/').to_string();
    let path_filter = if rel_str.is_empty() || rel_str == "." {
        None
    } else {
        Some(rel_str.as_str())
    };
    crate::source::git::rev_list_count(repo_path, tag, path_filter)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn sample_ledger(ready: bool, missing: Vec<String>) -> super::super::remote::Ledger {
        super::super::remote::Ledger {
            repo: "r".into(),
            scope: "cli".into(),
            version: "v0.12.0-beta.5".into(),
            prerelease: true,
            plan: Some(super::super::remote::LedgerPlan {
                items: vec![super::super::remote::LedgerPlanItem {
                    title: "x".into(),
                    category: "added".into(),
                    done: true,
                }],
                progress: Some(super::super::remote::PlanProgress { done: 1, total: 1 }),
            }),
            revision: None,
            artifact: Some(serde_json::json!({})),
            use_case: None,
            release: Some(super::super::remote::ReleaseRecord {
                status: "staged".into(),
                ..Default::default()
            }),
            readiness: super::super::remote::Readiness { ready, missing },
        }
    }

    #[test]
    fn test_render_remote_status_ready_and_missing() {
        let rows = vec![RemoteReleaseState {
            scope: "cli".into(),
            version: "v0.12.0-beta.5".into(),
            ledger: Some(sample_ledger(false, vec!["revision".into()])),
            error: None,
        }];
        let mut out = Vec::new();
        render_remote_status_to(&mut out, &rows).unwrap();
        let s = String::from_utf8(out).unwrap();
        assert!(s.contains("发布状态（provider 账本）"));
        assert!(s.contains("发布记录:     staged"));
        assert!(s.contains("发布就绪:     否（缺少 revision）"));
        assert!(s.contains("计划进度:     1/1"));
        assert!(s.contains("plan ✓"));
        assert!(s.contains("revision ✗"));
    }

    #[test]
    fn test_render_remote_status_error_row() {
        let rows = vec![RemoteReleaseState {
            scope: "cli".into(),
            version: "v1.0.0".into(),
            ledger: None,
            error: Some("404".into()),
        }];
        let mut out = Vec::new();
        render_remote_status_to(&mut out, &rows).unwrap();
        let s = String::from_utf8(out).unwrap();
        assert!(s.contains("[cli] v1.0.0"));
        assert!(s.contains("404"));
    }

    #[test]
    fn test_get_latest_tags_semver_v10_greater_than_v9() {
        let d = tempfile::tempdir().unwrap();
        git_init_test(d.path());
        git_tag_test(d.path(), "v9.0.0");
        git_tag_test(d.path(), "v10.0.0");
        let tags = super::super::get_latest_tags_by_scope(d.path());
        assert_eq!(tags.len(), 1);
        assert_eq!(tags[0].1, "v10.0.0", "v10.0.0 应在 v9.0.0 之前");
    }

    // ── 测试辅助 ────────────────────────────────────────────────

    // ── ReleaseStatus ──────────────────────────────────────────

    fn git_init_test(path: &Path) {
        std::process::Command::new("git")
            .args(["init", "-b", "main"])
            .current_dir(path)
            .output()
            .unwrap();
        std::process::Command::new("git")
            .args(["config", "user.email", "t@t"])
            .current_dir(path)
            .output()
            .unwrap();
        std::process::Command::new("git")
            .args(["config", "user.name", "t"])
            .current_dir(path)
            .output()
            .unwrap();
        std::fs::write(path.join("f"), "").unwrap();
        std::process::Command::new("git")
            .args(["add", "."])
            .current_dir(path)
            .output()
            .unwrap();
        std::process::Command::new("git")
            .args(["commit", "-m", "init"])
            .current_dir(path)
            .output()
            .unwrap();
    }

    fn git_tag_test(path: &Path, tag: &str) {
        std::process::Command::new("git")
            .args(["-C", path.to_str().unwrap(), "tag", tag])
            .output()
            .unwrap();
    }

    // ── is_git_repo ───────────────────────────────────────────

    #[test]
    fn test_status_to_output() {
        let d = tempfile::tempdir().unwrap();
        git_init_test(d.path());
        git_tag_test(d.path(), "v1.0.0");
        std::fs::write(
            d.path().join("CHANGELOG.md"),
            "# Changelog\n\n## [1.0.0]\n\ncontent\n",
        )
        .unwrap();

        let mut buf = Vec::new();
        let result = status_to(&mut buf, d.path());
        assert!(result.is_ok(), "status_to 应成功: {:?}", result);
        let out = String::from_utf8_lossy(&buf);
        assert!(out.contains("发布状态"), "应包含标题");
        assert!(out.contains("v1.0.0"), "应包含 tag 信息");
        assert!(out.contains("已是最新"), "CHANGELOG 一致时应为 Latest");
        assert!(out.contains("版本一致:     是"), "应显示版本一致性");
    }

    // ── Inconsistent ───────────────────────────────────────────────

    #[test]
    fn test_collect_all_inconsistent_when_changelog_mismatch() {
        let d = tempfile::tempdir().unwrap();
        git_init_test(d.path());
        git_tag_test(d.path(), "v1.0.0");
        std::fs::write(d.path().join("CHANGELOG.md"), "# Changelog\n\n## [0.9.0]\n").unwrap();

        let states = collect_all(d.path());
        assert_eq!(states.len(), 1);
        assert_eq!(states[0].status, ReleaseStatus::Inconsistent);
        assert_eq!(states[0].version_consistent, Some(false));
        assert_eq!(states[0].scope, "root");
    }

    // ── status_to edge cases ─────────────────────────────────────

    #[test]
    fn test_status_to_no_tags() {
        let d = tempfile::tempdir().unwrap();
        git_init_test(d.path());
        let mut buf = Vec::new();
        let result = status_to(&mut buf, d.path());
        assert!(result.is_ok());
        let out = String::from_utf8_lossy(&buf);
        assert!(out.contains("未发布"), "无 tag 的 scope 应显示 未发布");
    }

    #[test]
    fn test_status_to_non_git_dir() {
        let d = tempfile::tempdir().unwrap();
        let mut buf = Vec::new();
        let result = status_to(&mut buf, d.path());
        assert!(result.is_ok());
        let out = String::from_utf8_lossy(&buf);
        assert!(out.contains("未发布"), "非 git 目录的 scope 应显示 未发布");
    }

    // ── collect_all: Pending ───────────────────────────────────────

    #[test]
    fn test_collect_all_pending() {
        let d = tempfile::tempdir().unwrap();
        git_init_test(d.path());
        std::process::Command::new("git")
            .args(["tag", "v1.0.0"])
            .current_dir(d.path())
            .output()
            .unwrap();
        // 新提交
        std::fs::write(d.path().join("g"), "").unwrap();
        std::process::Command::new("git")
            .args(["add", "."])
            .current_dir(d.path())
            .output()
            .unwrap();
        std::process::Command::new("git")
            .args(["commit", "-m", "post-release"])
            .current_dir(d.path())
            .output()
            .unwrap();
        std::fs::write(
            d.path().join("CHANGELOG.md"),
            "# Changelog\n\n## [1.0.0]\n\ncontent\n",
        )
        .unwrap();

        let states = collect_all(d.path());
        assert_eq!(states.len(), 1);
        assert_eq!(states[0].status, ReleaseStatus::Pending);
        assert_eq!(states[0].pending_commits, 1);
    }

    // ── collect_all: tag 无 CHANGELOG → Inconsistent ──────────────

    #[test]
    fn test_collect_all_no_changelog() {
        let d = tempfile::tempdir().unwrap();
        git_init_test(d.path());
        std::process::Command::new("git")
            .args(["tag", "v1.0.0"])
            .current_dir(d.path())
            .output()
            .unwrap();
        // 不创建 CHANGELOG.md

        let states = collect_all(d.path());
        assert_eq!(states.len(), 1);
        assert_eq!(states[0].status, ReleaseStatus::Inconsistent);
        assert_eq!(states[0].version_consistent, Some(false));
    }

    // ── status() 便捷函数 ─────────────────────────────────────────

    #[test]
    fn test_status_function_does_not_panic() {
        let d = tempfile::tempdir().unwrap();
        git_init_test(d.path());
        // 无 tag，不 panic 即可
        status(d.path());
    }

    // ── collect_all: 多 scope + Unreleased ───────────────────────

    #[test]
    fn test_collect_all_multiple_scopes() {
        let d = tempfile::tempdir().unwrap();
        git_init_test(d.path());
        // 创建第二个 scope 目录（按仓库结构自动推断 scope）
        std::fs::create_dir_all(d.path().join("packages/lib")).unwrap();
        std::fs::write(
            d.path().join("packages/lib/Cargo.toml"),
            "[package]\nname = \"lib\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();

        // 给 cli scope 打 tag
        std::process::Command::new("git")
            .args(["tag", "cli/v0.1.0"])
            .current_dir(d.path())
            .output()
            .unwrap();
        std::fs::write(
            d.path().join("CHANGELOG.md"),
            "# Changelog\n\n## [0.1.0]\n\ncontent\n",
        )
        .unwrap();

        let states = collect_all(d.path());
        // root + cli + lib = 3 个 scope
        assert!(
            states.iter().any(|s| s.scope == "root"),
            "应包含 root scope"
        );
        // cli 有 tag → Latest, lib、root 无 tag → Unreleased
        assert_eq!(states.len(), 3);
        let cli = states.iter().find(|s| s.scope == "cli").unwrap();
        assert_eq!(cli.status, ReleaseStatus::Latest);
        let root = states.iter().find(|s| s.scope == "root").unwrap();
        assert_eq!(root.status, ReleaseStatus::Unreleased);
        let lib = states.iter().find(|s| s.scope == "lib").unwrap();
        assert_eq!(lib.status, ReleaseStatus::Unreleased);
        assert!(lib.current_version.is_none());
    }

    // ── status_to: Inconsistent 渲染 ──────────────────────────────

    #[test]
    fn test_status_to_with_inconsistent() {
        let d = tempfile::tempdir().unwrap();
        git_init_test(d.path());
        std::process::Command::new("git")
            .args(["tag", "v1.0.0"])
            .current_dir(d.path())
            .output()
            .unwrap();
        // 不匹配的 CHANGELOG → Inconsistent
        std::fs::write(
            d.path().join("CHANGELOG.md"),
            "# Changelog\n\n## [0.9.0]\n\nold\n",
        )
        .unwrap();

        let mut buf = Vec::new();
        status_to(&mut buf, d.path()).unwrap();
        let out = String::from_utf8_lossy(&buf);
        assert!(out.contains("版本冲突"), "Inconsistent 应显示 版本冲突");
        assert!(out.contains("版本一致:     否"), "应显示 版本一致: 否");
    }

    // ── count_unreleased_in_dir: 子目录 scope ────────────────────

    #[test]
    fn test_collect_all_subdir_scope() {
        let d = tempfile::tempdir().unwrap();
        git_init_test(d.path());
        // scope 目录 = repo 子目录（非 git 仓库）
        std::fs::create_dir_all(d.path().join("apps/core")).unwrap();
        // 在该子目录中放一个文件触发 path filter
        std::fs::write(d.path().join("apps/core/main.rs"), "fn main() {}").unwrap();
        std::process::Command::new("git")
            .args(["add", "."])
            .current_dir(d.path())
            .output()
            .unwrap();
        std::process::Command::new("git")
            .args(["commit", "-m", "add core"])
            .current_dir(d.path())
            .output()
            .unwrap();
        // 注意：这个提交在 tag 之前，所以 pending_commits = 0
        // scope 级别的 tag
        std::process::Command::new("git")
            .args(["tag", "core/v1.0.0"])
            .current_dir(d.path())
            .output()
            .unwrap();
        // 子目录 scope 的 CHANGELOG
        std::fs::create_dir_all(d.path().join("apps/core")).unwrap();
        std::fs::write(
            d.path().join("apps/core/CHANGELOG.md"),
            "# Changelog\n\n## [1.0.0]\n\ncontent\n",
        )
        .unwrap();

        // 按仓库结构自动推断 scope
        std::fs::write(
            d.path().join("apps/core/Cargo.toml"),
            "[package]\nname = \"core\"\nversion = \"1.0.0\"\n",
        )
        .unwrap();

        let states = collect_all(d.path());
        let core = states.iter().find(|s| s.scope == "core").unwrap();
        assert_eq!(core.status, ReleaseStatus::Latest);
        assert_eq!(core.scope_path, "apps/core");
    }

    // ── CHANGELOG 解析失败 → version_consistent = None ───────────

    #[test]
    fn test_collect_all_unparseable_changelog() {
        let d = tempfile::tempdir().unwrap();
        git_init_test(d.path());
        std::process::Command::new("git")
            .args(["tag", "v1.0.0"])
            .current_dir(d.path())
            .output()
            .unwrap();
        // 空文件 → Changelog::from_path 返回 Err
        std::fs::write(d.path().join("CHANGELOG.md"), "").unwrap();

        let states = collect_all(d.path());
        assert_eq!(states[0].version_consistent, None);
        // version_consistent 不确定时不降级为 Inconsistent，保持 Latest
        assert_eq!(states[0].status, ReleaseStatus::Latest);
    }
}
