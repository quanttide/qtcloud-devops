//! CHANGELOG 内容的生成与写入。
//!
//! 内容生成是 CLI 的事（要调 LLM），结构与落位规则在 `rules` 子模块——
//! 这里只做编排：取本 scope 的提交 → 规整模型输出 → 交给 `rules` 写盘。

use std::path::Path;

use quanttide_agent::{llm::CompleteOptions, Message, Settings, LLM};

mod rules;

pub use self::rules::Changelog;

use self::rules as lib_changelog;

#[derive(Debug, thiserror::Error)]
pub enum ChangelogError {
    #[error("I/O 错误: {0}")]
    Io(#[from] std::io::Error),
    #[error("git 操作失败: {0}")]
    Git(String),
    #[error("LLM 调用失败: {0}")]
    Llm(String),
    #[error("没有新的提交记录")]
    NoNewCommits,
    #[error("CHANGELOG 中 {0} 版本段为空且无新提交可生成，请手动补写内容")]
    EmptySection(String),
    #[error("{0}")]
    Lib(String),
}

impl From<lib_changelog::ChangelogError> for ChangelogError {
    fn from(e: lib_changelog::ChangelogError) -> Self {
        match e {
            lib_changelog::ChangelogError::Io(e) => ChangelogError::Io(e),
            lib_changelog::ChangelogError::Git(s)
            | lib_changelog::ChangelogError::File(s)
            | lib_changelog::ChangelogError::Parse(s) => ChangelogError::Lib(s),
        }
    }
}

/// 版本号对应的 scope 名（`cli/v0.1.0` → `Some("cli")`，`v0.1.0` → `None`）。
fn scope_of(version: &str) -> Option<String> {
    version
        .find('/')
        .map(|i| version[..i].to_string())
        .filter(|s| !s.is_empty())
}

/// 收集本 scope 自上次发布以来的提交。
///
/// 起点用**本 scope** 的最新 tag、日志按 scope 目录过滤，
/// 多 scope 仓不会把一个 scope 的提交写进另一个 scope 的变更。
fn collect_git_log(
    repo_path: &Path,
    scope_dir: &Path,
    scope: Option<&str>,
) -> Result<String, ChangelogError> {
    let tag = crate::source::git::tag::latest_tag(repo_path, scope.unwrap_or(""))
        .map_err(|e| ChangelogError::Lib(e.to_string()))?;
    let path_prefix = scope_dir
        .strip_prefix(repo_path)
        .ok()
        .filter(|p| !p.as_os_str().is_empty())
        .map(|p| p.to_string_lossy().to_string());
    let log =
        match lib_changelog::collect_git_log(repo_path, tag.as_deref(), path_prefix.as_deref()) {
            Ok(log) => log,
            Err(lib_changelog::ChangelogError::Git(msg)) if msg.contains("没有新的提交记录") =>
            {
                return Err(ChangelogError::NoNewCommits);
            }
            Err(e) => return Err(ChangelogError::from(e)),
        };
    if log.trim().is_empty() {
        return Err(ChangelogError::NoNewCommits);
    }
    Ok(log)
}

fn llm_changelog(git_log: &str, version: &str) -> Result<String, ChangelogError> {
    let hint = lib_changelog::build_changelog_prompt(git_log, version);
    let settings = Settings::from_env();
    if settings.llm_api_key.is_empty() || settings.llm_base_url.is_empty() {
        return Err(ChangelogError::Llm(format!(
            "LLM 未配置（LLM_API_KEY 未设置）。请将以下文本发送给 AI 生成 CHANGELOG：\n\n{hint}"
        )));
    }
    let llm = LLM::new(
        &settings.llm_model,
        &settings.llm_base_url,
        &settings.llm_api_key,
    );
    let messages = vec![
        Message::new("system", "你是一个帮助生成 CHANGELOG 的助手。将 git 提交记录按 Added / Changed / Fixed / Removed 分类并合并为概括性条目，用中文描述。不要逐条罗列 commit message。输出格式：分类标题用三个 \"#\"（如 `### Added`），下面跟 `- 条目`；没有条目的分类直接不写；不要输出版本头部（二级标题）和日期。"),
        Message::new("user", &hint),
    ];
    let response = llm
        .complete(&messages, CompleteOptions::default())
        .map_err(|e| ChangelogError::Llm(format!("LLM 调用失败: {}", e)))?;
    let content = lib_changelog::normalize_generated_content(&response.content);
    if content.is_empty() {
        return Err(ChangelogError::Llm(format!(
            "LLM 返回空内容，写入会产生空版本段。请手动补写，或以以下文本重新生成：\n\n{hint}"
        )));
    }
    Ok(content)
}

/// 读取本地 CHANGELOG 的 `## Unreleased` 正文（非空时返回）。
pub fn unreleased_content(scope_dir: &Path) -> Option<String> {
    lib_changelog::unreleased_body(&scope_dir.join("CHANGELOG.md"))
}

/// 只读地生成 CHANGELOG 内容（不写盘），供 Plan 阶段使用。
///
/// 返回 `Some(content)` 表示需要写入新条目，`None` 表示版本已有非空条目无需修改。
/// - 版本段存在但正文为空时视为「待补」，照样重新生成
/// - `## Unreleased` 有手写条目时直接采用，不再让模型生成一份
pub fn generate_changelog_content(
    repo_path: &Path,
    scope_dir: &Path,
    version: &str,
) -> Result<Option<String>, ChangelogError> {
    let changelog_path = scope_dir.join("CHANGELOG.md");
    let ver = crate::contract::normalize_version(version);
    let mut empty_section = false;
    if changelog_path.exists() {
        if let Ok(cl) = Changelog::from_path(&changelog_path) {
            match cl.release_notes(&ver) {
                Some(notes) if !notes.trim().is_empty() => return Ok(None),
                Some(_) => empty_section = true,
                None => {}
            }
        }
        if let Some(body) = lib_changelog::unreleased_body(&changelog_path) {
            return Ok(Some(body));
        }
    }
    let git_log = match collect_git_log(repo_path, scope_dir, scope_of(version).as_deref()) {
        Ok(log) => log,
        Err(ChangelogError::NoNewCommits) if empty_section => {
            // 空段所在提交就是最新 tag，无新提交可生成，不能拿占位句把空段填上
            return Err(ChangelogError::EmptySection(ver));
        }
        Err(ChangelogError::NoNewCommits) => {
            // 无新提交时，仍允许预发布阶段晋级（如 beta.8 → rc.1）
            return Ok(Some(format!("阶段晋级至 {}", version)));
        }
        Err(e) => return Err(e),
    };
    llm_changelog(&git_log, version).map(Some)
}

/// 将 CHANGELOG 内容写入文件并返回相对路径，仅供 Execute 阶段使用。
pub fn write_changelog_content(
    repo_path: &Path,
    scope_dir: &Path,
    version: &str,
    content: &str,
) -> Result<Option<String>, ChangelogError> {
    let changelog_path = scope_dir.join("CHANGELOG.md");
    if !lib_changelog::append_entry(&changelog_path, version, content)? {
        return Ok(None);
    }
    let rel = changelog_path
        .strip_prefix(repo_path)
        .unwrap_or(&changelog_path)
        .to_str()
        .unwrap_or("CHANGELOG.md")
        .to_string();
    Ok(Some(rel))
}

/// （已废弃）生成 CHANGELOG 并直接写入文件。请改用 `generate_changelog_content` + `write_changelog_content`。
pub fn ensure_changelog(
    repo_path: &Path,
    scope_dir: &Path,
    version: &str,
) -> Result<Option<String>, ChangelogError> {
    let content = generate_changelog_content(repo_path, scope_dir, version)?;
    match content {
        Some(c) => write_changelog_content(repo_path, scope_dir, version, &c),
        None => Ok(None),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn git_init(path: &Path) {
        let repo = git2::Repository::init(path).unwrap();
        let mut cfg = repo.config().unwrap();
        cfg.set_str("user.email", "t@t").unwrap();
        cfg.set_str("user.name", "t").unwrap();
    }

    fn git_commit(path: &Path, msg: &str) {
        std::fs::write(path.join("f"), msg).unwrap();
        let repo = git2::Repository::open(path).unwrap();
        let mut index = repo.index().unwrap();
        index.add_path(Path::new("f")).unwrap();
        index.write().unwrap();
        let tree_id = index.write_tree().unwrap();
        let tree = repo.find_tree(tree_id).unwrap();
        let sig = repo.signature().unwrap();
        let parent = repo.head().and_then(|h| h.peel_to_commit()).ok();
        let parents: Vec<&git2::Commit> = parent.iter().collect();
        repo.commit(Some("HEAD"), &sig, &sig, msg, &tree, &parents)
            .unwrap();
    }

    fn git_cmd(dir: &Path, args: &[&str]) {
        std::process::Command::new("git")
            .args(args)
            .current_dir(dir)
            .output()
            .unwrap();
    }

    #[test]
    fn test_collect_git_log_with_commits() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "feat: add foo");
        git_commit(d.path(), "fix: bar");
        let log = collect_git_log(d.path(), d.path(), None).unwrap();
        assert!(log.contains("feat: add foo"));
    }

