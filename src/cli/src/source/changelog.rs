use std::path::Path;

use quanttide_agent::{llm::CompleteOptions, Message, Settings, LLM};
use quanttide_devops::source::changelog::{self as lib_changelog, Changelog};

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

fn collect_git_log(repo_path: &Path) -> Result<String, ChangelogError> {
    let tag = get_latest_tag(repo_path);
    let result = lib_changelog::collect_git_log(repo_path, tag.as_deref());
    match result {
        Ok(log) if log.is_empty() => Err(ChangelogError::NoNewCommits),
        Ok(log) => Ok(log),
        Err(e) => {
            let msg = e.to_string();
            if msg.contains("没有新的提交") {
                Err(ChangelogError::NoNewCommits)
            } else {
                Err(ChangelogError::from(e))
            }
        }
    }
}

fn get_latest_tag(repo_path: &Path) -> Option<String> {
    // 尝试所有 scope，取最新 tag（raw）
    use quanttide_devops::source::git::tag::{GixTagSource, TagSource};
    let source = GixTagSource::new(repo_path);
    let all = source.all_tags().ok()?;
    let by_semver = |t: &str| quanttide_devops::source::git::tag::parse_semver_tag(t);
    all.iter()
        .max_by(|a, b| by_semver(a).cmp(&by_semver(b)))
        .cloned()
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
        Message::new("system", "你是一个帮助生成 CHANGELOG 的助手。将 git 提交记录按 Added / Changed / Fixed / Removed 分类并合并为概括性条目，用中文描述。不要逐条罗列 commit message。只输出分类后的条目内容，不要输出版本头部（## 行）和日期。"),
        Message::new("user", &hint),
    ];
    let response = llm
        .complete(&messages, CompleteOptions::default())
        .map_err(|e| ChangelogError::Llm(format!("LLM 调用失败: {}", e)))?;
    let content = response.content.trim().to_string();
    if content.is_empty() {
        return Err(ChangelogError::Llm(format!(
            "LLM 返回空内容，写入会产生空版本段。请手动补写，或以以下文本重新生成：\n\n{hint}"
        )));
    }
    Ok(content)
}

