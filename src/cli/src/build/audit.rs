use std::collections::BTreeMap;
use std::path::{Path, PathBuf};

use crate::contract;
use crate::stage::report::{
    auto_report_client, config_provider_version, send_audit, AuditItem, AuditReportBody,
    REPORTED_BY_CLI,
};

/// 构建审计：检查编译器配置、CI 工作流、依赖声明、编译器警告。
pub fn audit(repo_path: &Path) {
    audit_with(repo_path, false);
}

/// 构建审计（可指定 `--summary`：按 scope 聚合 `cargo check` 警告）。
pub fn audit_with(repo_path: &Path, summary: bool) {
    let c = crate::contract::load(repo_path);
    println!("构建审计\n{}", "-".repeat(50));
    let mut items: Vec<AuditItem> = Vec::new();

    let (ok, detail) = audit_compiler(repo_path);
    items.push(AuditItem::new("compiler", ok, detail));
    let (ok, detail) = audit_manifest(repo_path);
    items.push(AuditItem::new("manifest", ok, detail));
    let (ok, detail) = audit_ci_workflow(&c, repo_path);
    items.push(AuditItem::new("ci_workflow", ok, detail));
    let (ok, detail) = audit_deps(repo_path);
    items.push(AuditItem::new("dependencies", ok, detail));
    let (item, summaries) = audit_compiler_warnings(&c, repo_path, summary);
    items.push(item);

    if let Some(summaries) = summaries {
        print_warning_summary(&summaries);
    }

    let passed_count = items.iter().filter(|i| i.passed).count() as u32;
    print_audit_summary(passed_count, items.len() as u32);
    let passed = passed_count as usize == items.len();
    report_build_audit(repo_path, &c, &items, passed);
}

fn audit_compiler(repo_path: &Path) -> (bool, String) {
    let lang = contract::detect_languages(repo_path)
        .into_iter()
        .next()
        .unwrap_or(contract::Language::Unknown(String::new()));
    if let Some((cmd, label)) = crate::build::check_command(&lang) {
        let ok = std::process::Command::new(cmd)
            .arg("--version")
            .output()
            .map(|o| o.status.success())
            .unwrap_or(false);
        println!("  {} 编译器: {}", if ok { "✅" } else { "❌" }, label);
        (
            ok,
            format!("{} {}", cmd, if ok { "可用" } else { "不可用" }),
        )
    } else {
        println!("  ⚠ 编译器: 未知语言，跳过");
        (true, "未知语言，跳过".into())
    }
}

fn audit_manifest(repo_path: &Path) -> (bool, String) {
    let lang = contract::detect_languages(repo_path)
        .into_iter()
        .next()
        .unwrap_or(contract::Language::Unknown(String::new()));
    if let Some(f) = crate::build::check_manifest_file(&lang) {
        let exists = repo_path.join(f).exists();
        println!("  {} 清单文件: {}", if exists { "✅" } else { "❌" }, f);
        (exists, f.to_string())
    } else {
        println!("  ⚠ 清单文件: 未知语言，跳过");
        (true, "未知语言，跳过".into())
    }
}

fn audit_ci_workflow(c: &contract::Contract, repo_path: &Path) -> (bool, String) {
    if c.scopes.is_empty() {
        println!("  ⚠ CI 工作流: 无 scope，跳过");
        return (true, "无 scope，跳过".into());
    }
    let all_ci = c.scopes.iter().all(|s| {
        let workflow = crate::build::resolve_workflow(&s.name, s.ci_workflow.as_deref());
        repo_path
            .join(".github/workflows")
            .join(format!("{}.yml", workflow))
            .exists()
            || repo_path
                .join(".github/workflows")
                .join(format!("{}.yaml", workflow))
                .exists()
    });
    let detail = if all_ci {
        "全部 scope 已定义"
    } else {
        "部分 scope 缺少 CI 工作流"
    };
    println!(
        "  {} CI 工作流: {}",
        if all_ci { "✅" } else { "❌" },
        detail
    );
    (all_ci, detail.to_string())
}

