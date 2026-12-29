use std::path::{Path, PathBuf};

use super::plan::{build_plan, print_plan, validate_plan, ReleasePlan};
use super::PublishTarget;
use crate::contract::ReleaseSourceType;
use crate::provider::ProviderClient;
use crate::source::changelog::write_changelog_content;
use crate::source::git::worktree;

/// 发布版本。三阶段架构：Plan（只读）→ Confirm → Execute（只写）。
///
/// 阶段一 Plan：计算版本号、配置文件 diff、CHANGELOG 内容、Lockfile 需求，不写盘。
/// 阶段二 Confirm：展示计划给用户，确认后进入 Execute。
/// 阶段三 Execute：写文件、git commit、git tag、push、GitHub Release。
///
/// `version` 为 None 时自动检测。`dry_run` 为 true 时只打印不执行。
pub fn publish(
    version: Option<&str>,
    repo_path: &Path,
    yes: bool,
    force: bool,
    dry_run: bool,
    registry: Option<PublishTarget>,
) -> Result<(), Box<dyn std::error::Error>> {
    // ── Phase 1: Plan（只读）───────────────────────────────────────
    let version = resolve_version(version, repo_path, dry_run)?;
    if dry_run {
        print_dry_run_preview(&version);
        return Ok(());
    }

    let plan = build_plan(repo_path, &version, force)?;
    validate_plan(&plan)?;

    let source = super::release_source_type(repo_path);
    // release 事实源：publish 前校验 provider 账本 readiness（与 POST /releases 同源）
    if source == ReleaseSourceType::Release {
        let client = ProviderClient::from_env();
        let repo = crate::plan::resolve_repo(None, repo_path);
        let scope = super::scope_name_of(&plan.version);
        let bare = super::provider_bare_version(&plan.version);
        check_readiness(&client, &repo, &scope, &bare)?;
    }

    // ── Phase 2: Confirm ─────────────────────────────────────────
    print_plan(&plan);
    confirm_or_abort(yes, &plan.version)?;

    // ── Phase 3: Execute（只写）────────────────────────────────
    execute_plan(&plan, repo_path, registry, source)?;

    if source == ReleaseSourceType::Release {
        println!(
            "✓ 版本 {} 已登记发布（staged），由 CI 完成发布",
            plan.version
        );
    } else {
        println!("✓ 版本 {} 已发布", plan.version);
    }
    Ok(())
}

fn resolve_version(
    version: Option<&str>,
    repo_path: &Path,
    dry_run: bool,
) -> Result<String, Box<dyn std::error::Error>> {
    match version {
        Some(v) => {
            if !super::validate_version(v) {
                return Err(format!("版本号格式错误: {}", v).into());
            }
            Ok(v.to_string())
        }
        None => {
            let result = super::detect::detect_version(repo_path)?;
            if dry_run {
                println!("\n💡 建议版本: {}", result.version);
                println!("   使用 -v 指定版本执行发布，或直接运行不加 --dry-run");
            }
            Ok(result.version)
        }
    }
}

fn print_dry_run_preview(version: &str) {
    println!("\n💡 预览发布: {}", version);
    println!("   将更新 Cargo.toml/pyproject.toml 版本号");
    println!("   将更新 CHANGELOG.md");
    println!("   将创建 git tag 并推送到远端");
    println!("   将创建 GitHub Release");
    println!("   使用 -y 跳过确认直接发布");
}

fn confirm_or_abort(yes: bool, version: &str) -> Result<(), Box<dyn std::error::Error>> {
    if !yes && !super::confirm_release(version, false) {
        Err("已取消发布".into())
    } else {
        Ok(())
    }
}

// ═══════════════════════════════════════════════════════════════════════
// Execute 阶段（所有写操作集中在此）
// ═══════════════════════════════════════════════════════════════════════

