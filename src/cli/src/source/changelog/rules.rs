//! CHANGELOG 解析与追加写入。
//!
//! 封装 `parse-changelog`，提供版本列举、release notes 提取、条目追加。

use std::path::Path;

// ═══════════════════════════════════════════════════════════════════════
// 错误类型
// ═══════════════════════════════════════════════════════════════════════

/// CHANGELOG 操作错误。
#[derive(thiserror::Error, Debug)]
pub enum ChangelogError {
    /// 文件读取失败。
    #[error("读取 CHANGELOG 失败: {0}")]
    Io(#[from] std::io::Error),
    /// 文件写入失败。
    #[error("文件写入失败: {0}")]
    File(String),
    /// git 命令失败。
    #[error("git 命令失败: {0}")]
    Git(String),
    /// 解析失败。
    #[error("解析 CHANGELOG 失败: {0}")]
    Parse(String),
}

// ═══════════════════════════════════════════════════════════════════════
// Changelog 结构
// ═══════════════════════════════════════════════════════════════════════

/// CHANGELOG 解析结果。封装 `parse-changelog` 提供便捷方法。
///
/// 内部持有所有版本号及 release notes 的完全所有权数据，
/// 不依赖内部引用，安全无 `unsafe`。
#[derive(Debug)]
pub struct Changelog {
    /// 版本号列表（保持文件中先后顺序）。
    version_order: Vec<String>,
    /// 版本号 → Release notes 映射。
    notes: std::collections::HashMap<String, String>,
}

impl Changelog {
    /// 从文件路径解析 CHANGELOG。
    pub fn from_path(path: &Path) -> Result<Self, ChangelogError> {
        let raw = std::fs::read_to_string(path)?;
        Self::from_str(&raw)
    }

    /// 从字符串解析 CHANGELOG。
    #[allow(clippy::should_implement_trait)]
    pub fn from_str(s: &str) -> Result<Self, ChangelogError> {
        let parsed = parse_changelog::parse(s).map_err(|e| ChangelogError::Parse(e.to_string()))?;
        let mut version_order = Vec::with_capacity(parsed.len());
        let mut notes = std::collections::HashMap::with_capacity(parsed.len());
        for (version, release) in parsed.iter() {
            version_order.push(version.to_string());
            notes.insert(version.to_string(), release.notes.to_string());
        }
        Ok(Self {
            version_order,
            notes,
        })
    }

    /// 获取指定版本的 release notes（用于 GitHub Release body）。
    pub fn release_notes(&self, version: &str) -> Option<&str> {
        self.notes.get(version).map(|s| s.as_str())
    }

    /// 检查指定版本是否存在于 CHANGELOG 中。
    pub fn contains_version(&self, version: &str) -> bool {
        self.notes.contains_key(version)
    }

    /// 获取最新发布的版本号（即文件中第一个版本）。
    pub fn latest_version(&self) -> Option<&str> {
        self.version_order.first().map(|s| s.as_str())
    }

