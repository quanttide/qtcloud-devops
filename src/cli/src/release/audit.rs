//! 发布审计：历史发布合规对账。
//!
//! 遍历已经发生的发布事实——本地 tag、GitHub Release、CHANGELOG 条目、
//! 契约声明的 scope——逐条对照契约判违规。业务动机：AI 经常绕过工具
//! 乱发版本，乱发会在三方事实源之间留下不一致痕迹（契约外的 tag、
//! 断链的 tag、重名或 Draft 的 Release、对不上的 CHANGELOG）。
//!
//! 与 `status`（当前状态）和 `publish` 的预检（能不能发）分工：
//! audit 只回答一个问题——**过去的发布动作合规吗**。
//!
//! 分级：违规（fail）影响退出码；警告（warn，如预发布登记不全）只提示；
//! 环境缺失（无 remote、gh 不可用）降级为跳过（skip），不判红。

use std::collections::{BTreeMap, HashMap, HashSet};
use std::path::{Path, PathBuf};

use crate::source::changelog::Changelog;

use crate::contract;
use crate::contract::ReleaseSourceType;
use crate::provider::ProviderClient;

/// 审计结果项。
#[derive(Debug)]
pub struct AuditItem {
    /// 规则名。
    pub name: &'static str,
    /// 是否通过（警告与跳过均视为通过，不影响退出码）。
    pub passed: bool,
    /// 实例详情。
    pub detail: String,
    /// 警告标记：通过但值得注意。
    pub warn: bool,
}

impl AuditItem {
    fn pass(name: &'static str, detail: impl Into<String>) -> Self {
        Self {
            name,
            passed: true,
            detail: detail.into(),
            warn: false,
        }
    }

    fn fail(name: &'static str, detail: impl Into<String>) -> Self {
        Self {
            name,
            passed: false,
            detail: detail.into(),
            warn: false,
        }
    }

    fn warn(name: &'static str, detail: impl Into<String>) -> Self {
        Self {
            name,
            passed: true,
            detail: detail.into(),
            warn: true,
        }
    }

    fn skip(name: &'static str, detail: impl Into<String>) -> Self {
        Self {
            name,
            passed: true,
            detail: detail.into(),
            warn: false,
        }
    }
}

// ═══════════════════════════════════════════════════════════════════════
// 事实模型
// ═══════════════════════════════════════════════════════════════════════

/// 一个本地 tag 的事实。
#[derive(Debug, Clone)]
struct TagFact {
    /// tag 全名（如 `cli/v0.11.0`）。
    tag: String,
    /// 标准化版本号（如 `0.11.0`）。
    version: String,
    /// 语义版本（无法解析时为 None）。
    semver: Option<semver::Version>,
}

impl TagFact {
    fn new(full: &str) -> Self {
        Self {
            tag: full.to_string(),
            version: contract::normalize_version(full),
            semver: semver::Version::parse(&contract::normalize_version(full)).ok(),
        }
    }

    /// 是否为预发布（alpha/beta/rc）。
    fn prerelease(&self) -> bool {
        self.semver
            .as_ref()
            .map(|v| !v.pre.is_empty())
            .unwrap_or_else(|| self.version.contains('-'))
    }
}

/// 一个 GitHub Release 的事实。
#[derive(Debug, Clone)]
struct ReleaseFact {
    name: String,
    is_draft: bool,
    body: String,
}

/// 单个 scope 的全部审计事实。
struct ScopeFacts {
    name: String,
    tags: Vec<TagFact>,
    changelog: Option<Changelog>,
    changelog_error: Option<String>,
    config_versions: Vec<(String, Option<String>)>,
    package_metadata: Option<crate::source::config_file::PackageMetadata>,
}

impl ScopeFacts {
    fn collect(name: &str, dir: &Path, tags: Option<&Vec<String>>) -> Self {
        let mut tag_facts: Vec<TagFact> = tags
            .map(|ts| ts.iter().map(|full| TagFact::new(full)).collect())
            .unwrap_or_default();
        tag_facts.sort_by(|a, b| a.tag.cmp(&b.tag));

        let changelog_path = dir.join("CHANGELOG.md");
        let (changelog, changelog_error) = if changelog_path.exists() {
            match Changelog::from_path(&changelog_path) {
                Ok(cl) => (Some(cl), None),
                Err(e) => (None, Some(e.to_string())),
            }
        } else {
            (None, None)
        };

        Self {
            name: name.to_string(),
            tags: tag_facts,
            changelog,
            changelog_error,
            config_versions: contract::read_config_versions(dir),
            package_metadata: crate::source::config_file::check_package_metadata(dir),
        }
    }
}