/// 执行发布计划的所有写操作。
fn execute_plan(
    plan: &ReleasePlan,
    repo_path: &Path,
    registry: Option<PublishTarget>,
    source: ReleaseSourceType,
) -> Result<(), Box<dyn std::error::Error>> {
    // 1. 强制重新发布时清理旧 tag 和 Release（仅 tag 事实源）
    if plan.force {
        if source == ReleaseSourceType::Tag {
            prepare_force_release(&plan.version, repo_path);
        } else {
            eprintln!(
                "ℹ release 事实源下 --force 不清理旧 tag / Release（由 provider 发布记录管理）"
            );
        }
    }

    // 2. 写配置文件
    write_config_files(plan);

    // 3. 同步 Cargo.lock（若需要）
    let lock_changed = maybe_update_lockfile(plan);

    // 4. 写 CHANGELOG
    let changelog_written = maybe_write_changelog(plan, repo_path);

    // 5. Git 提交
    git_commit_all(
        plan,
        repo_path,
        lock_changed || changelog_written || !plan.config_updates.is_empty(),
    );

    // 6. 按事实源发布：tag → tag/push/GitHub Release；release → provider 登记 + workflow_dispatch
    match source {
        ReleaseSourceType::Tag => {
            execute_release(&plan.version, repo_path, &plan.scope_dir, registry)?
        }
        ReleaseSourceType::Release => execute_provider_release(plan, repo_path, registry)?,
    }

    Ok(())
}

/// 发布就绪门禁（纯函数部分）：未就绪时返回带缺失项的错误说明。
fn readiness_error(readiness: &super::remote::Readiness) -> Option<String> {
    if readiness.ready {
        return None;
    }
    let missing = if readiness.missing.is_empty() {
        "未知".to_string()
    } else {
        readiness.missing.join(", ")
    };
    Some(format!("发布就绪检查未通过：缺少 {}", missing))
}

/// 读取 provider 账本并校验发布就绪，未就绪阻断发布。
fn check_readiness(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
) -> Result<(), Box<dyn std::error::Error>> {
    let ledger = super::remote::fetch_ledger(client, repo, scope, version)
        .map_err(|e| format!("读取 provider 发布账本失败: {}", e))?;
    if let Some(err) = readiness_error(&ledger.readiness) {
        return Err(err.into());
    }
    Ok(())
}

/// release 事实源发布：先登记 provider 发布记录（staged），再触发 CI workflow。
/// 两步失败都只告警，不阻断发布流程。
fn execute_provider_release(
    plan: &ReleasePlan,
    repo_path: &Path,
    registry: Option<PublishTarget>,
) -> Result<(), Box<dyn std::error::Error>> {
    let changelog_path = changelog_for_notes(repo_path, &plan.scope_dir);
    let notes = super::extract_notes(&plan.version, &changelog_path).unwrap_or_default();
    if notes.trim().is_empty() {
        return Err(format!(
            "CHANGELOG 中 {} 版本段没有内容，无法登记发布说明；请先补写再发布",
            plan.version
        )
        .into());
    }

    let repo = crate::plan::resolve_repo(None, repo_path);
    let scope = super::scope_name_of(&plan.version);
    let full_version = super::provider_release_version(&plan.version);
    let body = super::remote::ReleaseCreateBody {
        repo: &repo,
        scope: if scope == "root" { "" } else { &scope },
        version: &full_version,
        notes: notes.trim(),
        status: super::remote::RELEASE_STATUS_STAGED,
        reported_by: "cli",
    };
    let client = ProviderClient::from_env();
    match super::remote::create_release(&client, &body) {
        Ok(_) => println!("✓ 已向 provider 登记发布记录（staged）：{}", full_version),
        Err(e) => eprintln!("⚠ provider 发布登记失败（仅告警，不阻断）: {}", e),
    }

    dispatch_ci_workflow(repo_path, &scope, &full_version);

    if let Some(reg) = registry {
        println!("  {:?} 由 CI 自动发布，无需本地操作", reg);
    }
    Ok(())
}

/// 触发契约的 `scopes[].ci_workflow`（版本号走 workflow_dispatch 输入）。
fn dispatch_ci_workflow(repo_path: &Path, scope: &str, version: &str) {
    let contract = crate::contract::load(repo_path);
    let workflow = contract
        .scopes
        .iter()
        .find(|s| s.name == scope || (scope == "root" && s.dir == "."))
        .and_then(|s| s.ci_workflow.clone())
        .filter(|w| !w.trim().is_empty());
    let workflow = match workflow {
        Some(w) => w,
        None => {
            eprintln!(
                "⚠ 契约中 scope `{}` 未配置 ci_workflow，跳过 workflow_dispatch（仅告警）",
                scope
            );
            return;
        }
    };
    let gh_repo = match super::get_remote_repo(repo_path) {
        Some(r) => r,
        None => {
            eprintln!("⚠ 未配置 GitHub 远程仓库，跳过 workflow_dispatch（仅告警）");
            return;
        }
    };
    match crate::platform::gh::dispatch_workflow(&workflow, &gh_repo, version) {
        Ok(()) => println!("✓ 已触发 CI workflow `{}`（version={}）", workflow, version),
        Err(e) => eprintln!(
            "⚠ 触发 CI workflow `{}` 失败（仅告警，不阻断）: {}",
            workflow, e
        ),
    }
}