fn audit_deps(repo_path: &Path) -> (bool, String) {
    let deps = crate::build::check_dependencies(repo_path);
    let ok = deps == "✅ crates.io" || deps == "—";
    println!("  {} 依赖来源: {}", if ok { "✅" } else { "❌" }, deps);
    (ok, deps)
}

/// 需要做 `cargo check` 的 Rust scope（按契约声明顺序；无 scope 时回退仓库根）。
pub fn rust_scopes(c: &contract::Contract, repo_path: &Path) -> Vec<(String, PathBuf)> {
    let mut out = Vec::new();
    if c.scopes.is_empty() {
        let is_rust = contract::detect_languages(repo_path)
            .iter()
            .any(|l| matches!(l, contract::Language::Rust));
        if is_rust {
            out.push(("root".into(), repo_path.to_path_buf()));
        }
        return out;
    }
    for scope in &c.scopes {
        let dir = repo_path.join(&scope.dir);
        if !dir.is_dir() {
            continue;
        }
        let lang = c.resolve_language(scope, &dir);
        if matches!(lang, contract::Language::Rust) {
            out.push((scope.name.clone(), dir));
        }
    }
    out
}

/// 单条 `cargo check --message-format=json` 警告。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct CompilerWarning {
    pub code: Option<String>,
    pub file: String,
    pub line: usize,
    pub message: String,
}

/// 按 scope 聚合后的警告计数。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct WarningSummary {
    pub scope: String,
    pub total: usize,
    pub by_code: BTreeMap<String, usize>,
}

/// 审计未用变量：按 Rust scope 运行 `cargo check` 并解析编译器警告。
fn audit_compiler_warnings(
    c: &contract::Contract,
    repo_path: &Path,
    summary: bool,
) -> (AuditItem, Option<Vec<WarningSummary>>) {
    let rust = rust_scopes(c, repo_path);
    if rust.is_empty() {
        println!("  ⚠ 未用变量检测: 仅支持 Rust，跳过");
        return (
            AuditItem::new("unused_variables", true, "仅支持 Rust，跳过"),
            summary.then(Vec::new),
        );
    }

    let mut warnings_by_scope: Vec<(String, Vec<CompilerWarning>)> = Vec::new();
    let mut failed = false;
    for (scope, dir) in &rust {
        match run_cargo_check(dir) {
            Ok(warnings) => warnings_by_scope.push((scope.clone(), warnings)),
            Err(e) => {
                println!("  ❌ 未用变量检测: [{}] cargo check 执行失败: {}", scope, e);
                failed = true;
            }
        }
    }

    let mut findings: Vec<(&str, &CompilerWarning)> = Vec::new();
    for (scope, warnings) in &warnings_by_scope {
        for w in warnings.iter().filter(|w| is_unused_warning(w)) {
            findings.push((scope.as_str(), w));
        }
    }

    let item = if failed {
        AuditItem::new(
            "unused_variables",
            false,
            format!("cargo check 执行失败（{} 个 Rust scope）", rust.len()),
        )
    } else if findings.is_empty() {
        AuditItem::new(
            "unused_variables",
            true,
            format!("未发现未用变量（{} 个 Rust scope）", rust.len()),
        )
    } else {
        AuditItem::new(
            "unused_variables",
            false,
            format!("发现 {} 处未用变量", findings.len()),
        )
    };

    if !summary {
        for (scope, w) in &findings {
            println!("    ❌ [{}] {}:{} — {}", scope, w.file, w.line, w.message);
        }
    }
    if failed {
        // 失败行已逐 scope 打印。
    } else if findings.is_empty() {
        println!("  ✅ 未用变量检测: 未发现未用变量");
    } else {
        println!("  ❌ 未用变量检测: 发现 {} 处未用变量", findings.len());
    }

    let summaries = summary.then(|| {
        warnings_by_scope
            .iter()
            .map(|(scope, warnings)| summarize_warnings(scope, warnings))
            .collect()
    });
    (item, summaries)
}

