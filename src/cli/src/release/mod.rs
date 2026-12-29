mod audit;
mod detect;
mod plan;
mod publish;
pub(crate) mod remote;
mod status;

pub use crate::platform::gh::{check_gh_installed, create_release, delete_release};
pub use crate::source::changelog::{
    ensure_changelog, generate_changelog_content, write_changelog_content, ChangelogError,
};
pub use crate::source::git::tag::{
    create_tag, delete_local_tag, delete_remote_tag, push_tag, rollback_tag,
};
pub use crate::source::git::{
    git, git_check, is_git_repo, is_working_tree_dirty, ref_exists, rev_list_count,
};
pub use audit::{audit, audit_with, AuditItem};
pub use detect::DetectError;
pub use publish::publish;
pub use status::{collect_all, status, status_with, ReleaseState, ReleaseStatus};

// ═══════════════════════════════════════════════════════════════════════
// 业务逻辑（保留在 mod.rs）
// ═══════════════════════════════════════════════════════════════════════

use crate::source::git::tag::{filter_latest_tag, filter_tags_by_scope, GixTagSource, TagSource};
use std::path::Path;

#[derive(Debug, Clone, Copy, PartialEq, Eq, clap::ValueEnum)]
pub enum PublishTarget {
    PyPI,
    PubDev,
    Crates,
}

pub fn validate_version(version: &str) -> bool {
    crate::contract::validate_version(version)
}

pub fn normalize_version(version: &str) -> String {
    crate::contract::normalize_version(version)
}

/// 版本号中的 scope 名：`cli/v0.12.0` → `"cli"`，无前缀 → `"root"`。
pub fn scope_name_of(version: &str) -> String {
    version
        .split_once('/')
        .map(|(scope, _)| scope.trim().to_string())
        .filter(|s| !s.is_empty())
        .unwrap_or_else(|| "root".to_string())
}

/// provider registry / ledger 使用的裸版本号（带 `v` 前缀、不带 scope 前缀）。
///
/// `cli/v0.12.0-beta.5` → `v0.12.0-beta.5`；`v0.12.0` → `v0.12.0`。
pub fn provider_bare_version(version: &str) -> String {
    format!("v{}", normalize_version(version))
}

/// provider release 记录使用的版本键：非 root scope 带 scope 前缀，root 不带。
///
/// `cli/v0.12.0-beta.5` → `cli/v0.12.0-beta.5`；`v0.12.0` → `v0.12.0`。
pub fn provider_release_version(version: &str) -> String {
    let bare = provider_bare_version(version);
    match version.split_once('/') {
        Some((scope, _)) if !scope.trim().is_empty() => format!("{}/{}", scope.trim(), bare),
        _ => bare,
    }
}

/// 契约选定的发布事实源（`sources.release.type`，缺省 `tag`）。
pub(crate) fn release_source_type(repo_path: &Path) -> crate::contract::ReleaseSourceType {
    crate::contract::load(repo_path).sources.release.source_type
}

/// 判断版本号是否为预发布版（`v1.0.0-alpha.1`、`cli/v1.0.0-rc.2`）。
///
/// 先取 scope 前缀后的版本段解析 semver；解析失败时退化为看是否带 `-` 后缀。
pub fn is_prerelease(version: &str) -> bool {
    let bare = version.rsplit('/').next().unwrap_or(version);
    let bare = bare.strip_prefix('v').unwrap_or(bare);
    match semver::Version::parse(bare) {
        Ok(v) => !v.pre.is_empty(),
        Err(_) => bare.contains('-'),
    }
}

pub fn precheck_version_changelog(version: &str, changelog_path: &Path) -> Vec<String> {
    let mut errors = Vec::new();
    if !crate::contract::validate_version(version) {
        errors.push(format!("版本号格式错误: {}", version));
    }
    if changelog_path.exists() {
        let ver = normalize_version(version);
        if let Ok(cl) = crate::source::changelog::Changelog::from_path(changelog_path) {
            match cl.release_notes(&ver) {
                None => errors.push(format!("CHANGELOG.md 未找到 {} 版本记录", ver)),
                Some(notes) if notes.trim().is_empty() => {
                    errors.push(format!("CHANGELOG.md 中 {} 版本段为空", ver))
                }
                Some(_) => {}
            }
        }
    } else {
        errors.push(format!("CHANGELOG.md 不存在: {}", changelog_path.display()));
    }
    errors
}

pub fn extract_notes(version: &str, changelog_path: &Path) -> Option<String> {
    let ver = crate::contract::normalize_version(version);
    let cl = crate::source::changelog::Changelog::from_path(changelog_path).ok()?;
    cl.release_notes(&ver).map(|s| s.to_string())
}

