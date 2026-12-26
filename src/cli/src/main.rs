use clap::{Parser, Subcommand};
use qtcloud_devops_cli::release::PublishTarget;
use std::path::PathBuf;
use std::process;

#[derive(Parser)]
#[command(
    name = "qtcloud-devops",
    about = "量潮DevOps云命令行工具",
    version,
    disable_help_subcommand(true)
)]
struct Cli {
    #[command(subcommand)]
    command: Commands,
}

#[derive(Subcommand)]
enum Commands {
    /// 代码质量命令集
    Code {
        #[command(subcommand)]
        action: CodeAction,
    },
    /// 构建状态管理
    Build {
        #[command(subcommand)]
        action: BuildAction,
    },
    /// 测试状态管理
    Test {
        #[command(subcommand)]
        action: TestAction,
    },
    /// 查看契约状态
    Contract {
        #[command(subcommand)]
        action: ContractAction,
    },
    /// 发布管理命令集
    Release {
        #[command(subcommand)]
        action: ReleaseAction,
    },
    /// 部署管理命令集（build → test → release → deploy）
    Deploy {
        #[command(subcommand)]
        action: DeployAction,
    },
    /// 快速导览：按 stage 分组展示命令
    Help,
    /// 概览状态：聚合 build / test / release / contract / plan 状态
    Status,
    /// 概览审计：聚合 build / test / release 审计
    Audit,
    /// 环境诊断：检查外部工具链和命令状态
    Doctor {
        #[command(subcommand)]
        action: DoctorAction,
    },
}

#[derive(Subcommand)]
enum BuildAction {
    /// 查看构建状态
    Status,
    /// 清理构建产物（target/、dist/ 等）
    Clean,
    /// 构建审计：检查编译器配置、CI 工作流、依赖声明
    Audit,
}

#[derive(Subcommand)]
enum TestAction {
    /// 查看测试状态
    Status,
    /// 清理本地测试产物（覆盖率报告等）
    Clean,
    /// 质量审计：扫描测试覆盖率、错误变体覆盖、门禁达标情况
    Audit {
        /// 审计所有 scope（默认仅当前 scope）
        #[arg(long)]
        all: bool,
        /// 展示每个未覆盖函数详情
        #[arg(long, short = 'v')]
        verbose: bool,
    },
}

#[derive(Subcommand)]
enum ContractAction {
    /// 查看契约配置与状态
    Status,
}

#[derive(Subcommand)]
enum ReleaseAction {
    /// 发布合规审计：遍历历史 tag/Release/CHANGELOG 对账，检查是否符合契约
    Audit {
        /// 仅审计指定 scope（不传时审计全部，含契约外 tag）
        #[arg(long)]
        scope: Option<String>,
    },
    /// 发布版本：校验 CHANGELOG → 创建 tag → 推送到远端 → 创建 GitHub Release
    Publish {
        /// 版本号。格式 `vX.Y.Z` 或 `scope/vX.Y.Z`（如 `cli/v0.5.0`）。省略时自动检测。
        #[arg(short = 'v', long)]
        version: Option<String>,
        /// 跳过用户确认
        #[arg(long, short = 'y')]
        yes: bool,
        /// 强制重新发布：删除已存在的 tag 和 Release 后重新创建
        #[arg(long, short = 'f')]
        force: bool,
        /// 仅预览，不执行任何操作
        #[arg(long)]
        dry_run: bool,
        /// CI 发布目标（仅打印提示，不执行发布）
        #[arg(long, value_enum)]
        registry: Option<PublishTarget>,
    },
    /// 查看发布状态：版本号、标签、CHANGELOG、工作区状态
    Status,
}