    #[test]
    fn test_collect_git_log_excludes_other_scopes() {
        let d = tempfile::tempdir().unwrap();
        let root = d.path();
        std::fs::create_dir_all(root.join("src/cli")).unwrap();
        std::fs::create_dir_all(root.join("src/studio")).unwrap();
        git_init(root);
        git_commit(root, "init");
        for t in ["cli/v0.1.0", "studio/v0.1.0"] {
            git_cmd(root, &["tag", t]);
        }
        std::fs::write(root.join("src/studio/pubspec.yaml"), "x").unwrap();
        git_cmd(root, &["add", "."]);
        git_cmd(root, &["commit", "-m", "feat(studio): studio 页面改版"]);
        std::fs::write(root.join("src/cli/main.rs"), "// x").unwrap();
        git_cmd(root, &["add", "."]);
        git_cmd(root, &["commit", "-m", "fix(cli): 修一个 CLI 缺陷"]);

        let log = collect_git_log(root, &root.join("src/cli"), Some("cli")).unwrap();
        assert!(log.contains("fix(cli)"), "应包含本 scope 的提交: {log}");
        assert!(!log.contains("studio"), "不应混入别的 scope: {log}");
    }

    #[test]
    fn test_collect_git_log_uses_scope_tag() {
        let d = tempfile::tempdir().unwrap();
        let root = d.path();
        std::fs::create_dir_all(root.join("src/cli")).unwrap();
        git_init(root);
        git_commit(root, "init");
        for t in ["cli/v0.1.0", "studio/v0.9.0"] {
            git_cmd(root, &["tag", t]);
        }
        std::fs::write(root.join("src/cli/main.rs"), "// later").unwrap();
        git_cmd(root, &["add", "."]);
        git_cmd(root, &["commit", "-m", "fix(cli): 后续修复"]);

        let log = collect_git_log(root, &root.join("src/cli"), Some("cli")).unwrap();
        assert!(log.contains("后续修复"), "应以 cli/v0.1.0 为起点: {log}");
    }