    /// 获取所有版本号列表（保持文件中先后顺序）。
    pub fn versions(&self) -> Vec<&str> {
        self.version_order.iter().map(|s| s.as_str()).collect()
    }
}

// ═══════════════════════════════════════════════════════════════════════
// Git 日志收集
// ═══════════════════════════════════════════════════════════════════════

/// 收集 git 提交记录。
///
/// `from_tag = Some(tag)` 时范围是 `tag..HEAD`，`None` 时返回全部提交。
/// `path_prefix = Some("src/cli")` 时只看动过该目录的提交。
/// 使用 gix 实现，避免依赖 CLI git。
pub fn collect_git_log(
    repo_path: &Path,
    from_tag: Option<&str>,
    path_prefix: Option<&str>,
) -> Result<String, ChangelogError> {
    let repo = gix::open(repo_path).map_err(|e| ChangelogError::Git(e.to_string()))?;

    let head_id = repo
        .head_id()
        .map_err(|e| ChangelogError::Git(e.to_string()))?;

    let mut platform = repo.rev_walk([head_id]);

    if let Some(tag) = from_tag {
        let full_ref = format!("refs/tags/{}", tag);
        let mut tag_ref = repo
            .find_reference(&full_ref)
            .map_err(|e| ChangelogError::Git(format!("找不到 tag '{}': {}", tag, e)))?;
        let peeled = tag_ref
            .peel_to_id_in_place()
            .map_err(|e| ChangelogError::Git(e.to_string()))?;
        platform = platform.with_pruned([peeled]);
    }

    let walk = platform
        .all()
        .map_err(|e| ChangelogError::Git(e.to_string()))?;

    let mut lines = Vec::new();
    for item in walk {
        let info = item.map_err(|e| ChangelogError::Git(e.to_string()))?;
        let commit = info
            .object()
            .map_err(|e| ChangelogError::Git(e.to_string()))?;
        if let Some(prefix) = path_prefix {
            if !touches_path(repo.clone(), &commit, prefix) {
                continue;
            }
        }
        let msg = commit
            .message()
            .map_err(|e| ChangelogError::Git(e.to_string()))?;
        let short_hex = info.id.to_hex_with_len(7);
        lines.push(format!("{} {}", short_hex, msg.summary()));
    }

    if lines.is_empty() {
        return Err(ChangelogError::Git("没有新的提交记录".into()));
    }

    Ok(lines.join("\n"))
}

// ═══════════════════════════════════════════════════════════════════════
// 路径过滤
// ═══════════════════════════════════════════════════════════════════════

/// 该提交是否动过 `path` 目录下的东西。
///
/// 比“对比目录树条目 id”就够：目录下任何文件（含深层的）一变，
/// 这层目录对应的 tree id 就变；根提交没有父提交，视为动过。
fn touches_path(repo: gix::Repository, commit: &gix::Commit<'_>, path: &str) -> bool {
    let entry_id = |tree: Option<gix::Tree<'_>>| {
        tree.and_then(|t| t.lookup_entry_by_path(path).ok().flatten())
            .map(|e| e.id().detach())
    };
    let current = entry_id(commit.tree().ok());
    let parent = commit
        .parent_ids()
        .next()
        .and_then(|id| repo.find_commit(id).ok())
        .and_then(|c| c.tree().ok());
    current != entry_id(parent)
}

// ═══════════════════════════════════════════════════════════════════════
// LLM Prompt 构建
// ═══════════════════════════════════════════════════════════════════════

/// 根据 git 提交记录构建 CHANGELOG 生成 prompt。
///
/// 输出固定的分类规则（Added / Changed / Fixed / Removed），要求 LLM 用中文生成。
pub fn build_changelog_prompt(git_log: &str, version: &str) -> String {
    format!(
        "根据以下 git 提交记录，为版本 {} 生成 CHANGELOG 条目。\n\
         \n\
         要求：\n\
         1. 按 Added / Changed / Fixed / Removed 分类\n\
         2. 同类提交合并为概括性条目，不要逐条罗列\n\
         3. 用中文描述\n\
         4. 每类不超过 5 条\n\
         5. 仅输出内容，不要版本头部和日期\n\
         \n\
         提交记录：\n{}",
        version, git_log
    )
}

// ═══════════════════════════════════════════════════════════════════════
// CHANGELOG 条目追加
// ═══════════════════════════════════════════════════════════════════════

/// 向 CHANGELOG 写入新版本条目。
///
/// - 文件不存在时创建并写入头部 `# CHANGELOG\n`
/// - 版本段已存在：正文非空返回 `Ok(false)`，正文为空则就地回填
/// - 新条目插到已有版本段之前（紧跟 `## Unreleased` 之后），不追加到文件末尾
/// - 内容取自 `## Unreleased` 时，写入后清空该段，不留悬挂条目
///
/// 旧实现靠 `raw.find("## [<首个版本>]")` 定位，首个版本是 `## Unreleased`
/// 这种不带方括号的标题时定位失败，会退化成追加到文件末尾。
pub fn append_entry(path: &Path, version: &str, content: &str) -> Result<bool, ChangelogError> {
    let bare = crate::contract::normalize_version(version);
    let content = content.trim_end();
    let today = jiff::Zoned::now().strftime("%Y-%m-%d").to_string();

    if !path.exists() {
        let body = format!("# CHANGELOG\n\n## [{}] - {}\n\n{}\n", bare, today, content);
        std::fs::write(path, body).map_err(|e| ChangelogError::File(e.to_string()))?;
        return Ok(true);
    }

    let raw = std::fs::read_to_string(path)?;
    if let Some(notes) = Changelog::from_str(&raw)
        .ok()
        .and_then(|c| c.release_notes(&bare).map(|s| s.to_string()))
    {
        if !notes.trim().is_empty() {
            return Ok(false);
        }
        // 空段：就地回填正文，不改标题与日期
        let filled = fill_section_body(&raw, &bare, content);
        if filled != raw {
            std::fs::write(path, filled).map_err(|e| ChangelogError::File(e.to_string()))?;
            return Ok(true);
        }
        return Ok(false);
    }

    let entry = format!("## [{}] - {}\n\n{}\n", bare, today, content);
    let insert_at = raw
        .match_indices("\n## [")
        .map(|(i, _)| i + 1)
        .next()
        .or_else(|| unreleased_span(&raw).map(|(_, end)| end))
        .or_else(|| raw.find('\n').map(|i| i + 1))
        .unwrap_or(raw.len());

    let mut body = String::with_capacity(raw.len() + entry.len() + 2);
    body.push_str(raw[..insert_at].trim_end());
    body.push_str("\n\n");
    body.push_str(&entry);
    let tail = raw[insert_at..].trim_start_matches('\n');
    if !tail.trim().is_empty() {
        body.push('\n');
        body.push_str(tail);
        if !body.ends_with('\n') {
            body.push('\n');
        }
    }
    std::fs::write(path, &body).map_err(|e| ChangelogError::File(e.to_string()))?;
    clear_unreleased(path, content)?;
    Ok(true)
}