#[derive(Subcommand)]
enum DeployAction {
    /// 一键为指定 scope 生成或升级部署能力（workflow + terraform）
    Init {
        /// 契约 scope 名称（如 studio / provider），部署形态与技术栈由契约推导
        #[arg(long)]
        scope: String,
        /// 站点域名，如 crowd.quanttide.com
        #[arg(long)]
        domain: String,
        /// OSS 桶名（省略时按 {repo}-{kind} 推导）
        #[arg(long)]
        bucket: Option<String>,
        /// 仓库名（省略时从 git 远程推断）
        #[arg(long)]
        repo: Option<String>,
        /// 覆盖已存在的文件
        #[arg(long, short = 'f')]
        force: bool,
        /// 只预览，不落盘
        #[arg(long)]
        dry_run: bool,
    },
    /// 查看指定 scope 的部署就绪度
    Status {
        /// 契约 scope 名称
        #[arg(long)]
        scope: Option<String>,
    },
    /// 审计指定 scope 的部署配置一致性/漂移
    Audit {
        /// 契约 scope 名称
        #[arg(long)]
        scope: Option<String>,
    },
}

#[derive(Subcommand)]
enum DoctorAction {
    /// 检查系统依赖命令状态
    Status,
}

#[derive(Subcommand)]
enum CodeAction {
    /// 审计代码质量：scope 目录、TODO/FIXME 密度、语法检查
    Audit {
        #[arg(default_value = ".")]
        path: PathBuf,
        /// 以 JSON 格式输出（供 CI / agent 消费）
        #[arg(long)]
        json: bool,
    },
}

fn resolve_path(path: &PathBuf) -> Result<PathBuf, String> {
    std::fs::canonicalize(path).map_err(|e| format!("无法解析路径 '{}': {}", path.display(), e))
}

fn repo_path() -> PathBuf {
    let cwd = std::env::current_dir().unwrap_or_else(|_| PathBuf::from("."));
    let output = std::process::Command::new("git")
        .args(["rev-parse", "--show-toplevel"])
        .current_dir(&cwd)
        .output();
    match output {
        Ok(o) if o.status.success() => {
            PathBuf::from(std::str::from_utf8(&o.stdout).unwrap_or("").trim())
        }
        _ => cwd,
    }
}

fn main() {
    let cli = Cli::parse();
    if let Err(e) = dispatch(cli) {
        eprintln!("错误: {}", e);
        process::exit(1);
    }
}

fn dispatch(cli: Cli) -> Result<(), String> {
    match cli.command {
        Commands::Code { action } => run_code(action),
        Commands::Build { action } => run_build(action),
        Commands::Test { action } => run_test(action),
        Commands::Release { action } => run_release(action),
        Commands::Deploy { action } => run_deploy(action),
        Commands::Contract { action } => run_contract(action),
        Commands::Help => run_help(),
        Commands::Status => run_overall_status(),
        Commands::Audit => run_overall_audit(),
        Commands::Doctor { action } => run_doctor(action),
    }
}

fn run_build(action: BuildAction) -> Result<(), String> {
    match action {
        BuildAction::Status => {
            qtcloud_devops_cli::build::status(&repo_path());
            Ok(())
        }
        BuildAction::Clean => {
            qtcloud_devops_cli::build::clean(&repo_path());
            Ok(())
        }
        BuildAction::Audit => {
            qtcloud_devops_cli::build::audit(&repo_path());
            Ok(())
        }
    }
}

fn run_test(action: TestAction) -> Result<(), String> {
    match action {
        TestAction::Status => {
            let c = qtcloud_devops_cli::contract::load(&repo_path());
            qtcloud_devops_cli::test::status(&repo_path(), &c);
            Ok(())
        }
        TestAction::Clean => {
            qtcloud_devops_cli::test::clear_cache(&repo_path());
            Ok(())
        }
        TestAction::Audit { all, verbose } => {
            let c = qtcloud_devops_cli::contract::load(&repo_path());
            qtcloud_devops_cli::test::audit(&repo_path(), &c, all, verbose)
                .map_err(|e| e.to_string())
        }
    }
}

fn run_release(action: ReleaseAction) -> Result<(), String> {
    match action {
        ReleaseAction::Audit { scope } => run_release_audit(scope),
        ReleaseAction::Publish {
            version,
            yes,
            force,
            dry_run,
            registry,
        } => {
            let rp = repo_path();
            qtcloud_devops_cli::release::status(&rp);
            println!();
            let result = qtcloud_devops_cli::release::publish(
                version.as_deref(),
                &rp,
                yes,
                force,
                dry_run,
                registry,
            );
            println!();
            qtcloud_devops_cli::release::status(&rp);
            result.map_err(|e| format!("{}", e))
        }
        ReleaseAction::Status => {
            qtcloud_devops_cli::release::status(&repo_path());
            Ok(())
        }
    }
}