/// tag / Release 名字归属的 scope（无 `/` 前缀归 root）。
fn scope_of(name: &str) -> String {
    match name.split_once('/') {
        Some((scope, _)) => scope.to_string(),
        None => "root".to_string(),
    }
}

// ═══════════════════════════════════════════════════════════════════════
// 入口
// ═══════════════════════════════════════════════════════════════════════

/// 发布审计：遍历历史发布事实，逐条对照契约判违规（本地 tag / GitHub Release 正本）。
///
/// 返回按 scope 分组的结果；`Err` 仅当 `scope_filter` 指向不存在的 scope。
pub fn audit(
    repo_path: &Path,
    scope_filter: Option<&str>,
) -> Result<Vec<(String, Vec<AuditItem>)>, String> {
    audit_local(repo_path, scope_filter)
}

/// 发布审计：按契约 `sources.release.type` 选择正本；`--remote` 可强制读 provider 发布合规审计。
pub fn audit_with(
    repo_path: &Path,
    scope_filter: Option<&str>,
    force_remote: bool,
) -> Result<Vec<(String, Vec<AuditItem>)>, String> {
    if force_remote || super::release_source_type(repo_path) == ReleaseSourceType::Release {
        audit_remote(repo_path, scope_filter)
    } else {
        audit_local(repo_path, scope_filter)
    }
}

fn audit_local(
    repo_path: &Path,
    scope_filter: Option<&str>,
) -> Result<Vec<(String, Vec<AuditItem>)>, String> {
    let registered = registered_scopes(repo_path);
    if let Some(f) = scope_filter {
        if !registered.iter().any(|(name, _)| name == f) {
            return Err(format!("未找到 scope: {}", f));
        }
    }

    let tags_map = crate::source::git::tag::collect_tags_with_scope(repo_path);
    let releases: Option<Vec<ReleaseFact>> = super::get_remote_repo(repo_path)
        .and_then(|repo| crate::platform::gh::list_releases(&repo))
        .map(|infos| {
            infos
                .into_iter()
                .map(|r| ReleaseFact {
                    name: r.name,
                    is_draft: r.is_draft,
                    body: r.body,
                })
                .collect()
        });

    let mut results = Vec::new();

    // 契约内各 scope（含 root）
    for (name, dir) in &registered {
        if let Some(f) = scope_filter {
            if f != name {
                continue;
            }
        }
        let facts = ScopeFacts::collect(name, dir, tags_map.get(name));
        let items = reconcile(&facts, releases.as_deref());
        results.push((name.clone(), items));
    }

    // 契约外 tag 单独成组
    if scope_filter.is_none() {
        if let Some((group, items)) = stray_group(&tags_map, &registered) {
            results.push((group, items));
        }
    }

    Ok(results)
}

/// 远程发布合规审计：读 provider `GET /release-audits`（账本 + 审计报告云视图）。
fn audit_remote(
    repo_path: &Path,
    scope_filter: Option<&str>,
) -> Result<Vec<(String, Vec<AuditItem>)>, String> {
    let repo = crate::plan::resolve_repo(None, repo_path);
    let client = ProviderClient::from_env();
    let audits = super::remote::fetch_release_audits(&client, &repo, scope_filter)
        .map_err(|e| format!("读取 provider 发布合规审计失败：{}", e))?;
    Ok(audits_to_groups(&audits))
}

fn audit_check_name(name: &str) -> &'static str {
    match name {
        "plan" => "plan",
        "revision" => "revision",
        "artifact" => "artifact",
        "use_case" => "use_case",
        "audit_test" => "audit_test",
        "audit_build" => "audit_build",
        "release_status" => "release_status",
        _ => "provider 检查",
    }
}