pub fn confirm_release(version: &str, yes: bool) -> bool {
    if yes {
        return true;
    }
    use std::io::Write;
    println!("\n发布版本: {}", version);
    print!("确认发布? (y/N): ");
    std::io::stdout().flush().ok();
    let mut input = String::new();
    std::io::stdin().read_line(&mut input).ok();
    input.trim().to_lowercase() == "y" || input.trim().to_lowercase() == "yes"
}

/// 从配置文件加载 scope 名称到路径的映射。
///
/// 确保 `root` scope 始终存在，即使配置文件中未定义。
pub fn load_scopes_map(repo_path: &Path) -> std::collections::HashMap<String, String> {
    let mut map: std::collections::HashMap<String, String> =
        crate::contract::load_scopes(repo_path)
            .into_iter()
            .map(|s| (s.name, s.dir))
            .collect();
    if !map.contains_key("root") {
        map.insert("root".to_string(), "".to_string());
    }
    map
}

/// 获取每个 scope 的最新 semver 标签。
///
/// 遍历仓库所有标签，按 `scope/version` 格式（或根 scope 的纯版本号）分组，
/// 每组取语义版本最大的标签。返回 `(scope, 最新标签)` 列表。
pub fn get_latest_tags_by_scope(repo_path: &Path) -> Vec<(String, String)> {
    let source = GixTagSource::new(repo_path);
    let all = match source.all_tags() {
        Ok(t) => t,
        Err(_) => return vec![],
    };
    let mut result = Vec::new();
    let mut seen: Vec<String> = Vec::new();
    for tag in &all {
        let scope = if let Some(slash) = tag.find('/') {
            tag[..slash].to_string()
        } else {
            "root".to_string()
        };
        if seen.contains(&scope) {
            continue;
        }
        seen.push(scope.clone());
        let latest = if scope == "root" {
            filter_latest_tag(&all, "")
        } else {
            let scoped = filter_tags_by_scope(&all, &scope);
            filter_latest_tag(&scoped, &scope)
        };
        if let Some(t) = latest {
            result.push((scope, t));
        }
    }
    result
}

/// 从 version 字符串提取 scope，查契约得到子目录。
pub fn resolve_scope_dir(version: &str, repo_path: &Path) -> std::path::PathBuf {
    let scope_name = if version.contains('/') {
        version.split('/').next().unwrap_or("")
    } else {
        "root"
    };
    if scope_name == "root" || scope_name.is_empty() {
        return repo_path.to_path_buf();
    }
    let scopes = crate::contract::load_scopes(repo_path);
    if let Some(s) = scopes.iter().find(|s| s.name == scope_name) {
        let d = repo_path.join(&s.dir);
        if d.exists() {
            return d;
        }
    }
    let d = repo_path.join(scope_name);
    if d.is_dir() {
        d
    } else {
        repo_path.to_path_buf()
    }
}

/// 查询 remote origin 的 GitHub 仓库标识。
pub fn get_remote_repo(repo_path: &Path) -> Option<String> {
    let repo = gix::open(repo_path).ok()?;
    let remote = repo.find_remote("origin").ok()?;
    let url = remote.url(gix::remote::Direction::Fetch)?;
    parse_github_repo(url.to_string().as_str())
}