fn run_deploy(action: DeployAction) -> Result<(), String> {
    let repo_path = repo_path();
    match action {
        DeployAction::Init {
            scope,
            domain,
            bucket,
            repo,
            force,
            dry_run,
        } => {
            let opts = qtcloud_devops_cli::deploy::InitOptions {
                domain,
                scope,
                bucket,
                repo,
                force,
                dry_run,
                repo_path: repo_path.clone(),
            };
            let report = qtcloud_devops_cli::deploy::init(&opts)
                .map_err(|e| format!("deploy init 失败: {}", e))?;
            println!(
                "[{}] {}（scope: {}）",
                report.kind.as_str(),
                report.bucket,
                report.scope_dir
            );
            println!("{}", "-".repeat(50));
            for f in &report.files {
                let shown = repo_path.join(&f.path);
                if dry_run {
                    println!("  · {}", shown.display());
                } else {
                    let marker = if f.existed { "覆盖" } else { "生成" };
                    println!("  {} {}", marker, shown.display());
                }
            }
            println!("{}", "-".repeat(50));
            println!("  CDN 域名: {}", report.cdn_domain);
            println!("  技术栈:   {}", report.stack.as_str());
            Ok(())
        }
        DeployAction::Status { scope } => {
            let all = match scope {
                Some(s) => {
                    let (kind, dir) = qtcloud_devops_cli::deploy::resolve_scope(&repo_path, &s)
                        .map_err(|e| format!("{}", e))?;
                    vec![(s, dir, kind)]
                }
                None => {
                    let scopes = qtcloud_devops_cli::contract::load_scopes(&repo_path);
                    scopes
                        .iter()
                        .filter_map(|sc| {
                            qtcloud_devops_cli::deploy::resolve_scope(&repo_path, &sc.name)
                                .ok()
                                .map(|(kind, dir)| (sc.name.clone(), dir, kind))
                        })
                        .collect()
                }
            };
            let mut found = false;
            for (name, dir, kind) in all {
                let base = repo_path.join(&dir);
                let s = qtcloud_devops_cli::deploy::deploy_status(&base, kind)
                    .map_err(|e| format!("{}", e))?;
                println!("[{}] {}（{}）", name, s.summary(), dir);
                found = true;
            }
            if !found {
                println!("当前仓库未找到可部署的 scope。");
            }
            Ok(())
        }
        DeployAction::Audit { scope } => {
            let all = match scope {
                Some(s) => {
                    let (kind, dir) = qtcloud_devops_cli::deploy::resolve_scope(&repo_path, &s)
                        .map_err(|e| format!("{}", e))?;
                    vec![(s, dir, kind)]
                }
                None => {
                    let scopes = qtcloud_devops_cli::contract::load_scopes(&repo_path);
                    scopes
                        .iter()
                        .filter_map(|sc| {
                            qtcloud_devops_cli::deploy::resolve_scope(&repo_path, &sc.name)
                                .ok()
                                .map(|(kind, dir)| (sc.name.clone(), dir, kind))
                        })
                        .collect()
                }
            };
            for (name, dir, kind) in all {
                let base = repo_path.join(&dir);
                let items = qtcloud_devops_cli::deploy::audit(&base, kind);
                let passed = items.iter().filter(|i| i.passed).count();
                println!("部署审计 — {}（{}）", name, dir);
                println!("{}", "-".repeat(50));
                for item in &items {
                    println!(
                        "  {} {}  {}",
                        if item.passed { "✅" } else { "❌" },
                        item.name,
                        item.detail
                    );
                }
                println!("{}\n  {}/{} 项通过\n", "-".repeat(50), passed, items.len());
            }
            Ok(())
        }
    }
}

fn run_release_audit(scope: Option<String>) -> Result<(), String> {
    let rp = repo_path();
    let all_items = qtcloud_devops_cli::release::audit(&rp, scope.as_deref())?;
    print_audit_results(&all_items)
}