/// `## Unreleased` 段的正文；段不存在或为空时返回 `None`。
///
/// 发布时手写条目就是本版变更，调用方优先用它，不必再让模型生成一份。
pub fn unreleased_body(path: &Path) -> Option<String> {
    let raw = std::fs::read_to_string(path).ok()?;
    let (start, end) = unreleased_span(&raw)?;
    let body = raw[start..end].trim();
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

/// 正文与发布内容相同时清空 `## Unreleased` 段（条目已搬到版本段）。
fn clear_unreleased(path: &Path, content: &str) -> Result<(), ChangelogError> {
    let raw = std::fs::read_to_string(path)?;
    let Some((start, end)) = unreleased_span(&raw) else {
        return Ok(());
    };
    if raw[start..end].trim() != content.trim() {
        return Ok(());
    }
    let cleared = format!("{}{}", &raw[..start], &raw[end..]);
    std::fs::write(path, cleared)?;
    Ok(())
}

/// 把 `version` 段的空正文换成 `content`（兼容 `## [x]` 与 `## [vx]` 两种写法）。
fn fill_section_body(raw: &str, bare: &str, content: &str) -> String {
    let Some(start) = [format!("## [{}]", bare), format!("## [v{}]", bare)]
        .iter()
        .filter_map(|h| raw.find(h.as_str()))
        .min()
    else {
        return raw.to_string();
    };
    let body_start = raw[start..]
        .find('\n')
        .map(|i| start + i + 1)
        .unwrap_or(raw.len());
    let body_end = raw[body_start..]
        .find("\n## ")
        .map(|i| body_start + i)
        .unwrap_or(raw.len());
    if !raw[body_start..body_end].trim().is_empty() {
        return raw.to_string();
    }
    format!("{}\n{}\n{}", &raw[..body_start], content, &raw[body_end..])
}

/// 把模型输出规整成 CHANGELOG 条目正文。
///
/// 模型会把分类标题写成 `## Added`。而 `##` 在 CHANGELOG 里是版本段分隔符，
/// 一个层级写错就能把版本段正文括空、连带 Release 正文变空。
/// 这里统一改成 `###`，并丢掉没有任何条目的空分类。
pub fn normalize_generated_content(content: &str) -> String {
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

// ═══════════════════════════════════════════════════════════════════════
// 测试
// ═══════════════════════════════════════════════════════════════════════

#[cfg(test)]
mod tests {
    use super::*;

    fn sample_changelog() -> &'static str {
        "\
# Changelog

## [0.1.2] - 2026-07-02

### Changed
- Refactored model into modules.

## [0.1.1] - 2026-07-02

### Added
- Version utility functions.

## [0.1.0] - 2026-07-02

### Added
- Initial release.
"
    }

    #[test]
    fn test_release_notes_existing() {
        let cl = Changelog::from_str(sample_changelog()).unwrap();
        let notes = cl.release_notes("0.1.1").unwrap();
        assert!(notes.contains("Version utility functions"));
    }

    #[test]
    fn test_release_notes_not_found() {
        let cl = Changelog::from_str(sample_changelog()).unwrap();
        assert!(cl.release_notes("9.9.9").is_none());
    }

    #[test]
    fn test_contains_version() {
        let cl = Changelog::from_str(sample_changelog()).unwrap();
        assert!(cl.contains_version("0.1.0"));
        assert!(!cl.contains_version("0.2.0"));
    }

    #[test]
    fn test_latest_version() {
        let cl = Changelog::from_str(sample_changelog()).unwrap();
        assert_eq!(cl.latest_version(), Some("0.1.2"));
    }

    #[test]
    fn test_versions() {
        let cl = Changelog::from_str(sample_changelog()).unwrap();
        assert_eq!(cl.versions(), vec!["0.1.2", "0.1.1", "0.1.0"]);
    }

    #[test]
    fn test_empty_changelog() {
        let cl = Changelog::from_str("");
        assert!(cl.is_err());
        assert!(cl.unwrap_err().to_string().contains("no release note"));
    }

    #[test]
    fn test_from_path() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(&path, sample_changelog()).unwrap();
        let cl = Changelog::from_path(&path).unwrap();
        assert_eq!(cl.latest_version(), Some("0.1.2"));
    }

    #[test]
    fn test_from_path_not_found() {
        let cl = Changelog::from_path(Path::new("/nonexistent/CHANGELOG.md"));
        assert!(cl.is_err());
    }

    #[test]
    fn test_changelog_strips_v_prefix() {
        let s = "\
## v0.1.0 - 2026-01-01

### Added
- Something.
";
        // v 前缀被解析器剥离，版本 key 统一不带 v
        let cl = Changelog::from_str(s).unwrap();
        assert!(cl.contains_version("0.1.0"));
        assert!(!cl.contains_version("v0.1.0"));
    }

    #[test]
    fn test_changelog_error_display_git() {
        let err = ChangelogError::Git("rev-parse failed".into());
        assert!(err.to_string().contains("git 命令失败"));
    }

    #[test]
    fn test_changelog_error_display_file() {
        let err = ChangelogError::File("permission denied".into());
        assert!(err.to_string().contains("文件写入失败"));
    }

    #[test]
    fn test_build_prompt_contains_version() {
        let prompt = build_changelog_prompt("fix bug", "0.2.0");
        assert!(prompt.contains("0.2.0"));
    }

    #[test]
    fn test_build_prompt_contains_git_log() {
        let prompt = build_changelog_prompt("feat: add login\nfix: crash", "0.2.0");
        assert!(prompt.contains("feat: add login"));
        assert!(prompt.contains("fix: crash"));
    }

    #[test]
    fn test_append_entry_creates_new_file() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        let ok = append_entry(&path, "0.1.0", "### Added\n- Initial release.").unwrap();
        assert!(ok);
        let raw = std::fs::read_to_string(&path).unwrap();
        assert!(raw.starts_with("# CHANGELOG\n"));
        assert!(raw.contains("## [0.1.0]"));
        assert!(raw.contains("Initial release"));
    }

    #[test]
    fn test_append_entry_existing_version_skips() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        append_entry(&path, "0.1.0", "first").unwrap();
        let ok = append_entry(&path, "0.1.0", "second").unwrap();
        assert!(!ok);
        let raw = std::fs::read_to_string(&path).unwrap();
        assert!(raw.contains("first"));
        assert!(!raw.contains("second"));
    }

    #[test]
    fn test_append_entry_prepends() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        append_entry(&path, "0.1.0", "first release").unwrap();
        append_entry(&path, "0.2.0", "second release").unwrap();
        let raw = std::fs::read_to_string(&path).unwrap();
        // 0.2.0 应该出现在 0.1.0 前面
        let pos1 = raw.find("0.2.0").unwrap();
        let pos2 = raw.find("0.1.0").unwrap();
        assert!(pos1 < pos2, "新版本应该插入到已有版本之前");
    }

    #[test]
    fn test_append_entry_strips_scope_version() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        append_entry(&path, "cli/0.1.0", "CLI release").unwrap();
        let raw = std::fs::read_to_string(&path).unwrap();
        assert!(!raw.contains("cli/0.1.0"));
        assert!(raw.contains("## [0.1.0]"));
    }

    #[test]
    fn test_build_prompt_no_undefined_categories() {
        let prompt = build_changelog_prompt("something", "0.1.0");
        // 只应包含 Added / Changed / Fixed / Removed
        assert!(prompt.contains("Added"));
        assert!(prompt.contains("Changed"));
        assert!(prompt.contains("Fixed"));
        assert!(prompt.contains("Removed"));
        // 不包含未定义的关键词
        assert!(!prompt.contains("Deleted"));
        assert!(!prompt.contains("Deprecated"));
        assert!(!prompt.contains("Security"));
    }

    #[test]
    fn test_append_entry_goes_before_versions_after_unreleased() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        // 首段是 `## Unreleased`（不带方括号），旧实现定位失败会追加到末尾
        std::fs::write(
            &path,
            "# CHANGELOG\n\n## Unreleased\n\n- 待发\n\n## [0.1.0] - 2026-12-01\n\n- 旧\n",
        )
        .unwrap();
        assert!(append_entry(&path, "cli/v0.2.0", "### Fixed\n- 修复").unwrap());
        let raw = std::fs::read_to_string(&path).unwrap();
        let unreleased = raw.find("## Unreleased").unwrap();
        let new_ver = raw.find("## [0.2.0]").unwrap();
        let old_ver = raw.find("## [0.1.0]").unwrap();
        assert!(unreleased < new_ver, "新版本应在 Unreleased 之后: {raw}");
        assert!(
            new_ver < old_ver,
            "新版本应在旧版本之前，不能落到末尾: {raw}"
        );
    }

    #[test]
    fn test_append_entry_fills_empty_section() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(
            &path,
            "# CHANGELOG\n\n## [0.2.0] - 2026-12-01\n\n## [0.1.0] - 2026-11-01\n\n- 旧\n",
        )
        .unwrap();
        assert!(append_entry(&path, "v0.2.0", "### Fixed\n- 补上").unwrap());
        let raw = std::fs::read_to_string(&path).unwrap();
        let cl = Changelog::from_str(&raw).unwrap();
        assert!(cl.release_notes("0.2.0").unwrap().contains("补上"));
    }

    #[test]
    fn test_append_entry_adopts_unreleased_and_clears_it() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        std::fs::write(
            &path,
            "# CHANGELOG\n\n## Unreleased\n\n### Fixed\n- 手写条目\n",
        )
        .unwrap();
        let body = unreleased_body(&path).unwrap();
        assert!(append_entry(&path, "v0.2.0", &body).unwrap());
        let raw = std::fs::read_to_string(&path).unwrap();
        let cl = Changelog::from_str(&raw).unwrap();
        assert!(cl.release_notes("0.2.0").unwrap().contains("手写条目"));
        assert_eq!(
            cl.release_notes("Unreleased").unwrap_or("").trim(),
            "",
            "Unreleased 应清空: {raw}"
        );
    }

    #[test]
    fn test_unreleased_body_none_when_empty_or_absent() {
        let d = tempfile::tempdir().unwrap();
        let path = d.path().join("CHANGELOG.md");
        assert!(unreleased_body(&path).is_none(), "文件不存在");
        std::fs::write(
            &path,
            "# CHANGELOG\n\n## Unreleased\n\n## [0.1.0]\n\n- 旧\n",
        )
        .unwrap();
        assert!(unreleased_body(&path).is_none(), "段为空");
        std::fs::write(&path, "# CHANGELOG\n\n## [0.1.0]\n\n- 旧\n").unwrap();
        assert!(unreleased_body(&path).is_none(), "无 Unreleased 段");
    }

    #[test]
    fn test_normalize_generated_content_rewrites_h2_heads() {
        let raw = "## Added\n\n## Changed\n- a\n- b\n\n## Removed\n";
        assert_eq!(normalize_generated_content(raw), "### Changed\n- a\n- b");
    }

    #[test]
    fn test_normalize_generated_content_keeps_plain_items() {
        assert_eq!(normalize_generated_content("- 只有条目"), "- 只有条目");
        assert_eq!(normalize_generated_content("   \n"), "");
    }

    #[test]
    fn test_scoped_pure_version() {
        // CHANGELOG 中写纯版本号，查询也传纯版本号
        let s = "\
## [0.1.0] - 2026-01-01

### Added
- CLI release.
";
        let cl = Changelog::from_str(s).unwrap();
        assert!(cl.contains_version("0.1.0"));
        // scope 前缀版本不应匹配 CHANGELOG 中的纯版本
        assert!(!cl.contains_version("cli/0.1.0"));
    }
}
