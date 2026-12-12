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

/// 取版本号对应的 scope 前缀（`cli/v0.1.0` → `Some("cli")`，`v0.1.0` → `None`）。
fn scope_of(version: &str) -> Option<String> {
    version
        .find('/')
        .map(|i| version[..i].to_string())
        .filter(|s| !s.is_empty())
}

/// 取该 scope 的最新 tag（不是全仓最新 tag）。
///
/// 用全仓最新 tag 会把别的 scope 的提交也算进来，生成的版本段会混入
/// 其他 scope 的发布。
fn latest_tag_for_scope(repo_path: &Path, scope: Option<&str>) -> Option<String> {
    use quanttide_devops::source::git::tag::{GixTagSource, TagSource};
    let source = GixTagSource::new(repo_path);
    let all = source.all_tags().ok()?;
    quanttide_devops::source::git::tag::filter_latest_tag(&all, scope.unwrap_or(""))
}

/// 收集该 scope 自上次发布以来的提交记录。
///
/// 两点与 toolkit 的同名函数不同：
/// - tag 取 scope 自己的最新 tag
/// - git log 按 scope 目录限定路径，不扫全仓
fn collect_git_log(
    repo_path: &Path,
    scope_dir: &Path,
    scope: Option<&str>,
) -> Result<String, ChangelogError> {
    let tag = latest_tag_for_scope(repo_path, scope);
    let mut args = vec!["log", "--pretty=format:%s"];
    let range = tag.map(|t| format!("{}..HEAD", t));
    if let Some(r) = range.as_deref() {
        args.push(r);
    }
    let rel = scope_dir
        .strip_prefix(repo_path)
        .ok()
        .filter(|p| !p.as_os_str().is_empty())
        .map(|p| p.to_string_lossy().to_string());
    if let Some(rel) = rel.as_deref() {
        args.push("--");
        args.push(rel);
    }
    let log = crate::source::git::git(&args, repo_path).map_err(ChangelogError::Git)?;
    if log.trim().is_empty() {
        return Err(ChangelogError::NoNewCommits);
    }
    Ok(log)
}