fn prepare_force_release(version: &str, repo_path: &Path) {
    if let Some(repo) = super::get_remote_repo(repo_path) {
        eprintln!("🔁 强制重新发布，清理旧资源...");
        super::delete_release(version, &repo);
    }
    super::delete_remote_tag(version, repo_path);
    super::delete_local_tag(version, repo_path);
}

/// 写入所有待更新的配置文件。
fn write_config_files(plan: &ReleasePlan) {
    for update in &plan.config_updates {
        std::fs::write(&update.path, &update.new_content).ok();
        let name = update.path.file_name().unwrap_or_default();
        println!("✓ {} 版本已更新为 {}", name.to_string_lossy(), plan.ver);
    }
}

/// 若需要则同步 Cargo.lock，返回 true 表示文件有变更。
fn maybe_update_lockfile(plan: &ReleasePlan) -> bool {
    if !plan.lockfile_needs_update {
        return false;
    }
    // 备份当前内容以便比较
    let lock_path = plan.scope_dir.join("Cargo.lock");
    let before = std::fs::read_to_string(&lock_path).unwrap_or_default();

    let ok = std::process::Command::new("cargo")
        .args(["generate-lockfile"])
        .current_dir(&plan.scope_dir)
        .output()
        .map(|o| o.status.success())
        .unwrap_or(false);
    if !ok {
        eprintln!("⚠ cargo generate-lockfile 失败，Cargo.lock 可能未同步");
        return false;
    }

    let after = std::fs::read_to_string(&lock_path).unwrap_or_default();
    if after == before {
        println!("✓ Cargo.lock 已是最新，无需变更");
        false
    } else {
        println!("✓ Cargo.lock 已同步");
        true
    }
}

/// 若 Plan 中包含了 CHANGELOG 新内容则写入文件，返回 true。
fn maybe_write_changelog(plan: &ReleasePlan, repo_path: &Path) -> bool {
    let content = match &plan.changelog_content {
        Some(c) => c,
        None => return false,
    };
    match write_changelog_content(repo_path, &plan.scope_dir, &plan.version, content) {
        Ok(Some(_)) => {
            println!("✓ CHANGELOG.md 已更新（版本 {})", plan.ver);
            true
        }
        Ok(None) => false,
        Err(e) => {
            eprintln!("⚠ CHANGELOG 写入失败: {}", e);
            false
        }
    }
}

/// Git add + commit 所有变更文件。
fn git_commit_all(plan: &ReleasePlan, repo_path: &Path, anything_changed: bool) {
    if !anything_changed {
        return;
    }

    // 收集待 stage 的文件（相对于 repo 根）
    let mut to_stage: Vec<PathBuf> = Vec::new();
    for f in &["Cargo.toml", "pyproject.toml", "Cargo.lock", "CHANGELOG.md"] {
        let path = plan.scope_dir.join(f);
        if path.exists() {
            to_stage.push(path);
        }
    }
    worktree::stage_files(repo_path, &to_stage);

    // Commit
    let msg = match (&plan.changelog_content, plan.config_updates.is_empty()) {
        (Some(_), _) => format!("chore: add CHANGELOG entry for {}", plan.ver),
        (None, false) => format!("chore: bump version to {}", plan.ver),
        _ => format!("chore: prepare release {}", plan.ver),
    };
    worktree::commit(repo_path, &msg);
    println!("✓ Git 提交: {}", msg);
}

/// Release 正文取哪份 CHANGELOG：scope 自己的优先，没有才回退到仓根。
///
/// scope 与仓根同目录（`root`）时两份路径相同。
fn changelog_for_notes(repo_path: &Path, scope_dir: &Path) -> PathBuf {
    let scoped = scope_dir.join("CHANGELOG.md");
    if scoped.exists() {
        scoped
    } else {
        repo_path.join("CHANGELOG.md")
    }
}