fn is_unused_warning(w: &CompilerWarning) -> bool {
    matches!(
        w.code.as_deref(),
        Some("unused_variables") | Some("unused_mut")
    )
}

/// 按 scope 聚合 `cargo check` 警告（按 warning code 计数）。
pub fn summarize_warnings(scope: &str, warnings: &[CompilerWarning]) -> WarningSummary {
    let mut by_code = BTreeMap::new();
    for w in warnings {
        let key = w.code.clone().unwrap_or_else(|| "other".into());
        *by_code.entry(key).or_insert(0usize) += 1;
    }
    WarningSummary {
        scope: scope.to_string(),
        total: warnings.len(),
        by_code,
    }
}

/// 从 `cargo check` JSON 输出行解析编译器警告（无 span 时 file 为空、line 为 0）。
pub fn parse_compiler_warning(line: &str) -> Option<CompilerWarning> {
    if !line.starts_with('{') {
        return None;
    }
    let msg: serde_json::Value = serde_json::from_str(line).ok()?;
    if msg["reason"] != "compiler-message" || msg["message"]["level"] != "warning" {
        return None;
    }
    let code = msg["message"]["code"]["code"].as_str().map(str::to_string);
    let message = msg["message"]["message"].as_str()?.to_string();
    let span = msg["message"]["spans"]
        .as_array()
        .and_then(|spans| spans.first());
    let (file, line_no) = span
        .and_then(|s| {
            Some((
                s["file_name"].as_str()?.to_string(),
                s["line_start"].as_u64()? as usize,
            ))
        })
        .unwrap_or((String::new(), 0));
    Some(CompilerWarning {
        code,
        file,
        line: line_no,
        message,
    })
}

/// 在 scope 目录运行 `cargo check --message-format=json --quiet` 并收集警告。
pub fn run_cargo_check(dir: &Path) -> Result<Vec<CompilerWarning>, String> {
    let output = std::process::Command::new("cargo")
        .args(["check", "--message-format=json", "--quiet"])
        .current_dir(dir)
        .output()
        .map_err(|e| e.to_string())?;
    let stdout = String::from_utf8_lossy(&output.stdout);
    Ok(stdout.lines().filter_map(parse_compiler_warning).collect())
}

fn print_warning_summary(summaries: &[WarningSummary]) {
    println!("\n  警告汇总（按 scope）:");
    if summaries.is_empty() {
        println!("    无 Rust scope");
        return;
    }
    for s in summaries {
        if s.by_code.is_empty() {
            println!("    {:<12} {} 条", s.scope, s.total);
        } else {
            let codes = s
                .by_code
                .iter()
                .map(|(code, count)| format!("{} {}", code, count))
                .collect::<Vec<_>>()
                .join(", ");
            println!("    {:<12} {} 条（{}）", s.scope, s.total, codes);
        }
    }
}

/// 有登录令牌时自动上报构建审计结果（`POST /audits`，失败仅告警）。
fn report_build_audit(repo_path: &Path, c: &contract::Contract, items: &[AuditItem], passed: bool) {
    let Some(client) = auto_report_client() else {
        return;
    };
    let cwd = std::env::current_dir().unwrap_or_else(|_| repo_path.to_path_buf());
    let scope = c
        .find_scope_by_path(repo_path, &cwd)
        .map(|s| s.name.clone())
        .unwrap_or_else(|| "root".into());
    let scope_dir = c
        .scopes
        .iter()
        .find(|s| s.name == scope)
        .map(|s| repo_path.join(&s.dir))
        .unwrap_or_else(|| repo_path.to_path_buf());
    let version = config_provider_version(&scope_dir);
    let repo = crate::plan::resolve_repo(None, repo_path);
    let body = AuditReportBody {
        repo,
        scope,
        version,
        kind: "build".into(),
        passed,
        items: items.to_vec(),
        reported_by: Some(REPORTED_BY_CLI.into()),
    };
    if let Err(e) = send_audit(&client, &body) {
        eprintln!("  ⚠ 上报构建审计结果失败: {}", e);
    }
}