fn print_audit_results(
    all_items: &[(String, Vec<qtcloud_devops_cli::release::AuditItem>)],
) -> Result<(), String> {
    let (all_passed, all_total) = all_items.iter().fold((0u32, 0u32), |(p, t), (_, items)| {
        let sp = items.iter().filter(|i| i.passed).count() as u32;
        (p + sp, t + items.len() as u32)
    });
    for (scope_name, items) in all_items {
        let header = if scope_name.is_empty() {
            "发布审计".into()
        } else {
            format!("发布审计 — {}", scope_name)
        };
        println!("{}\n{}", header, "-".repeat(50));
        let mut passed = 0u32;
        for item in items {
            let symbol = if item.warn {
                "⚠"
            } else if item.passed {
                "✅"
            } else {
                "❌"
            };
            println!("  {} {}", symbol, item.name);
            println!("        {}", item.detail);
            if item.passed {
                passed += 1;
            }
        }
        println!(
            "{}\n  {}/{} 项通过\n",
            "-".repeat(50),
            passed,
            items.len() as u32
        );
    }
    if all_passed == all_total {
        println!(
            "  全部 {} 项检查通过 ({} scope)",
            all_total,
            all_items.len()
        );
        Ok(())
    } else {
        Err(format!(
            "{}/{} 项未通过 ({} scope)",
            all_total - all_passed,
            all_total,
            all_items.len()
        ))
    }
}

fn run_contract(action: ContractAction) -> Result<(), String> {
    match action {
        ContractAction::Status => {
            qtcloud_devops_cli::contract::status(&repo_path());
            Ok(())
        }
    }
}

fn run_doctor(action: DoctorAction) -> Result<(), String> {
    match action {
        DoctorAction::Status => {
            qtcloud_devops_cli::doctor::status(&repo_path());
            Ok(())
        }
    }
}

fn run_help() -> Result<(), String> {
    println!("qtcloud-devops — 量潮DevOps命令行工具");
    println!();
    println!("Development lifecycle (stages):");
    println!("  build → test → release → deploy");
    println!();
    println!("  build status / clean / audit");
    println!("  test  status / clean / audit");
    println!("  release status / audit / publish");
    println!("  deploy init / status / audit");
    println!();
    println!("Cross-stage:");
    println!("  code audit");
    println!("  contract status");
    println!("  doctor status");
    println!();
    println!("Overview:");
    println!("  status    聚合所有 status");
    println!("  audit     聚合所有 audit");
    println!();
    println!("Use `--help` on any command for detailed options.");
    Ok(())
}

fn run_overall_status() -> Result<(), String> {
    let rp = repo_path();
    qtcloud_devops_cli::contract::status(&rp);
    println!();
    qtcloud_devops_cli::doctor::status(&rp);
    println!();
    qtcloud_devops_cli::build::status(&rp);
    println!();
    let c = qtcloud_devops_cli::contract::load(&rp);
    qtcloud_devops_cli::test::status(&rp, &c);
    println!();
    qtcloud_devops_cli::release::status(&rp);
    Ok(())
}

fn run_overall_audit() -> Result<(), String> {
    let rp = repo_path();
    let c = qtcloud_devops_cli::contract::load(&rp);
    println!("概览审计\n{}", "-".repeat(50));
    qtcloud_devops_cli::build::audit(&rp);
    println!();
    qtcloud_devops_cli::test::audit(&rp, &c, true, false).ok();
    println!();
    let items = qtcloud_devops_cli::release::audit(&rp, None)?;
    print_audit_results(&items)
}

fn run_code(action: CodeAction) -> Result<(), String> {
    match action {
        CodeAction::Audit { path, json } => {
            let root = resolve_path(&path)?;
            if json {
                let output = qtcloud_devops_cli::code::audit_json(&root);
                println!("{}", output);
            } else {
                qtcloud_devops_cli::code::audit(&root);
            }
            Ok(())
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_resolve_path_valid() {
        let p = resolve_path(&std::env::current_dir().unwrap().join("Cargo.toml"));
        assert!(p.is_ok());
        assert!(p.unwrap().is_absolute());
    }

    #[test]
    fn test_resolve_path_invalid() {
        let result = resolve_path(&PathBuf::from("/__nonexistent_path_12345__"));
        assert!(result.is_err());
    }
}