fn execute_release(
    version: &str,
    repo_path: &Path,
    scope_dir: &Path,
    registry: Option<PublishTarget>,
) -> Result<(), Box<dyn std::error::Error>> {
    // 正文先行校验：CHANGELOG 段为空时 Release 会发成空正文，不能等到建好 Release 才发现
    let changelog_path = changelog_for_notes(repo_path, scope_dir);
    let notes = super::extract_notes(version, &changelog_path).unwrap_or_default();
    if notes.trim().is_empty() {
        return Err(format!(
            "CHANGELOG 中 {} 版本段没有内容，Release 正文会是空的；请先补写再发布",
            version
        )
        .into());
    }
    let prerelease = super::is_prerelease(version);

    if !super::create_tag(version, repo_path) {
        return Err(format!("创建标签 {} 失败", version).into());
    }
    if let Err(e) = super::push_tag(version, repo_path) {
        super::rollback_tag(version, repo_path);
        return Err(format!("推送标签失败: {}", e).into());
    }
    println!("✓ 标签 {} 已创建并推送", version);

    if let Some(repo) = super::get_remote_repo(repo_path) {
        if !super::create_release(version, &notes, &repo, prerelease) {
            super::rollback_tag(version, repo_path);
            return Err("创建 GitHub Release 失败".into());
        }
        let kind = if prerelease {
            "预发布"
        } else {
            "正式发布"
        };
        println!("✓ GitHub Release {} 已创建（{}）", version, kind);
        println!("  https://github.com/{}/releases/tag/{}", repo, version);
    }
    if let Some(reg) = registry {
        println!("  {:?} 由 CI 自动发布，无需本地操作", reg);
    }
    Ok(())
}