/// 只读地生成 CHANGELOG 内容（不写盘），供 Plan 阶段使用。
///
/// 返回 `Some(content)` 表示需要写入新条目，`None` 表示版本已有非空条目无需修改。
/// 版本段存在但正文为空时视为「待补」，照样重新生成，不让空段就这么过审。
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
    }
    let git_log = match collect_git_log(repo_path) {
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
///
/// 版本段不存在时追加新条目；版本段已存在但正文为空时回填正文。
pub fn write_changelog_content(
    repo_path: &Path,
    scope_dir: &Path,
    version: &str,
    content: &str,
) -> Result<Option<String>, ChangelogError> {
    let changelog_path = scope_dir.join("CHANGELOG.md");
    let ver = crate::contract::normalize_version(version);
    let wrote = {
        let appended = lib_changelog::append_entry(&changelog_path, version, content)?;
        appended || fill_empty_section(&changelog_path, &ver, content)?
    };
    if !wrote {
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

/// 版本段已存在但正文为空时，把正文补进去；正文非空则不动。返回是否写入。
fn fill_empty_section(path: &Path, bare: &str, content: &str) -> Result<bool, ChangelogError> {
    let raw = std::fs::read_to_string(path)?;
    // 兼容 `## [1.0.0]` 与 `## [v1.0.0]` 两种写法
    let start = [format!("## [{}]", bare), format!("## [v{}]", bare)]
        .iter()
        .filter_map(|h| raw.find(h.as_str()))
        .min();
    let Some(start) = start else {
        return Ok(false);
    };
    let body_start = raw[start..]
        .find('\n')
        .map(|i| start + i + 1)
        .unwrap_or(raw.len());
    let section_end = raw[body_start..]
        .find("\n## ")
        .map(|i| body_start + i)
        .unwrap_or(raw.len());
    if !raw[body_start..section_end].trim().is_empty() {
        return Ok(false);
    }
    let mut out = String::with_capacity(raw.len() + content.len() + 2);
    out.push_str(&raw[..body_start]);
    out.push('\n');
    out.push_str(content.trim_end());
    out.push('\n');
    out.push_str(&raw[section_end..]);
    std::fs::write(path, out)?;
    Ok(true)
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
    fn git_init(path: &std::path::Path) {
        let repo = git2::Repository::init(path).unwrap();
        let mut cfg = repo.config().unwrap();
        cfg.set_str("user.email", "t@t").unwrap();
        cfg.set_str("user.name", "t").unwrap();
    }
    fn git_commit(path: &std::path::Path, msg: &str) {
        std::fs::write(path.join("f"), msg).unwrap();
        let repo = git2::Repository::open(path).unwrap();
        let mut index = repo.index().unwrap();
        index.add_path(std::path::Path::new("f")).unwrap();
        index.write().unwrap();
        let tree_id = index.write_tree().unwrap();
        let tree = repo.find_tree(tree_id).unwrap();
        let sig = repo.signature().unwrap();
        let parent = repo.head().and_then(|h| h.peel_to_commit()).ok();
        let parents: Vec<&git2::Commit> = parent.iter().collect();
        repo.commit(Some("HEAD"), &sig, &sig, msg, &tree, &parents)
            .unwrap();
    }
    use super::*;

    #[test]
    fn test_collect_git_log_with_commits() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "feat: add foo");
        git_commit(d.path(), "fix: bar");
        let log = collect_git_log(d.path()).unwrap();
        assert!(log.contains("feat: add foo"));
    }
    #[test]
    fn test_collect_git_log_single_commit() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        let log = collect_git_log(d.path()).unwrap();
        assert!(log.contains("init"));
    }
    #[test]
    fn test_ensure_changelog_skips_if_exists() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(&path, "# Changelog\n\n## [0.1.0]\n\ncontent\n").unwrap();
        assert!(ensure_changelog(d.path(), d.path(), "v0.1.0").is_ok());
    }
    #[test]
    fn test_ensure_changelog_no_git_log() {
        let d = tempfile::tempdir().unwrap();
        assert!(ensure_changelog(d.path(), d.path(), "v0.1.0").is_err());
    }
    #[test]
    fn test_ensure_changelog_skips_with_v_prefix() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        std::fs::write(
            d.path().join("CHANGELOG.md"),
            "# Changelog\n\n## [0.1.0]\n\ncontent\n",
        )
        .unwrap();
        assert!(ensure_changelog(d.path(), d.path(), "v0.1.0").is_ok());
    }
    #[test]
    fn test_latest_tag_empty_repo() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        assert!(get_latest_tag(d.path()).is_none());
    }
    #[test]
    fn test_latest_tag_with_tags() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        std::process::Command::new("git")
            .args(["tag", "v0.1.0"])
            .current_dir(d.path())
            .output()
            .unwrap();
        std::process::Command::new("git")
            .args(["tag", "v0.2.0"])
            .current_dir(d.path())
            .output()
            .unwrap();
        assert_eq!(get_latest_tag(d.path()).as_deref(), Some("v0.2.0"));
    }
    #[test]
    fn test_latest_tag_semver_v10_greater_than_v9() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        std::process::Command::new("git")
            .args(["tag", "v9.0.0"])
            .current_dir(d.path())
            .output()
            .unwrap();
        std::process::Command::new("git")
            .args(["tag", "v10.0.0"])
            .current_dir(d.path())
            .output()
            .unwrap();
        assert_eq!(get_latest_tag(d.path()).as_deref(), Some("v10.0.0"));
    }
    #[test]
    fn test_collect_git_log_with_tags_hides_older() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "A");
        std::process::Command::new("git")
            .args(["tag", "v0.1.0"])
            .current_dir(d.path())
            .output()
            .unwrap();
        git_commit(d.path(), "B");
        git_commit(d.path(), "C");
        let log = collect_git_log(d.path()).unwrap();
        assert!(log.contains("B"));
        assert!(log.contains("C"));
    }
    // 注：不经过 ensure_changelog（其 LLM 生成路径依赖 LLM_API_KEY，无本地回退），
    // 改为直接验证写文件机制——与机器配置无关的确定性测试。
    #[test]
    fn test_ensure_changelog_repo_path_differs_from_scope_dir() {
        let d = tempfile::tempdir().unwrap();
        let root_dir = d.path().join("repo");
        std::fs::create_dir_all(&root_dir).unwrap();
        git_init(&root_dir);
        git_commit(&root_dir, "init");
        let scope_dir = root_dir.join("sub/scope");
        std::fs::create_dir_all(&scope_dir).unwrap();
        std::fs::write(
            scope_dir.join("CHANGELOG.md"),
            "# Changelog\n\n## [0.1.0]\n\ncontent\n",
        )
        .unwrap();
        let rel = write_changelog_content(&root_dir, &scope_dir, "v0.2.0", "content v0.2.0")
            .unwrap()
            .unwrap();
        assert!(rel.contains("sub/scope"));
        let scoped_content = std::fs::read_to_string(scope_dir.join("CHANGELOG.md")).unwrap();
        assert!(scoped_content.contains("[0.2.0]"));
        assert!(!root_dir.join("CHANGELOG.md").exists());
    }
    #[test]
    fn test_ensure_changelog_appends_new_version() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        std::fs::write(
            d.path().join("CHANGELOG.md"),
            "# Changelog\n\n## [0.1.0]\n\n### Added\n- init\n",
        )
        .unwrap();
        assert!(write_changelog_content(d.path(), d.path(), "v0.2.0", "content").is_ok());
        let content = std::fs::read_to_string(d.path().join("CHANGELOG.md")).unwrap();
        assert!(content.contains("[0.1.0]"));
        assert!(content.contains("[0.2.0]"));
    }
    #[test]
    fn test_fill_empty_section_fills_blank_body() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(
            &path,
            "# CHANGELOG\n\n## [0.1.0-alpha.1] - 2026-12-12\n\n## [0.0.9]\n\n- old\n",
        )
        .unwrap();
        assert!(fill_empty_section(&path, "0.1.0-alpha.1", "### Changed\n- 改名").unwrap());
        let content = std::fs::read_to_string(&path).unwrap();
        assert!(content.contains("### Changed\n- 改名"));
        assert!(content.contains("## [0.0.9]"));
        assert!(content.contains("- old"));
    }
    #[test]
    fn test_fill_empty_section_leaves_non_empty_body() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(&path, "## [1.0.0]\n\n- keep me\n").unwrap();
        assert!(!fill_empty_section(&path, "1.0.0", "- overwrite").unwrap());
        assert!(!std::fs::read_to_string(&path)
            .unwrap()
            .contains("overwrite"));
    }
    #[test]
    fn test_write_changelog_fills_empty_section() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(&path, "# CHANGELOG\n\n## [0.1.0] - 2026-01-01\n").unwrap();
        let rel = write_changelog_content(d.path(), d.path(), "v0.1.0", "### Added\n- 新东西")
            .unwrap()
            .unwrap();
        assert_eq!(rel, "CHANGELOG.md");
        let content = std::fs::read_to_string(&path).unwrap();
        assert!(content.contains("### Added\n- 新东西"));
    }
    #[test]
    fn test_generate_changelog_regenerates_empty_section() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        // 当前提交就是最新 tag → 无新提交可生成
        std::process::Command::new("git")
            .args(["tag", "v0.1.0"])
            .current_dir(d.path())
            .output()
            .unwrap();
        std::fs::write(d.path().join("CHANGELOG.md"), "## [0.1.0]\n\n").unwrap();
        // 无新提交、段为空：必须报错而不是静默放过
        match generate_changelog_content(d.path(), d.path(), "v0.1.0") {
            Err(ChangelogError::EmptySection(v)) => assert_eq!(v, "0.1.0"),
            other => panic!("预期 EmptySection，得到 {:?}", other.map(|o| o.is_some())),
        }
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
    fn test_write_changelog_creates_file() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        assert!(write_changelog_content(d.path(), d.path(), "v0.1.0", "content").is_ok());
        let content = std::fs::read_to_string(d.path().join("CHANGELOG.md")).unwrap();
        assert!(content.contains("## [0.1.0]"));
    }
}