/// 将 provider 发布合规审计视图转换为 CLI 审计分组（纯函数）。
fn audits_to_groups(audits: &[super::remote::ReleaseAudit]) -> Vec<(String, Vec<AuditItem>)> {
    let mut map: BTreeMap<String, Vec<AuditItem>> = BTreeMap::new();
    for record in audits {
        let items = map.entry(record.scope.clone()).or_default();
        if record.checks.is_empty() {
            items.push(AuditItem::fail(
                "发布合规",
                format!(
                    "{} 无检查项（release_status={}）",
                    record.version, record.release_status
                ),
            ));
            continue;
        }
        for check in &record.checks {
            let name = audit_check_name(&check.name);
            let detail = format!("{}（{}）：{}", record.version, check.name, check.detail);
            if check.passed {
                items.push(AuditItem::pass(name, detail));
            } else {
                items.push(AuditItem::fail(name, detail));
            }
        }
    }
    map.into_iter().collect()
}

/// 契约声明的 scope 列表，`root` 恒在。
fn registered_scopes(repo_path: &Path) -> Vec<(String, PathBuf)> {
    let mut scopes: Vec<(String, PathBuf)> = contract::load_scopes(repo_path)
        .into_iter()
        .map(|s| (s.name, repo_path.join(s.dir)))
        .collect();
    if !scopes.iter().any(|(name, _)| name == "root") {
        scopes.push(("root".to_string(), repo_path.to_path_buf()));
    }
    scopes
}

/// 契约外 scope 的 tag：逐条报违规，不再深究其余对账。
fn stray_group(
    tags_map: &HashMap<String, Vec<String>>,
    registered: &[(String, PathBuf)],
) -> Option<(String, Vec<AuditItem>)> {
    let mut stray_scopes: Vec<&String> = tags_map
        .keys()
        .filter(|scope| !registered.iter().any(|(name, _)| name == *scope))
        .collect();
    stray_scopes.sort();

    let mut items = Vec::new();
    for scope in stray_scopes {
        let mut tags: Vec<&String> = tags_map[scope].iter().collect();
        tags.sort();
        for tag in tags {
            items.push(AuditItem::fail(
                "scope 归属",
                format!("契约外 scope `{}` 的 tag: {}", scope, tag),
            ));
        }
    }
    if items.is_empty() {
        return None;
    }
    Some(("(未登记)".to_string(), items))
}

// ═══════════════════════════════════════════════════════════════════════
// 对账（纯函数）
// ═══════════════════════════════════════════════════════════════════════

/// 有违规则逐条输出，否则输出一条通过汇总。
fn emit(items: &mut Vec<AuditItem>, name: &'static str, violations: Vec<AuditItem>, ok: String) {
    if violations.is_empty() {
        items.push(AuditItem::pass(name, ok));
    } else {
        items.extend(violations);
    }
}