// ═══════════════════════════════════════════════════════════════════════
// 测试
// ═══════════════════════════════════════════════════════════════════════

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
    fn test_publish_rejects_invalid_version() {
        assert!(publish(
            Some("bad"),
            tempfile::tempdir().unwrap().path(),
            true,
            false,
            false,
            None
        )
        .is_err());
    }

    #[test]
    fn test_publish_with_existing_changelog_entry() {
        // 自动生成依赖 LLM_API_KEY（无本地回退），此处预置版本条目验证发布主链路。
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        std::fs::write(
            d.path().join("CHANGELOG.md"),
            "# CHANGELOG\n\n## [1.0.0]\n\ncontent\n",
        )
        .unwrap();
        let result = publish(Some("v1.0.0"), d.path(), true, false, false, None);
        assert!(result.is_ok());
        let changelog = std::fs::read_to_string(d.path().join("CHANGELOG.md")).unwrap_or_default();
        assert!(changelog.contains("## [1.0.0]"));
    }

    #[test]
    fn test_execute_release_rejects_empty_notes() {
        // 版本段为空时不能建 tag / Release，否则 Release 正文就是空的
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        std::fs::write(d.path().join("CHANGELOG.md"), "## [1.0.0]\n\n").unwrap();
        let err = execute_release("v1.0.0", d.path(), d.path(), None).unwrap_err();
        assert!(err.to_string().contains("没有内容"), "应报正文为空: {err}");
        let tags = std::process::Command::new("git")
            .args(["tag"])
            .current_dir(d.path())
            .output()
            .unwrap();
        assert!(
            String::from_utf8_lossy(&tags.stdout).trim().is_empty(),
            "校验失败时不应创建 tag"
        );
    }

    #[test]
    fn test_publish_prerelease_writes_notes() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        std::fs::write(
            d.path().join("CHANGELOG.md"),
            "## [1.0.0-rc.1]\n\ncontent\n",
        )
        .unwrap();
        let r = publish(Some("v1.0.0-rc.1"), d.path(), true, false, false, None);
        assert!(r.is_ok(), "预发布应成功: {:?}", r.err());
        let notes = crate::release::extract_notes("v1.0.0-rc.1", &d.path().join("CHANGELOG.md"));
        assert!(
            notes.unwrap_or_default().contains("content"),
            "正文不能为空"
        );
    }

    #[test]
    fn test_publish_scoped_version_with_contract() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");

        let scope_dir = d.path().join("packages/cli");
        std::fs::create_dir_all(&scope_dir).unwrap();
        std::fs::write(
            scope_dir.join("Cargo.toml"),
            "[package]\nname = \"cli\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        std::fs::write(
            scope_dir.join("CHANGELOG.md"),
            "# CHANGELOG\n\n## [0.2.0]\n\ncontent\n",
        )
        .unwrap();

        // git add + commit 所有文件
        std::process::Command::new("git")
            .args(["add", "."])
            .current_dir(d.path())
            .output()
            .unwrap();
        std::process::Command::new("git")
            .args(["commit", "-m", "setup scope"])
            .current_dir(d.path())
            .output()
            .unwrap();

        let result = publish(Some("cli/v0.2.0"), d.path(), true, false, false, None);
        assert!(result.is_ok(), "publish 失败: {:?}", result.err());

        let cargo = std::fs::read_to_string(scope_dir.join("Cargo.toml")).unwrap();
        assert!(cargo.contains("version = \"0.2.0\""));
    }

    // ── Execute 阶段单元测试 ────────────────────────────────────────

    #[test]
    fn test_write_config_files_writes_disk() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("Cargo.toml"),
            "[package]\nname = \"test\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        let plan = ReleasePlan {
            version: "v0.2.0".into(),
            ver: "0.2.0".into(),
            repo_path: d.path().to_path_buf(),
            scope_dir: d.path().to_path_buf(),
            force: false,
            config_updates: vec![super::super::plan::ConfigUpdate {
                path: d.path().join("Cargo.toml"),
                new_content: "[package]\nname = \"test\"\nversion = \"0.2.0\"\n".into(),
            }],
            changelog_content: None,
            lockfile_needs_update: false,
        };
        write_config_files(&plan);
        let content = std::fs::read_to_string(d.path().join("Cargo.toml")).unwrap();
        assert!(content.contains("version = \"0.2.0\""));
    }

    #[test]
    fn test_maybe_update_lockfile_noop_when_not_needed() {
        let d = tempfile::tempdir().unwrap();
        let plan = ReleasePlan {
            version: "v0.2.0".into(),
            ver: "0.2.0".into(),
            repo_path: d.path().to_path_buf(),
            scope_dir: d.path().to_path_buf(),
            force: false,
            config_updates: vec![],
            changelog_content: None,
            lockfile_needs_update: false,
        };
        assert!(!maybe_update_lockfile(&plan));
    }

    #[test]
    fn test_changelog_for_notes_prefers_scope() {
        let d = tempfile::tempdir().unwrap();
        let root = d.path();
        let scope = root.join("src/lite");
        std::fs::create_dir_all(&scope).unwrap();
        std::fs::write(root.join("CHANGELOG.md"), "## [1.0.0]\n\nroot\n").unwrap();
        std::fs::write(scope.join("CHANGELOG.md"), "## [1.0.0]\n\nscope\n").unwrap();
        assert_eq!(
            changelog_for_notes(root, &scope),
            scope.join("CHANGELOG.md")
        );
    }

    #[test]
    fn test_changelog_for_notes_falls_back_to_root() {
        let d = tempfile::tempdir().unwrap();
        let root = d.path();
        let scope = root.join("src/lite");
        std::fs::create_dir_all(&scope).unwrap();
        std::fs::write(root.join("CHANGELOG.md"), "## [1.0.0]\n\nroot\n").unwrap();
        assert_eq!(changelog_for_notes(root, &scope), root.join("CHANGELOG.md"));
    }

    #[test]
    fn test_changelog_for_notes_root_scope_is_root() {
        let d = tempfile::tempdir().unwrap();
        let root = d.path();
        std::fs::write(root.join("CHANGELOG.md"), "## [1.0.0]\n\nroot\n").unwrap();
        assert_eq!(changelog_for_notes(root, root), root.join("CHANGELOG.md"));
    }

    #[test]
    fn test_readiness_error_ready_and_missing() {
        let ready = super::super::remote::Readiness {
            ready: true,
            missing: vec![],
        };
        assert!(readiness_error(&ready).is_none());

        let missing = super::super::remote::Readiness {
            ready: false,
            missing: vec!["revision".into(), "artifact".into()],
        };
        let msg = readiness_error(&missing).unwrap();
        assert!(msg.contains("revision"));
        assert!(msg.contains("artifact"));
    }

    #[test]
    fn test_execute_provider_release_rejects_empty_notes() {
        let d = tempfile::tempdir().unwrap();
        git_init(d.path());
        git_commit(d.path(), "init");
        std::fs::write(d.path().join("CHANGELOG.md"), "## [1.0.0]\n\n").unwrap();
        let plan = ReleasePlan {
            version: "v1.0.0".into(),
            ver: "1.0.0".into(),
            repo_path: d.path().to_path_buf(),
            scope_dir: d.path().to_path_buf(),
            force: false,
            config_updates: vec![],
            changelog_content: None,
            lockfile_needs_update: false,
        };
        let err = execute_provider_release(&plan, d.path(), None).unwrap_err();
        assert!(err.to_string().contains("没有内容"), "应报正文为空: {err}");
    }
}