fn print_audit_summary(passed: u32, total: u32) {
    println!("\n{}", "-".repeat(50));
    if passed == total {
        println!("  ✅ 全部 {} 项检查通过", total);
    } else {
        println!("  ⚠ {}/{} 项通过", passed, total);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn warning(code: Option<&str>) -> CompilerWarning {
        CompilerWarning {
            code: code.map(str::to_string),
            file: "src/lib.rs".into(),
            line: 1,
            message: "x".into(),
        }
    }

    #[test]
    fn test_parse_compiler_warning() {
        let line = r#"{"reason":"compiler-message","message":{"level":"warning","code":{"code":"unused_variables"},"message":"unused variable: x","spans":[{"file_name":"src/lib.rs","line_start":12}]}}"#;
        let w = parse_compiler_warning(line).unwrap();
        assert_eq!(w.code.as_deref(), Some("unused_variables"));
        assert_eq!(w.file, "src/lib.rs");
        assert_eq!(w.line, 12);
        assert_eq!(w.message, "unused variable: x");
    }

    #[test]
    fn test_parse_compiler_warning_ignores_non_warning_and_non_json() {
        assert!(parse_compiler_warning("Compiling foo").is_none());
        let line = r#"{"reason":"compiler-message","message":{"level":"error","code":null,"message":"x","spans":[]}}"#;
        assert!(parse_compiler_warning(line).is_none());
    }

    #[test]
    fn test_is_unused_warning() {
        assert!(is_unused_warning(&warning(Some("unused_variables"))));
        assert!(is_unused_warning(&warning(Some("unused_mut"))));
        assert!(!is_unused_warning(&warning(Some("dead_code"))));
        assert!(!is_unused_warning(&warning(None)));
    }

    #[test]
    fn test_summarize_warnings_by_code() {
        let ws = vec![
            warning(Some("unused_variables")),
            warning(Some("unused_variables")),
            warning(Some("dead_code")),
            warning(None),
        ];
        let s = summarize_warnings("cli", &ws);
        assert_eq!(s.scope, "cli");
        assert_eq!(s.total, 4);
        assert_eq!(s.by_code["unused_variables"], 2);
        assert_eq!(s.by_code["dead_code"], 1);
        assert_eq!(s.by_code["other"], 1);
    }

    #[test]
    fn test_rust_scopes_from_contract() {
        let repo = tempfile::tempdir().unwrap();
        std::fs::create_dir_all(repo.path().join("src/cli")).unwrap();
        std::fs::write(repo.path().join("src/cli/Cargo.toml"), "").unwrap();
        std::fs::create_dir_all(repo.path().join("src/web")).unwrap();
        std::fs::write(repo.path().join("src/web/package.json"), "{}").unwrap();
        let c: contract::Contract = serde_yaml::from_str(
            r#"
scopes:
  cli:
    dir: src/cli
    language: rust
  web:
    dir: src/web
    language: typescript
"#,
        )
        .unwrap();
        let scopes = rust_scopes(&c, repo.path());
        assert_eq!(scopes.len(), 1);
        assert_eq!(scopes[0].0, "cli");
    }

    #[test]
    fn test_rust_scopes_fallback_root() {
        let repo = tempfile::tempdir().unwrap();
        std::fs::write(repo.path().join("Cargo.toml"), "").unwrap();
        let c = contract::Contract::default();
        let scopes = rust_scopes(&c, repo.path());
        assert_eq!(scopes.len(), 1);
        assert_eq!(scopes[0].0, "root");
    }
}