/// 对账一个 scope 的事实。纯函数：输入事实，输出违规清单。
fn reconcile(facts: &ScopeFacts, releases: Option<&[ReleaseFact]>) -> Vec<AuditItem> {
    let mut items = Vec::new();

    // ── 规则 1：版本格式 ────────────────────────────────────────────
    let mut violations = Vec::new();
    for t in &facts.tags {
        if !contract::validate_version(&t.tag) {
            violations.push(AuditItem::fail(
                "版本格式",
                format!("不符合 scope/vX.Y.Z 命名规范: {}", t.tag),
            ));
        }
    }
    emit(
        &mut items,
        "版本格式",
        violations,
        format!("{} 个 tag 全部符合 scope/vX.Y.Z", facts.tags.len()),
    );

    // ── 规则 2：Release 对账（tag↔Release、唯一性、Draft）──────────
    let mut violations = Vec::new();
    match releases {
        None => items.push(AuditItem::skip(
            "Release 对账",
            "无 GitHub 远程或 gh 不可用，跳过",
        )),
        Some(all) => {
            let in_scope: Vec<&ReleaseFact> = all
                .iter()
                .filter(|r| scope_of(&r.name) == facts.name)
                .collect();

            // 同名 Release 不得重复
            let mut counts: HashMap<&str, usize> = HashMap::new();
            for r in &in_scope {
                *counts.entry(r.name.as_str()).or_insert(0) += 1;
            }
            let mut names: Vec<&str> = counts.keys().copied().collect();
            names.sort();
            for name in names {
                if counts[name] > 1 {
                    violations.push(AuditItem::fail(
                        "Release 对账",
                        format!("{} 存在 {} 个同名 Release", name, counts[name]),
                    ));
                }
            }

            // Draft = 发布未完成
            let mut drafts: Vec<&str> = in_scope
                .iter()
                .filter(|r| r.is_draft)
                .map(|r| r.name.as_str())
                .collect();
            drafts.sort();
            for name in drafts {
                violations.push(AuditItem::fail(
                    "Release 对账",
                    format!("{} 是 Draft，发布未完成", name),
                ));
            }

            let rel_names: HashSet<&str> = in_scope.iter().map(|r| r.name.as_str()).collect();
            let tag_names: HashSet<&str> = facts.tags.iter().map(|t| t.tag.as_str()).collect();

            // tag 必须有同名 Release
            for t in &facts.tags {
                if rel_names.contains(t.tag.as_str()) {
                    continue;
                }
                if t.prerelease() {
                    violations.push(AuditItem::warn(
                        "Release 对账",
                        format!("预发布 {} 无同名 Release", t.tag),
                    ));
                } else {
                    violations.push(AuditItem::fail(
                        "Release 对账",
                        format!("正式版 {} 无同名 Release", t.tag),
                    ));
                }
            }

            // Release 必须有同名 tag
            let mut orphan: Vec<&str> = in_scope
                .iter()
                .filter(|r| !tag_names.contains(r.name.as_str()))
                .map(|r| r.name.as_str())
                .collect();
            orphan.sort();
            for name in orphan {
                violations.push(AuditItem::fail(
                    "Release 对账",
                    format!("{} 无同名 tag", name),
                ));
            }

            emit(
                &mut items,
                "Release 对账",
                violations,
                format!(
                    "{} 个 tag 与 {} 个 Release 一一对应",
                    facts.tags.len(),
                    in_scope.len()
                ),
            );
        }
    }

    // ── 规则 3：tag ↔ CHANGELOG ────────────────────────────────────
    let mut violations = Vec::new();
    if let Some(err) = &facts.changelog_error {
        violations.push(AuditItem::fail(
            "tag ↔ CHANGELOG",
            format!("CHANGELOG 解析失败: {}", err),
        ));
    } else if let Some(cl) = &facts.changelog {
        let entries: HashSet<String> = cl
            .versions()
            .iter()
            .filter(|v| semver::Version::parse(v).is_ok())
            .map(|s| s.to_string())
            .collect();
        let tag_versions: HashSet<&str> = facts.tags.iter().map(|t| t.version.as_str()).collect();

        for t in &facts.tags {
            if entries.contains(&t.version) {
                continue;
            }
            if t.prerelease() {
                violations.push(AuditItem::warn(
                    "tag ↔ CHANGELOG",
                    format!("预发布 tag {} 无 CHANGELOG 条目", t.tag),
                ));
            } else {
                violations.push(AuditItem::fail(
                    "tag ↔ CHANGELOG",
                    format!("正式版 tag {} 无 CHANGELOG 条目", t.tag),
                ));
            }
        }

        let mut missing: Vec<&String> = entries
            .iter()
            .filter(|v| !tag_versions.contains(v.as_str()))
            .collect();
        missing.sort();
        for v in missing {
            if v.contains('-') {
                violations.push(AuditItem::warn(
                    "tag ↔ CHANGELOG",
                    format!("预发布条目 {} 无对应 tag", v),
                ));
            } else {
                violations.push(AuditItem::fail(
                    "tag ↔ CHANGELOG",
                    format!("正式版条目 {} 无对应 tag", v),
                ));
            }
        }

        emit(
            &mut items,
            "tag ↔ CHANGELOG",
            violations,
            format!(
                "{} 个 tag 与 {} 个 CHANGELOG 条目一一对应",
                facts.tags.len(),
                entries.len()
            ),
        );
    } else {
        // 无 CHANGELOG 文件：正式版必须有，预发布不强求
        for t in facts.tags.iter().filter(|t| !t.prerelease()) {
            violations.push(AuditItem::fail(
                "tag ↔ CHANGELOG",
                format!("正式版 {} 缺 CHANGELOG（文件不存在）", t.tag),
            ));
        }
        emit(
            &mut items,
            "tag ↔ CHANGELOG",
            violations,
            "无 CHANGELOG 文件（无正式版 tag）".to_string(),
        );
    }

    // ── 规则 4：Release body 与 CHANGELOG 同步 ─────────────────────
    // 依赖 Release 数据；规则 2 已降级时不再重复输出。
    if let Some(all) = releases {
        let rel_map: HashMap<&str, &ReleaseFact> =
            all.iter().map(|r| (r.name.as_str(), r)).collect();
        let mut violations = Vec::new();
        let mut checked = 0;
        for t in facts.tags.iter().filter(|t| !t.prerelease()) {
            // tag 无 Release 的情况由规则 2 负责，此处不重复报
            let rel = match rel_map.get(t.tag.as_str()) {
                Some(r) => r,
                None => continue,
            };
            // CHANGELOG 缺条目的情况由规则 3 负责
            let notes = match facts
                .changelog
                .as_ref()
                .and_then(|cl| cl.release_notes(&t.version))
            {
                Some(n) => n,
                None => continue,
            };
            checked += 1;
            if rel.body.trim() != notes.trim() {
                violations.push(AuditItem::fail(
                    "Release body",
                    format!("{} 的 body 与 CHANGELOG 不同步", t.tag),
                ));
            }
        }
        emit(
            &mut items,
            "Release body",
            violations,
            format!("{} 个正式版 Release body 与 CHANGELOG 一致", checked),
        );
    }

    // ── 规则 5：配置版本与最新 tag 一致 ─────────────────────────────
    // 口径为最新 tag（含预发布）：预发布期间配置版本领先正式版是正常状态，
    // publish 会在同一次动作里 bump 配置并打 tag，二者始终应相等。
    let latest_tag = facts
        .tags
        .iter()
        .filter(|t| t.semver.is_some())
        .max_by(|a, b| a.semver.cmp(&b.semver));
    if let Some(latest) = latest_tag {
        let versioned: Vec<&(String, Option<String>)> = facts
            .config_versions
            .iter()
            .filter(|(_, v)| v.is_some())
            .collect();
        if versioned.is_empty() {
            items.push(AuditItem::skip("配置版本", "无版本化配置文件，跳过"));
        } else {
            let mut violations = Vec::new();
            for (file, v) in &versioned {
                let matches = v
                    .as_deref()
                    .map(|cv| contract::versions_equal(cv, &latest.version))
                    .unwrap_or(true);
                if !matches {
                    violations.push(AuditItem::fail(
                        "配置版本",
                        format!(
                            "{} = {}，与最新 tag {} 不一致",
                            file,
                            v.as_deref().unwrap_or("?"),
                            latest.version
                        ),
                    ));
                }
            }
            emit(
                &mut items,
                "配置版本",
                violations,
                format!("{} 个配置文件版本 = {}", versioned.len(), latest.version),
            );
        }
    }

    // ── 规则 6：包元数据完整性 ────────────────────────────────
    match &facts.package_metadata {
        Some(meta) if meta.missing.is_empty() => items.push(AuditItem::pass(
            "包元数据",
            format!(
                "{} 必需字段齐全（{}）",
                meta.manifest,
                meta.required.join(" / ")
            ),
        )),
        Some(meta) => items.push(AuditItem::fail(
            "包元数据",
            format!(
                "{} 缺少必需字段: {}",
                meta.manifest,
                meta.missing.join(", ")
            ),
        )),
        None => items.push(AuditItem::skip("包元数据", "无受支持语言的清单文件，跳过")),
    }

    items
}