/// 把 LLM 输出规整成 CHANGELOG 条目正文。
///
/// LLM 会把分类标题写成 `## Added` 而不是 `### Added`。`##` 在 CHANGELOG 里
/// 是版本段分隔符，一个小写错误就会把版本段正文括空、Release 正文跟着变空。
/// 这里把分类标题统一成 `###`，并丢掉没有任何条目的空分类。
fn normalize_generated_content(content: &str) -> String {
    let mut blocks: Vec<(Option<String>, Vec<String>)> = Vec::new();
    let mut heading: Option<String> = None;
    let mut items: Vec<String> = Vec::new();
    for line in content.lines() {
        let trimmed = line.trim_end();
        let is_heading =
            trimmed.starts_with('#') && trimmed.trim_start_matches('#').starts_with(' ');
        if is_heading {
            blocks.push((heading.take(), std::mem::take(&mut items)));
            heading = Some(format!("### {}", trimmed.trim_start_matches('#').trim()));
            continue;
        }
        let t = trimmed.trim_start();
        if !t.is_empty() {
            items.push(t.to_string());
        }
    }
    blocks.push((heading, items));

    let mut out: Vec<String> = Vec::new();
    for (head, items) in blocks {
        match head {
            Some(_) if items.is_empty() => continue,
            Some(h) => {
                if !out.is_empty() {
                    out.push(String::new());
                }
                out.push(h);
                out.extend(items);
            }
            None => out.extend(items),
        }
    }
    out.join("\n").trim().to_string()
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
    let content = normalize_generated_content(&response.content);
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
    // 手写的 `## Unreleased` 条目就是本版变更，直接采用，不调 LLM
    if let Some(body) = unreleased_body(&changelog_path) {
        return Ok(Some(body));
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
        let appended = insert_version_entry(&changelog_path, version, content)?;
        let filled = !appended && fill_empty_section(&changelog_path, &ver, content)?;
        if appended {
            // 采用 Unreleased 条目发布后，把它从 Unreleased 里移除，不留重复
            clear_unreleased(&changelog_path, content)?;
        }
        appended || filled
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

/// 读 `## Unreleased` 段的正文（段不存在或为空时返回 `None`）。
fn unreleased_body(path: &Path) -> Option<String> {
    let raw = std::fs::read_to_string(path).ok()?;
    let (body_start, body_end) = unreleased_span(&raw)?;
    let body = raw[body_start..body_end].trim();
    if body.is_empty() {
        None
    } else {
        Some(body.to_string())
    }
}

/// `## Unreleased` 标题下一行到下一个 `## ` 标题的位置。
fn unreleased_span(raw: &str) -> Option<(usize, usize)> {
    let start = raw.find("\n## Unreleased")? + 1;
    let body_start = raw[start..]
        .find('\n')
        .map(|i| start + i + 1)
        .unwrap_or(raw.len());
    let body_end = raw[body_start..]
        .find("\n## ")
        .map(|i| body_start + i)
        .unwrap_or(raw.len());
    Some((body_start, body_end))
}

/// 正文与发布内容相同时，清空 `## Unreleased` 段（条目已搬到版本段）。
fn clear_unreleased(path: &Path, content: &str) -> Result<(), ChangelogError> {
    let raw = std::fs::read_to_string(path)?;
    let Some((body_start, body_end)) = unreleased_span(&raw) else {
        return Ok(());
    };
    if raw[body_start..body_end].trim() != content.trim() {
        return Ok(());
    }
    std::fs::write(path, format!("{}{}", &raw[..body_start], &raw[body_end..]))?;
    Ok(())
}

/// 把新版本段插到已有版本段之前（紧跟 `## Unreleased` 之后），返回是否写入。
///
/// 不用 toolkit 的 `append_entry`：它靠 `raw.find("## [<首个版本>]")` 定位，
/// 首个版本是 `## Unreleased` 这种不带方括号的标题时定位失败，
/// 直接退化成追加到文件末尾。
fn insert_version_entry(path: &Path, version: &str, content: &str) -> Result<bool, ChangelogError> {
    let bare = crate::contract::normalize_version(version);
    let today = jiff::Zoned::now().strftime("%Y-%m-%d").to_string();
    let entry = format!("## [{}] - {}\n\n{}\n", bare, today, content.trim_end());

    if !path.exists() {
        std::fs::write(path, format!("# CHANGELOG\n\n{}", entry))?;
        return Ok(true);
    }

    let raw = std::fs::read_to_string(path)?;
    if let Ok(cl) = Changelog::from_path(path) {
        if cl.release_notes(&bare).is_some() {
            return Ok(false);
        }
    }

    // 定位点优先级：第一个 `## [` 版本段 → `## Unreleased` 段末 → `# CHANGELOG` 标题后 → 文件末
    let insert_at = raw
        .match_indices("\n## [")
        .map(|(i, _)| i + 1)
        .next()
        .or_else(|| unreleased_end(&raw))
        .or_else(|| raw.find('\n').map(|i| i + 1))
        .unwrap_or(raw.len());

    let mut out = String::with_capacity(raw.len() + entry.len() + 1);
    let head = raw[..insert_at].trim_end();
    out.push_str(head);
    out.push_str("\n\n");
    out.push_str(&entry);
    let tail = raw[insert_at..].trim_start_matches('\n');
    if !tail.trim().is_empty() {
        out.push('\n');
        out.push_str(tail);
        if !out.ends_with('\n') {
            out.push('\n');
        }
    }
    std::fs::write(path, out)?;
    Ok(true)
}

/// `## Unreleased` 段的结束位置（下一行 `## ` 标题开头，或文件末）。
fn unreleased_end(raw: &str) -> Option<usize> {
    let start = raw.find("\n## Unreleased")? + 1;
    let body = raw[start..]
        .find('\n')
        .map(|i| start + i + 1)
        .unwrap_or(raw.len());
    Some(
        raw[body..]
            .find("\n## ")
            .map(|i| body + i)
            .unwrap_or(raw.len()),
    )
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
        let log = collect_git_log(d.path(), d.path(), None).unwrap();
        assert!(log.contains("feat: add foo"));
    }
    #[test]
    fn test_collect_git_log_single_commit() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        let log = collect_git_log(d.path(), d.path(), None).unwrap();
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
        assert!(latest_tag_for_scope(d.path(), None).is_none());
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
        assert_eq!(
            latest_tag_for_scope(d.path(), None).as_deref(),
            Some("v0.2.0")
        );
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
        assert_eq!(
            latest_tag_for_scope(d.path(), None).as_deref(),
            Some("v10.0.0")
        );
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
        let log = collect_git_log(d.path(), d.path(), None).unwrap();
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
    fn test_collect_git_log_scoped_excludes_other_scopes() {
        // 同一个仓里两个 scope：cli 与 studio。cli 发布时不能把 studio 的提交带进来。
        let d = tempfile::tempdir().unwrap();
        let root = d.path();
        std::fs::create_dir_all(root.join("src/cli")).unwrap();
        std::fs::create_dir_all(root.join("src/studio")).unwrap();
        git_init(root);
        git_commit(root, "init");
        for t in ["cli/v0.1.0", "studio/v0.1.0"] {
            std::process::Command::new("git")
                .args(["tag", t])
                .current_dir(root)
                .output()
                .unwrap();
        }
        std::fs::write(root.join("src/studio/pubspec.yaml"), "x").unwrap();
        std::process::Command::new("git")
            .args(["add", "."])
            .current_dir(root)
            .output()
            .unwrap();
        std::process::Command::new("git")
            .args(["commit", "-m", "feat(studio): studio 页面改版"])
            .current_dir(root)
            .output()
            .unwrap();
        std::fs::write(root.join("src/cli/main.rs"), "// x").unwrap();
        std::process::Command::new("git")
            .args(["add", "."])
            .current_dir(root)
            .output()
            .unwrap();
        std::process::Command::new("git")
            .args(["commit", "-m", "fix(cli): 修一个 CLI 缺陷"])
            .current_dir(root)
            .output()
            .unwrap();

        let log = collect_git_log(root, &root.join("src/cli"), Some("cli")).unwrap();
        assert!(log.contains("fix(cli)"), "应包含本 scope 的提交: {log}");
        assert!(!log.contains("studio"), "不应混入别的 scope: {log}");
    }
    #[test]
    fn test_collect_git_log_scoped_uses_scope_tag() {
        // 别的 scope 的 tag 更新时，不能拿它当本 scope 的上一个发布点。
        let d = tempfile::tempdir().unwrap();
        let root = d.path();
        std::fs::create_dir_all(root.join("src/cli")).unwrap();
        git_init(root);
        git_commit(root, "init");
        for t in ["cli/v0.1.0", "studio/v0.9.0"] {
            std::process::Command::new("git")
                .args(["tag", t])
                .current_dir(root)
                .output()
                .unwrap();
        }
        std::fs::write(root.join("src/cli/main.rs"), "// later").unwrap();
        std::process::Command::new("git")
            .args(["add", "."])
            .current_dir(root)
            .output()
            .unwrap();
        std::process::Command::new("git")
            .args(["commit", "-m", "fix(cli): 后续修复"])
            .current_dir(root)
            .output()
            .unwrap();
        let log = collect_git_log(root, &root.join("src/cli"), Some("cli")).unwrap();
        assert!(log.contains("后续修复"), "应以 cli/v0.1.0 为起点: {log}");
    }
    #[test]
    fn test_insert_version_entry_goes_before_existing_versions() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(
            &path,
            "# CHANGELOG\n\n## Unreleased\n\n- 待发\n\n## [0.1.0] - 2026-12-01\n\n- 旧\n",
        )
        .unwrap();
        assert!(insert_version_entry(&path, "cli/v0.2.0", "### Fixed\n- 修复").unwrap());
        let content = std::fs::read_to_string(&path).unwrap();
        let unreleased = content.find("## Unreleased").unwrap();
        let new_ver = content.find("## [0.2.0]").unwrap();
        let old_ver = content.find("## [0.1.0]").unwrap();
        assert!(
            unreleased < new_ver,
            "新版本段应在 Unreleased 之后: {content}"
        );
        assert!(
            new_ver < old_ver,
            "新版本段应在旧版本之前，不能追加到末尾: {content}"
        );
    }
    #[test]
    fn test_insert_version_entry_without_versions_goes_after_title() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(&path, "# CHANGELOG\n\n随便一段说明\n").unwrap();
        assert!(insert_version_entry(&path, "v1.0.0", "- 条目").unwrap());
        let content = std::fs::read_to_string(&path).unwrap();
        assert!(
            content.find("## [1.0.0]").unwrap() < content.find("随便一段说明").unwrap(),
            "无旧版本段时应紧跟标题: {content}"
        );
    }
    #[test]
    fn test_insert_version_entry_keeps_notes_parseable() {
        // 插入后必须能解析出非空正文（Release 正文就取这份）
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(&path, "# CHANGELOG\n\n## Unreleased\n\n- 待发\n").unwrap();
        insert_version_entry(&path, "v0.2.0", "### Fixed\n- 修复").unwrap();
        let notes = Changelog::from_path(&path).unwrap();
        let body = notes.release_notes("0.2.0").unwrap_or_default();
        assert!(body.contains("修复"), "正文不应为空: {body:?}");
    }
    #[test]
    fn test_normalize_generated_content_fixes_h2_and_drops_empty_groups() {
        let raw = "## Added\n\n## Changed\n- a\n- b\n\n## Fixed\n\n## Removed\n- c\n";
        let got = normalize_generated_content(raw);
        assert_eq!(
            got, "### Changed\n- a\n- b\n\n### Removed\n- c",
            "分类标题统一为 ###，空分类丢弃"
        );
    }
    #[test]
    fn test_normalize_generated_content_would_otherwise_break_notes() {
        // 未归整的 `## Added` 会被当成版本段标题，把版本段正文括空
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(&path, "## [0.2.0] - 2026-12-12\n\n## Changed\n- a\n").unwrap();
        let cl = Changelog::from_path(&path).unwrap();
        assert!(cl.release_notes("0.2.0").unwrap_or("x").trim().is_empty());
    }
    #[test]
    fn test_generate_changelog_uses_unreleased_body() {
        // 手写 Unreleased 条目优先，不调 LLM
        let d = tempfile::tempdir().unwrap();
        let root = d.path();
        git_init(root);
        git_commit(root, "init");
        std::fs::write(
            root.join("CHANGELOG.md"),
            "# CHANGELOG\n\n## Unreleased\n\n### Fixed\n- 手写条目\n\n## [0.1.0] - 2026-12-01\n\n- 旧\n",
        )
        .unwrap();
        let got = generate_changelog_content(root, root, "v0.2.0").unwrap();
        assert_eq!(got.as_deref(), Some("### Fixed\n- 手写条目"));
    }
    #[test]
    fn test_write_changelog_moves_unreleased_entries_up() {
        let d = tempfile::tempdir().unwrap();
        let root = d.path();
        std::fs::write(
            root.join("CHANGELOG.md"),
            "# CHANGELOG\n\n## Unreleased\n\n### Fixed\n- 手写条目\n\n## [0.1.0] - 2026-12-01\n\n- 旧\n",
        )
        .unwrap();
        let content = generate_changelog_content(root, root, "v0.2.0")
            .unwrap()
            .unwrap();
        write_changelog_content(root, root, "v0.2.0", &content)
            .unwrap()
            .unwrap();
        let after = std::fs::read_to_string(root.join("CHANGELOG.md")).unwrap();
        let cl = Changelog::from_path(&root.join("CHANGELOG.md")).unwrap();
        let notes = cl.release_notes("0.2.0").unwrap_or_default();
        assert!(notes.contains("手写条目"), "版本段应有内容: {after}");
        assert_eq!(
            cl.release_notes("Unreleased").unwrap_or("x").trim(),
            "",
            "Unreleased 应清空: {after}"
        );
        let new_ver = after.find("## [0.2.0]").unwrap();
        assert!(
            new_ver < after.find("## [0.1.0]").unwrap(),
            "版本段应在顶部: {after}"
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
}