    #[test]
    fn test_generate_changelog_skips_filled_section() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        std::fs::write(d.path().join("CHANGELOG.md"), "## [0.1.0]\n\n- 已写\n").unwrap();
        assert!(generate_changelog_content(d.path(), d.path(), "v0.1.0")
            .unwrap()
            .is_none());
    }

    #[test]
    fn test_generate_changelog_uses_unreleased_body() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        std::fs::write(
            d.path().join("CHANGELOG.md"),
            "# CHANGELOG\n\n## Unreleased\n\n### Fixed\n- 手写条目\n\n## [0.1.0] - 2026-12-01\n\n- 旧\n",
        )
        .unwrap();
        let got = generate_changelog_content(d.path(), d.path(), "v0.2.0").unwrap();
        assert_eq!(got.as_deref(), Some("### Fixed\n- 手写条目"));
    }

    #[test]
    fn test_generate_changelog_regenerates_empty_section() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        git_cmd(d.path(), &["tag", "v0.1.0"]);
        std::fs::write(d.path().join("CHANGELOG.md"), "## [0.1.0]\n\n").unwrap();
        match generate_changelog_content(d.path(), d.path(), "v0.1.0") {
            Err(ChangelogError::EmptySection(v)) => assert_eq!(v, "0.1.0"),
            other => panic!("预期 EmptySection，得到 {:?}", other.map(|o| o.is_some())),
        }
    }

    #[test]
    fn test_write_changelog_places_section_on_top() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(
            &path,
            "# CHANGELOG\n\n## Unreleased\n\n- 待发\n\n## [0.1.0] - 2026-12-01\n\n- 旧\n",
        )
        .unwrap();
        let rel = write_changelog_content(d.path(), d.path(), "v0.2.0", "### Fixed\n- 修复")
            .unwrap()
            .unwrap();
        assert_eq!(rel, "CHANGELOG.md");
        let raw = std::fs::read_to_string(&path).unwrap();
        assert!(
            raw.find("## [0.2.0]").unwrap() < raw.find("## [0.1.0]").unwrap(),
            "版本段应在旧版本之前: {raw}"
        );
    }

    #[test]
    fn test_write_changelog_fills_empty_section() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(&path, "# CHANGELOG\n\n## [0.1.0] - 2026-01-01\n").unwrap();
        write_changelog_content(d.path(), d.path(), "v0.1.0", "### Added\n- 新东西")
            .unwrap()
            .unwrap();
        let raw = std::fs::read_to_string(&path).unwrap();
        assert!(raw.contains("### Added\n- 新东西"), "{raw}");
    }

    #[test]
    fn test_write_changelog_moves_unreleased_entries_up() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(
            &path,
            "# CHANGELOG\n\n## Unreleased\n\n### Fixed\n- 手写条目\n\n## [0.1.0] - 2026-12-01\n\n- 旧\n",
        )
        .unwrap();
        let content = generate_changelog_content(d.path(), d.path(), "v0.2.0")
            .unwrap()
            .unwrap();
        write_changelog_content(d.path(), d.path(), "v0.2.0", &content)
            .unwrap()
            .unwrap();
        let raw = std::fs::read_to_string(&path).unwrap();
        let cl = Changelog::from_path(&path).unwrap();
        assert!(cl.release_notes("0.2.0").unwrap().contains("手写条目"));
        assert_eq!(cl.release_notes("Unreleased").unwrap_or("").trim(), "");
        assert!(
            raw.find("## [0.2.0]").unwrap() < raw.find("## [0.1.0]").unwrap(),
            "版本段应在旧版本之前: {raw}"
        );
    }

    #[test]
    fn test_write_changelog_creates_file() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        assert!(write_changelog_content(d.path(), d.path(), "v0.1.0", "content").is_ok());
        let content = std::fs::read_to_string(d.path().join("CHANGELOG.md")).unwrap();
        assert!(content.contains("## [0.1.0]"));
    }

    #[test]
    fn test_ensure_changelog_skips_if_exists() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("CHANGELOG.md"),
            "# Changelog\n\n## [0.1.0]\n\ncontent\n",
        )
        .unwrap();
        assert!(ensure_changelog(d.path(), d.path(), "v0.1.0").is_ok());
    }

    #[test]
    fn test_ensure_changelog_no_git_log() {
        let d = tempfile::tempdir().unwrap();
        assert!(ensure_changelog(d.path(), d.path(), "v0.1.0").is_err());
    }
}