pub fn parse_github_repo(url: &str) -> Option<String> {
    let after = url.split("github.com").nth(1)?;
    let path = after
        .strip_prefix('/')
        .or_else(|| after.strip_prefix(':'))?;
    let repo = path.strip_suffix(".git").unwrap_or(path);
    if repo.is_empty() || repo.contains('/') && repo.split('/').next_back()?.is_empty() {
        return None;
    }
    Some(repo.to_string())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_scope_name_and_provider_versions() {
        assert_eq!(scope_name_of("cli/v0.12.0-beta.5"), "cli");
        assert_eq!(scope_name_of("v0.12.0"), "root");
        assert_eq!(
            provider_bare_version("cli/v0.12.0-beta.5"),
            "v0.12.0-beta.5"
        );
        assert_eq!(provider_bare_version("v0.12.0"), "v0.12.0");
        assert_eq!(
            provider_release_version("cli/v0.12.0-beta.5"),
            "cli/v0.12.0-beta.5"
        );
        assert_eq!(provider_release_version("v0.12.0"), "v0.12.0");
    }

    #[test]
    fn test_extract_notes_found() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("C.md"), "## [1.0.0]\n\ncontent").unwrap();
        assert!(extract_notes("v1.0.0", &d.path().join("C.md")).is_some());
    }
    #[test]
    fn test_extract_notes_not_found() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("C.md"), "## [1.0.0]\n\ncontent").unwrap();
        assert!(extract_notes("v2.0.0", &d.path().join("C.md")).is_none());
    }
    #[test]
    fn test_extract_notes() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("C.md"),
            "# Changelog\n\n## [1.0.0] - 2026-06-26\n\n### Added\n- feature\n",
        )
        .unwrap();
        let notes = extract_notes("v1.0.0", &d.path().join("C.md")).unwrap_or_default();
        assert!(notes.contains("### Added"));
        assert!(notes.contains("- feature"));
    }
    #[test]
    fn test_extract_notes_with_v_prefix_marker() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("C.md"), "## [v1.0.0]\n\ncontent line").unwrap();
        let notes = extract_notes("v1.0.0", &d.path().join("C.md")).unwrap_or_default();
        assert!(notes.contains("content line"));
    }
    #[test]
    fn test_extract_notes_next_version_stops() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("C.md"),
            "## [1.0.0]\n\ncontent\n## [2.0.0]\n\nnext\n",
        )
        .unwrap();
        let notes = extract_notes("v1.0.0", &d.path().join("C.md")).unwrap();
        assert!(notes.contains("content"));
        assert!(!notes.contains("next"));
    }
    #[test]
    fn test_precheck_changelog_with_v_prefix_marker() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("C.md"), "## [v1.0.0]\n\ncontent\n").unwrap();
        assert!(precheck_version_changelog("v1.0.0", &d.path().join("C.md")).is_empty());
    }
    #[test]
    fn test_precheck_changelog_empty_section_rejected() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("C.md"), "## [1.0.0]\n\n   \n").unwrap();
        assert!(precheck_version_changelog("v1.0.0", &d.path().join("C.md"))
            .iter()
            .any(|e| e.contains("版本段为空")));
    }
    #[test]
    fn test_is_prerelease() {
        assert!(is_prerelease("v1.0.0-alpha.1"));
        assert!(is_prerelease("cli/v0.12.0-beta.3"));
        assert!(!is_prerelease("v1.0.0"));
        assert!(!is_prerelease("provider/v0.1.1"));
    }
    #[test]
    fn test_confirm_release_yes_flag() {
        assert!(confirm_release("v1.0.0", true));
    }
    #[test]
    fn test_precheck_changelog_no_errors() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("C.md"), "## [1.0.0]\n\ncontent").unwrap();
        assert!(precheck_version_changelog("v1.0.0", &d.path().join("C.md")).is_empty());
    }
    #[test]
    fn test_precheck_changelog_missing_entry() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("C.md"), "## [1.0.0]\n\ncontent").unwrap();
        assert!(precheck_version_changelog("v2.0.0", &d.path().join("C.md"))
            .iter()
            .any(|e| e.contains("未找到")));
    }
    #[test]
    fn test_precheck_changelog_file_not_found() {
        let d = tempfile::tempdir().unwrap();
        assert!(precheck_version_changelog("v1.0.0", &d.path().join("N.md"))
            .iter()
            .any(|e| e.contains("不存在")));
    }
    #[test]
    fn test_precheck_changelog_version_invalid() {
        let d = tempfile::tempdir().unwrap();
        assert!(precheck_version_changelog("bad", &d.path().join("C.md"))
            .iter()
            .any(|e| e.contains("格式错误")));
    }
    #[test]
    fn test_publish_target_debug() {
        assert_eq!(format!("{:?}", PublishTarget::PyPI), "PyPI");
    }
    #[test]
    fn test_publish_target_clone_eq() {
        assert_eq!(PublishTarget::PyPI, PublishTarget::PyPI);
    }
    #[test]
    fn test_get_remote_repo_no_git_repo() {
        assert_eq!(get_remote_repo(tempfile::tempdir().unwrap().path()), None);
    }
    #[test]
    fn test_get_remote_repo_in_git_without_remote() {
        let d = tempfile::tempdir().unwrap();
        std::process::Command::new("git")
            .args(["init", "-b", "main"])
            .current_dir(d.path())
            .output()
            .unwrap();
        assert_eq!(get_remote_repo(d.path()), None);
    }
    #[test]
    fn test_resolve_scope_dir_auto_detected() {
        let d = tempfile::tempdir().unwrap();
        let scope_dir = d.path().join("packages/cli");
        std::fs::create_dir_all(&scope_dir).unwrap();
        std::fs::write(
            scope_dir.join("Cargo.toml"),
            "[package]\nname = \"cli\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        let resolved = resolve_scope_dir("cli/v0.1.0", d.path());
        assert!(
            resolved.ends_with("packages/cli"),
            "预期以 packages/cli 结尾，但得到: {:?}",
            resolved
        );
    }
}