// ═══════════════════════════════════════════════════════════════════════
// 测试
// ═══════════════════════════════════════════════════════════════════════

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_reconcile_package_metadata_missing_fails() {
        let mut facts = clean_facts();
        facts.package_metadata = Some(crate::source::config_file::PackageMetadata {
            manifest: "Cargo.toml",
            required: vec!["description", "license", "repository"],
            missing: vec!["license"],
        });
        let items = reconcile(&facts, Some(&clean_releases()));
        assert!(fails(&items)
            .iter()
            .any(|i| i.name == "包元数据" && i.detail.contains("license")));
    }

    #[test]
    fn test_reconcile_package_metadata_skipped_when_none() {
        let mut facts = clean_facts();
        facts.package_metadata = None;
        let items = reconcile(&facts, Some(&clean_releases()));
        assert!(items
            .iter()
            .any(|i| i.name == "包元数据" && i.detail.contains("跳过")));
    }

    #[test]
    fn test_audits_to_groups() {
        let audits = vec![super::super::remote::ReleaseAudit {
            repo: "r".into(),
            scope: "cli".into(),
            version: "cli/v1.0.0".into(),
            prerelease: false,
            release_status: "published".into(),
            checks: vec![
                super::super::remote::AuditCheck {
                    name: "plan".into(),
                    passed: true,
                    detail: "plan 已完成".into(),
                },
                super::super::remote::AuditCheck {
                    name: "audit_test".into(),
                    passed: false,
                    detail: "缺失".into(),
                },
            ],
            passed: false,
        }];
        let groups = audits_to_groups(&audits);
        assert_eq!(groups.len(), 1);
        assert_eq!(groups[0].0, "cli");
        let items = &groups[0].1;
        assert_eq!(items.len(), 2);
        assert!(items[0].passed);
        assert_eq!(items[0].name, "plan");
        assert!(!items[1].passed);
        assert_eq!(items[1].name, "audit_test");
    }

    fn tag(full: &str) -> TagFact {
        TagFact::new(full)
    }

    fn rel(name: &str, draft: bool, body: &str) -> ReleaseFact {
        ReleaseFact {
            name: name.to_string(),
            is_draft: draft,
            body: body.to_string(),
        }
    }

    /// 造一个全合规的 scope：1 个正式版 tag + Release + CHANGELOG 条目 + 配置。
    fn clean_facts() -> ScopeFacts {
        ScopeFacts {
            name: "cli".into(),
            tags: vec![tag("cli/v1.0.0")],
            changelog: Changelog::from_str("## [1.0.0]\n\nnotes\n").ok(),
            changelog_error: None,
            config_versions: vec![("Cargo.toml".to_string(), Some("1.0.0".to_string()))],
            package_metadata: Some(crate::source::config_file::PackageMetadata {
                manifest: "Cargo.toml",
                required: vec!["description", "license", "repository"],
                missing: vec![],
            }),
        }
    }

    fn clean_releases() -> Vec<ReleaseFact> {
        vec![rel("cli/v1.0.0", false, "notes")]
    }

    fn fails(items: &[AuditItem]) -> Vec<&AuditItem> {
        items.iter().filter(|i| !i.passed).collect()
    }

    fn warns(items: &[AuditItem]) -> Vec<&AuditItem> {
        items.iter().filter(|i| i.warn).collect()
    }

    #[test]
    fn test_reconcile_all_clean() {
        let items = reconcile(&clean_facts(), Some(&clean_releases()));
        assert!(fails(&items).is_empty(), "应全通过: {:?}", fails(&items));
        assert!(warns(&items).is_empty(), "不应有警告: {:?}", warns(&items));
        assert!(items.len() >= 5, "五条规则都应有输出: {:?}", items);
    }

    #[test]
    fn test_reconcile_formal_tag_without_release() {
        let facts = clean_facts();
        let items = reconcile(&facts, Some(&[]));
        assert!(fails(&items)
            .iter()
            .any(|i| i.detail.contains("cli/v1.0.0 无同名 Release")
                || i.detail.contains("正式版 cli/v1.0.0 无同名 Release")));
    }

    #[test]
    fn test_reconcile_prerelease_tag_without_release_warns() {
        let mut facts = clean_facts();
        facts.tags.push(tag("cli/v1.1.0-rc.1"));
        facts.changelog = Changelog::from_str("## [1.1.0-rc.1]\n\nx\n## [1.0.0]\n\nnotes\n").ok();
        facts.config_versions = vec![("Cargo.toml".to_string(), Some("1.1.0-rc.1".to_string()))];
        let items = reconcile(&facts, Some(&clean_releases()));
        assert!(
            fails(&items).is_empty(),
            "预发布缺 Release 不判红: {:?}",
            fails(&items)
        );
        assert!(warns(&items)
            .iter()
            .any(|i| i.detail.contains("cli/v1.1.0-rc.1 无同名 Release")));
    }

    #[test]
    fn test_reconcile_duplicate_release() {
        let mut rels = clean_releases();
        rels.push(rel("cli/v1.0.0", false, "other"));
        let items = reconcile(&clean_facts(), Some(&rels));
        assert!(fails(&items)
            .iter()
            .any(|i| i.detail.contains("存在 2 个同名 Release")));
    }

    #[test]
    fn test_reconcile_draft_release() {
        let mut rels = clean_releases();
        rels[0].is_draft = true;
        let items = reconcile(&clean_facts(), Some(&rels));
        assert!(fails(&items).iter().any(|i| i.detail.contains("Draft")));
    }

    #[test]
    fn test_reconcile_release_without_tag() {
        let mut rels = clean_releases();
        rels.push(rel("cli/v9.9.9", false, "x"));
        let items = reconcile(&clean_facts(), Some(&rels));
        assert!(fails(&items)
            .iter()
            .any(|i| i.detail.contains("cli/v9.9.9 无同名 tag")));
    }

    #[test]
    fn test_reconcile_formal_tag_without_changelog_entry() {
        let mut facts = clean_facts();
        facts.tags.push(tag("cli/v1.0.1"));
        facts.changelog = Changelog::from_str("## [1.0.0]\n\nnotes\n").ok();
        let items = reconcile(&facts, Some(&clean_releases()));
        assert!(fails(&items)
            .iter()
            .any(|i| i.detail.contains("正式版 tag cli/v1.0.1 无 CHANGELOG 条目")));
    }

    #[test]
    fn test_reconcile_prerelease_tag_without_changelog_entry_warns() {
        let mut facts = clean_facts();
        facts.tags.push(tag("cli/v1.1.0-rc.1"));
        facts.changelog = Changelog::from_str("## [1.0.0]\n\nnotes\n").ok();
        facts.config_versions = vec![("Cargo.toml".to_string(), Some("1.1.0-rc.1".to_string()))];
        let items = reconcile(&facts, Some(&clean_releases()));
        assert!(
            fails(&items).is_empty(),
            "预发布缺条目不判红: {:?}",
            fails(&items)
        );
        assert!(warns(&items).iter().any(|i| i
            .detail
            .contains("预发布 tag cli/v1.1.0-rc.1 无 CHANGELOG 条目")));
    }

    #[test]
    fn test_reconcile_changelog_entry_without_tag() {
        let mut facts = clean_facts();
        facts.changelog = Changelog::from_str("## [1.0.1]\n\nx\n## [1.0.0]\n\nnotes\n").ok();
        let items = reconcile(&facts, Some(&clean_releases()));
        assert!(fails(&items)
            .iter()
            .any(|i| i.detail.contains("正式版条目 1.0.1 无对应 tag")));
    }

    #[test]
    fn test_reconcile_body_mismatch() {
        let rels = vec![rel("cli/v1.0.0", false, "stale body")];
        let items = reconcile(&clean_facts(), Some(&rels));
        assert!(fails(&items)
            .iter()
            .any(|i| i.name == "Release body" && i.detail.contains("不同步")));
    }

    #[test]
    fn test_reconcile_body_match_passes() {
        let items = reconcile(&clean_facts(), Some(&clean_releases()));
        assert!(items
            .iter()
            .any(|i| i.name == "Release body" && i.passed && !i.warn));
    }

    #[test]
    fn test_reconcile_config_mismatch() {
        let mut facts = clean_facts();
        facts.config_versions = vec![("Cargo.toml".to_string(), Some("0.9.0".to_string()))];
        let items = reconcile(&facts, Some(&clean_releases()));
        assert!(fails(&items)
            .iter()
            .any(|i| i.name == "配置版本" && i.detail.contains("0.9.0")));
    }

    #[test]
    fn test_reconcile_config_skipped_without_tags() {
        let mut facts = clean_facts();
        facts.tags = vec![];
        facts.changelog = None;
        facts.config_versions = vec![("Cargo.toml".to_string(), Some("0.9.0".to_string()))];
        let items = reconcile(&facts, Some(&[]));
        assert!(
            !items.iter().any(|i| i.name == "配置版本"),
            "无 tag 时不查配置: {:?}",
            items
        );
    }

    #[test]
    fn test_reconcile_config_aligns_with_prerelease_tag() {
        // 预发布期间配置版本领先正式版是正常状态，应与最新 tag（含预发布）对齐
        let mut facts = clean_facts();
        facts.tags = vec![tag("cli/v1.1.0-rc.1")];
        facts.changelog = Changelog::from_str("## [1.1.0-rc.1]\n\nx\n").ok();
        facts.config_versions = vec![("Cargo.toml".to_string(), Some("1.1.0-rc.1".to_string()))];
        let items = reconcile(&facts, Some(&[rel("cli/v1.1.0-rc.1", false, "x")]));
        assert!(
            items.iter().any(|i| i.name == "配置版本" && i.passed),
            "配置对齐预发布 tag 应通过: {:?}",
            items
        );
    }

    #[test]
    fn test_reconcile_releases_unavailable_degrades() {
        let items = reconcile(&clean_facts(), None);
        assert!(
            fails(&items).is_empty(),
            "环境缺失不判红: {:?}",
            fails(&items)
        );
        assert!(items
            .iter()
            .any(|i| i.name == "Release 对账" && i.passed && i.detail.contains("跳过")));
    }

    #[test]
    fn test_reconcile_no_changelog_file_formal_fails() {
        let mut facts = clean_facts();
        facts.changelog = None;
        let items = reconcile(&facts, Some(&clean_releases()));
        assert!(fails(&items)
            .iter()
            .any(|i| i.detail.contains("缺 CHANGELOG（文件不存在）")));
    }

    #[test]
    fn test_reconcile_bad_tag_format() {
        let mut facts = clean_facts();
        facts.tags.push(TagFact::new("hotfix123"));
        let items = reconcile(&facts, Some(&clean_releases()));
        assert!(fails(&items)
            .iter()
            .any(|i| i.name == "版本格式" && i.detail.contains("hotfix123")));
    }

    #[test]
    fn test_reconcile_unreleased_entry_ignored() {
        let mut facts = clean_facts();
        facts.changelog = Changelog::from_str("## [Unreleased]\n\nx\n## [1.0.0]\n\nnotes\n").ok();
        let items = reconcile(&facts, Some(&clean_releases()));
        assert!(
            !items.iter().any(|i| i.detail.contains("Unreleased")),
            "Unreleased 不参与对账: {:?}",
            items
        );
    }

    #[test]
    fn test_reconcile_empty_scope_does_not_panic() {
        let facts = ScopeFacts {
            name: "empty".into(),
            tags: vec![],
            changelog: None,
            changelog_error: None,
            config_versions: vec![],
            package_metadata: None,
        };
        let items = reconcile(&facts, Some(&[]));
        assert!(fails(&items).is_empty());
    }

    #[test]
    fn test_scope_of() {
        assert_eq!(scope_of("cli/v1.0.0"), "cli");
        assert_eq!(scope_of("v1.0.0"), "root");
    }

    #[test]
    fn test_stray_group_reports_unregistered() {
        let mut tags_map: HashMap<String, Vec<String>> = HashMap::new();
        tags_map.insert("lite".into(), vec!["lite/v0.1.0-alpha.1".to_string()]);
        tags_map.insert("cli".into(), vec!["cli/v1.0.0".to_string()]);
        let registered = vec![("cli".to_string(), PathBuf::from("/x"))];
        let result = stray_group(&tags_map, &registered);
        assert!(result.is_some(), "契约外 scope 应成组");
        let (group, items) = result.unwrap();
        assert_eq!(group, "(未登记)");
        assert_eq!(items.len(), 1);
        assert!(!items[0].passed);
        assert!(items[0].detail.contains("lite/v0.1.0-alpha.1"));
    }

    #[test]
    fn test_stray_group_none_when_all_registered() {
        let mut tags_map: HashMap<String, Vec<String>> = HashMap::new();
        tags_map.insert("cli".into(), vec!["cli/v1.0.0".to_string()]);
        let registered = vec![("cli".to_string(), PathBuf::from("/x"))];
        assert!(stray_group(&tags_map, &registered).is_none());
    }

    #[test]
    fn test_audit_unknown_scope_errors() {
        let d = tempfile::tempdir().unwrap();
        let result = audit(d.path(), Some("nonexistent"));
        assert!(result.is_err(), "不存在的 scope 应报错");
    }

    #[test]
    fn test_audit_no_scopes_errors_on_empty_contract() {
        // 无契约时 root 恒在，audit 应返回 root 组而非报错
        let d = tempfile::tempdir().unwrap();
        let result = audit(d.path(), None);
        assert!(result.is_ok());
        let groups = result.unwrap();
        assert!(groups.iter().any(|(name, _)| name == "root"));
    }
}
