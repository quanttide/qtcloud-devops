use clap::{Args, Parser, Subcommand};
use qtcloud_devops_cli::plan::{self, PlanError};
use qtcloud_devops_cli::provider::ProviderClient;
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
    /// 开发阶段命令集（编码阶段）
    Develop {
        #[command(subcommand)]
        action: DevelopAction,
    },
    /// 身份认证（qtcloud-auth 设备码登录 / 状态 / 退出）
    Auth {
        #[command(subcommand)]
        action: AuthAction,
    },
    /// 版本规划管理（provider plan API）
    Plan {
        #[command(subcommand)]
        action: PlanAction,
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
    Audit {
        /// 按 scope 聚合 cargo check 警告（输出汇总）
        #[arg(long)]
        summary: bool,
    },
    /// 上报构建制品（artifact）并完成阶段 revision
    Report {
        #[command(flatten)]
        report: StageReportArgs,
    },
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
    /// 上报用例能力清单快照（use-case）并完成阶段 revision
    Report {
        #[command(flatten)]
        report: StageReportArgs,
    },
}

#[derive(Subcommand)]
enum DevelopAction {
    /// 查看当前仓库的开发阶段状态（scope、配置版本、工作区）
    Status,
}

#[derive(Subcommand)]
enum AuthAction {
    /// 设备码登录（qtcloud-auth）：展示确认页与短码，换得令牌并缓存到本地
    Login {
        /// 令牌名（在身份云上辨认这台机器 / 用途）
        #[arg(long)]
        name: Option<String>,
    },
    /// 查看当前登录身份与令牌有效期（不打印令牌）
    Status,
    /// 退出：撤销本地令牌并清除本地凭证
    Logout,
}

#[derive(Args)]
struct PlanCommon {
    /// 仓库名（省略时从 git 远程推断，回退为仓库根目录名）
    #[arg(long)]
    repo: Option<String>,
    /// scope 名（省略时按当前目录自动匹配契约 scope）
    #[arg(long)]
    scope: Option<String>,
    /// 输出 provider 原生 JSON
    #[arg(long)]
    json: bool,
}

#[derive(Args)]
struct VersionArgs {
    /// 版本号，如 v0.14.0、v0.14.0-rc.1；也接受 scope/v0.14.0
    #[arg(short = 'v', long = "version")]
    version: String,
}

#[derive(Args)]
struct OptionalVersionArgs {
    /// 版本号（导出 TODO 时传正式版，如 v0.12.0；省略导出 ROADMAP）
    #[arg(short = 'v', long = "version")]
    version: Option<String>,
}

#[derive(Args)]
struct StageReportArgs {
    /// 上报内容 JSON 文件（provider PUT 请求体形状）；`-` 表示从 stdin 读取
    #[arg(long)]
    file: String,
    /// 版本号，省略时读当前 scope 清单文件的配置版本
    #[arg(short = 'v', long = "version")]
    version: Option<String>,
    /// scope 名（省略时按当前目录自动匹配契约 scope）
    #[arg(long)]
    scope: Option<String>,
    /// 仓库名（省略时从 git 远程推断，回退为仓库根目录名）
    #[arg(long)]
    repo: Option<String>,
    /// 阶段完成 revision 的说明（可选）
    #[arg(long)]
    notes: Option<String>,
}

/// 阶段上报类型（build: artifact；test: use-case）。
#[derive(Clone, Copy)]
enum StageKind {
    Build,
    Test,
}

#[derive(Subcommand)]
enum PlanAction {
    /// 查看 scope 下各版本规划进度
    Status {
        #[command(flatten)]
        common: PlanCommon,
    },
    /// 查看单个版本 plan 与条目
    Show {
        #[command(flatten)]
        version: VersionArgs,
        #[command(flatten)]
        common: PlanCommon,
    },
    /// 导出 ROADMAP（正式版本）或 TODO（正式版下预发布版本）Markdown
    Export {
        #[command(flatten)]
        version: OptionalVersionArgs,
        /// 写入 Markdown 文件（缺省输出到 stdout）
        #[arg(long, short = 'o')]
        output: Option<String>,
        #[command(flatten)]
        common: PlanCommon,
    },
    /// 读取 ROADMAP（省略 -v）或 TODO（正式版）Markdown 并导入
    Import {
        #[command(flatten)]
        version: OptionalVersionArgs,
        /// Markdown 文件；`-` 表示从 stdin 读取
        #[arg(long)]
        file: String,
        #[command(flatten)]
        common: PlanCommon,
    },
    /// 创建版本 plan（可用 --file 导入初始条目）
    Init {
        #[command(flatten)]
        version: VersionArgs,
        /// 初始条目 JSON 数组文件；- 表示从 stdin 读取
        #[arg(long)]
        file: Option<String>,
        #[command(flatten)]
        common: PlanCommon,
    },
    /// 新增条目
    Add {
        #[command(flatten)]
        version: VersionArgs,
        /// 条目标题
        #[arg(long)]
        title: String,
        /// CHANGELOG 分类：added / changed / fixed / removed / deprecated / security
        #[arg(long)]
        category: Option<String>,
        /// 创建时即为已完成
        #[arg(long)]
        done: bool,
        #[command(flatten)]
        common: PlanCommon,
    },
    /// 修改条目标题或分类
    Update {
        /// 条目 item_id 或标题
        item: String,
        #[command(flatten)]
        version: VersionArgs,
        /// 新标题
        #[arg(long)]
        title: Option<String>,
        /// 新分类；`--category ''` 清除分类
        #[arg(long)]
        category: Option<String>,
        #[command(flatten)]
        common: PlanCommon,
    },
    /// 标记条目完成
    Done {
        /// 条目 item_id 或标题
        item: String,
        #[command(flatten)]
        version: VersionArgs,
        #[command(flatten)]
        common: PlanCommon,
    },
    /// 标记条目未完成
    Reopen {
        /// 条目 item_id 或标题
        item: String,
        #[command(flatten)]
        version: VersionArgs,
        #[command(flatten)]
        common: PlanCommon,
    },
    /// 删除条目
    Remove {
        /// 条目 item_id 或标题
        item: String,
        #[command(flatten)]
        version: VersionArgs,
        #[command(flatten)]
        common: PlanCommon,
    },
    /// 清理已完成条目
    Clean {
        #[command(flatten)]
        version: VersionArgs,
        #[command(flatten)]
        common: PlanCommon,
    },
    /// 删除整个版本 plan
    Delete {
        #[command(flatten)]
        version: VersionArgs,
        /// 跳过确认
        #[arg(long, short = 'y')]
        yes: bool,
        #[command(flatten)]
        common: PlanCommon,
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
        /// 强制读取 provider 发布合规审计（GET /release-audits），忽略契约事实源
        #[arg(long)]
        remote: bool,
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
    Status {
        /// 强制读取 provider 账本（GET .../ledger），忽略契约事实源
        #[arg(long)]
        remote: bool,
    },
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
        if !e.is_empty() {
            eprintln!("错误: {}", e);
        }
        process::exit(1);
    }
}

fn dispatch(cli: Cli) -> Result<(), String> {
    match cli.command {
        Commands::Build { action } => run_build(action),
        Commands::Test { action } => run_test(action),
        Commands::Develop { action } => run_develop(action),
        Commands::Auth { action } => run_auth(action),
        Commands::Plan { action } => run_plan(action),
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
        BuildAction::Audit { summary } => {
            qtcloud_devops_cli::build::audit_with(&repo_path(), summary);
            Ok(())
        }
        BuildAction::Report { report } => run_stage_report(report, StageKind::Build),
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
        TestAction::Report { report } => run_stage_report(report, StageKind::Test),
    }
}

fn run_stage_report(report: StageReportArgs, kind: StageKind) -> Result<(), String> {
    use qtcloud_devops_cli::stage::report::{
        load_report_file, resolve_stage_target, send_artifact, send_revision, send_use_case,
        ArtifactReportBody, ScopeVersionRef, UseCaseReportBody,
    };
    let rp = repo_path();
    let cwd = std::env::current_dir().unwrap_or_else(|_| rp.clone());
    let target = resolve_stage_target(
        report.repo.as_deref(),
        report.scope.as_deref(),
        report.version.as_deref(),
        &cwd,
        &rp,
    )?;
    let client = ProviderClient::from_env();
    let (stage_label, summary_line, notes) = match kind {
        StageKind::Build => {
            let body: ArtifactReportBody = load_report_file(&report.file)?;
            let count = body.artifacts.len();
            send_artifact(
                &client,
                &target.repo,
                &target.scope,
                &target.version,
                &body.artifacts,
            )
            .map_err(|e| e.to_string())?;
            let summary = format!(
                "已上报 artifact: {}/{} {}（{} 个制品）",
                target.repo, target.scope, target.version, count
            );
            let stage = "build";
            let notes = report
                .notes
                .clone()
                .unwrap_or_else(|| format!("build 阶段完成：上报 {} 个制品", count));
            (stage, summary, notes)
        }
        StageKind::Test => {
            let body: UseCaseReportBody = load_report_file(&report.file)?;
            let count = body.cases.len();
            send_use_case(
                &client,
                &target.repo,
                &target.scope,
                &target.version,
                &body.cases,
            )
            .map_err(|e| e.to_string())?;
            let summary = format!(
                "已上报 use-case: {}/{} {}（{} 条用例）",
                target.repo, target.scope, target.version, count
            );
            let stage = "test";
            let notes = report
                .notes
                .clone()
                .unwrap_or_else(|| format!("test 阶段完成：上报 {} 条用例", count));
            (stage, summary, notes)
        }
    };
    println!("{}", summary_line);
    // 阶段完成时顺带上报 revision；失败只告警，不阻断已完成的阶段产出上报。
    let scopes = vec![ScopeVersionRef {
        scope: target.scope.clone(),
        version: Some(target.version.clone()),
    }];
    match send_revision(
        &client,
        &target.repo,
        &target.scope,
        &target.version,
        &notes,
        &scopes,
    ) {
        Ok(()) => println!(
            "已上报 {} 阶段完成 revision: {}/{}",
            stage_label, target.repo, target.scope
        ),
        Err(e) => eprintln!("  ⚠ 上报阶段完成 revision 失败: {}", e),
    }
    Ok(())
}

fn run_develop(action: DevelopAction) -> Result<(), String> {
    match action {
        DevelopAction::Status => {
            qtcloud_devops_cli::develop::status(&repo_path());
            Ok(())
        }
    }
}

fn run_auth(action: AuthAction) -> Result<(), String> {
    let client = qtcloud_devops_cli::auth::AuthClient::from_env();
    let store = qtcloud_devops_cli::auth::Store::from_env();
    let mut out = std::io::stdout();
    match action {
        AuthAction::Login { name } => {
            qtcloud_devops_cli::auth::login(&client, name.as_deref(), 0, &store, &mut out)
        }
        AuthAction::Status => qtcloud_devops_cli::auth::status(&client, &store, &mut out),
        AuthAction::Logout => qtcloud_devops_cli::auth::logout(&client, &store, &mut out),
    }
    .map_err(|e| e.to_string())
}

fn run_plan(action: PlanAction) -> Result<(), String> {
    let rp = repo_path();
    match action {
        PlanAction::Status { common } => {
            let json = common.json;
            let repo_arg = common.repo;
            let scope_arg = common.scope;
            let cwd = std::env::current_dir().unwrap_or_else(|_| rp.clone());
            let target =
                match plan::resolve_scope(repo_arg.as_deref(), scope_arg.as_deref(), &cwd, &rp) {
                    Ok(t) => t,
                    Err(e) => return plan_error(e, json),
                };
            let client = ProviderClient::from_env();
            match plan::status(
                &client,
                &target.repo,
                &target.scope,
                json,
                &mut std::io::stdout(),
            ) {
                Ok(()) => Ok(()),
                Err(e) => plan_error(e, json),
            }
        }
        PlanAction::Show { version, common } => {
            let json = common.json;
            let repo_arg = common.repo;
            let scope_arg = common.scope;
            plan_with_version(
                repo_arg.as_deref(),
                scope_arg.as_deref(),
                &version.version,
                &rp,
                json,
                |c, t| {
                    plan::show(
                        c,
                        &t.repo,
                        &t.scope,
                        &t.version,
                        json,
                        &mut std::io::stdout(),
                    )
                },
            )
        }
        PlanAction::Export {
            version,
            output,
            common,
        } => {
            let json = common.json;
            let repo_arg = common.repo;
            let scope_arg = common.scope;
            match version.version {
                Some(v) => plan_with_version(
                    repo_arg.as_deref(),
                    scope_arg.as_deref(),
                    &v,
                    &rp,
                    json,
                    |c, t| {
                        plan::export(
                            c,
                            &t.repo,
                            &t.scope,
                            Some(&t.version),
                            output.as_deref(),
                            json,
                            &mut std::io::stdout(),
                        )
                    },
                ),
                None => {
                    let cwd = std::env::current_dir().unwrap_or_else(|_| rp.clone());
                    let target = match plan::resolve_scope(
                        repo_arg.as_deref(),
                        scope_arg.as_deref(),
                        &cwd,
                        &rp,
                    ) {
                        Ok(t) => t,
                        Err(e) => return plan_error(e, json),
                    };
                    let client = ProviderClient::from_env();
                    match plan::export(
                        &client,
                        &target.repo,
                        &target.scope,
                        None,
                        output.as_deref(),
                        json,
                        &mut std::io::stdout(),
                    ) {
                        Ok(()) => Ok(()),
                        Err(e) => plan_error(e, json),
                    }
                }
            }
        }
        PlanAction::Import {
            version,
            file,
            common,
        } => {
            let json = common.json;
            let repo_arg = common.repo;
            let scope_arg = common.scope;
            match version.version {
                Some(v) => plan_with_version(
                    repo_arg.as_deref(),
                    scope_arg.as_deref(),
                    &v,
                    &rp,
                    json,
                    |c, t| {
                        plan::import(
                            c,
                            &t.repo,
                            &t.scope,
                            Some(&t.version),
                            &file,
                            json,
                            &mut std::io::stdout(),
                        )
                    },
                ),
                None => {
                    let cwd = std::env::current_dir().unwrap_or_else(|_| rp.clone());
                    let target = match plan::resolve_scope(
                        repo_arg.as_deref(),
                        scope_arg.as_deref(),
                        &cwd,
                        &rp,
                    ) {
                        Ok(t) => t,
                        Err(e) => return plan_error(e, json),
                    };
                    let client = ProviderClient::from_env();
                    match plan::import(
                        &client,
                        &target.repo,
                        &target.scope,
                        None,
                        &file,
                        json,
                        &mut std::io::stdout(),
                    ) {
                        Ok(()) => Ok(()),
                        Err(e) => plan_error(e, json),
                    }
                }
            }
        }
        PlanAction::Init {
            version,
            file,
            common,
        } => {
            let json = common.json;
            let repo_arg = common.repo;
            let scope_arg = common.scope;
            plan_with_version(
                repo_arg.as_deref(),
                scope_arg.as_deref(),
                &version.version,
                &rp,
                json,
                |c, t| {
                    plan::init(
                        c,
                        &t.repo,
                        &t.scope,
                        &t.version,
                        file.as_deref(),
                        json,
                        &mut std::io::stdout(),
                    )
                },
            )
        }
        PlanAction::Add {
            version,
            title,
            category,
            done,
            common,
        } => {
            let json = common.json;
            let repo_arg = common.repo;
            let scope_arg = common.scope;
            plan_with_version(
                repo_arg.as_deref(),
                scope_arg.as_deref(),
                &version.version,
                &rp,
                json,
                |c, t| {
                    plan::add(
                        c,
                        &t.repo,
                        &t.scope,
                        &t.version,
                        &title,
                        category.as_deref(),
                        done,
                        json,
                        &mut std::io::stdout(),
                    )
                },
            )
        }
        PlanAction::Update {
            item,
            version,
            title,
            category,
            common,
        } => {
            let json = common.json;
            let repo_arg = common.repo;
            let scope_arg = common.scope;
            plan_with_version(
                repo_arg.as_deref(),
                scope_arg.as_deref(),
                &version.version,
                &rp,
                json,
                |c, t| {
                    plan::update(
                        c,
                        &t.repo,
                        &t.scope,
                        &t.version,
                        &item,
                        title.as_deref(),
                        category.as_deref(),
                        json,
                        &mut std::io::stdout(),
                    )
                },
            )
        }
        PlanAction::Done {
            item,
            version,
            common,
        } => {
            let json = common.json;
            let repo_arg = common.repo;
            let scope_arg = common.scope;
            plan_with_version(
                repo_arg.as_deref(),
                scope_arg.as_deref(),
                &version.version,
                &rp,
                json,
                |c, t| {
                    plan::set_done(
                        c,
                        &t.repo,
                        &t.scope,
                        &t.version,
                        &item,
                        true,
                        json,
                        &mut std::io::stdout(),
                    )
                },
            )
        }
        PlanAction::Reopen {
            item,
            version,
            common,
        } => {
            let json = common.json;
            let repo_arg = common.repo;
            let scope_arg = common.scope;
            plan_with_version(
                repo_arg.as_deref(),
                scope_arg.as_deref(),
                &version.version,
                &rp,
                json,
                |c, t| {
                    plan::set_done(
                        c,
                        &t.repo,
                        &t.scope,
                        &t.version,
                        &item,
                        false,
                        json,
                        &mut std::io::stdout(),
                    )
                },
            )
        }
        PlanAction::Remove {
            item,
            version,
            common,
        } => {
            let json = common.json;
            let repo_arg = common.repo;
            let scope_arg = common.scope;
            plan_with_version(
                repo_arg.as_deref(),
                scope_arg.as_deref(),
                &version.version,
                &rp,
                json,
                |c, t| {
                    plan::remove(
                        c,
                        &t.repo,
                        &t.scope,
                        &t.version,
                        &item,
                        json,
                        &mut std::io::stdout(),
                    )
                },
            )
        }
        PlanAction::Clean { version, common } => {
            let json = common.json;
            let repo_arg = common.repo;
            let scope_arg = common.scope;
            plan_with_version(
                repo_arg.as_deref(),
                scope_arg.as_deref(),
                &version.version,
                &rp,
                json,
                |c, t| {
                    plan::clean(
                        c,
                        &t.repo,
                        &t.scope,
                        &t.version,
                        json,
                        &mut std::io::stdout(),
                    )
                },
            )
        }
        PlanAction::Delete {
            version,
            yes,
            common,
        } => {
            let json = common.json;
            let repo_arg = common.repo;
            let scope_arg = common.scope;
            let cwd = std::env::current_dir().unwrap_or_else(|_| rp.clone());
            let target = match plan::resolve_version(
                repo_arg.as_deref(),
                scope_arg.as_deref(),
                &version.version,
                &cwd,
                &rp,
            ) {
                Ok(t) => t,
                Err(e) => return plan_error(e, json),
            };
            if !yes {
                match confirm_delete(&target.repo, &target.scope, &target.version) {
                    Ok(true) => {}
                    Ok(false) => return Err("已取消删除".into()),
                    Err(e) => return Err(e),
                }
            }
            let client = ProviderClient::from_env();
            match plan::delete(
                &client,
                &target.repo,
                &target.scope,
                &target.version,
                json,
                &mut std::io::stdout(),
            ) {
                Ok(()) => Ok(()),
                Err(e) => plan_error(e, json),
            }
        }
    }
}

fn plan_with_version<F>(
    repo_arg: Option<&str>,
    scope_arg: Option<&str>,
    version_arg: &str,
    repo_path: &std::path::Path,
    json: bool,
    f: F,
) -> Result<(), String>
where
    F: FnOnce(&ProviderClient, &plan::PlanVersion) -> Result<(), PlanError>,
{
    let cwd = std::env::current_dir().unwrap_or_else(|_| repo_path.to_path_buf());
    let target = match plan::resolve_version(repo_arg, scope_arg, version_arg, &cwd, repo_path) {
        Ok(t) => t,
        Err(e) => return plan_error(e, json),
    };
    let client = ProviderClient::from_env();
    match f(&client, &target) {
        Ok(()) => Ok(()),
        Err(e) => plan_error(e, json),
    }
}

fn plan_error(e: PlanError, json: bool) -> Result<(), String> {
    if json {
        if let Some(body) = e.provider_body_json() {
            eprintln!("{}", body);
            return Err(String::new());
        }
    }
    Err(e.to_string())
}

fn confirm_delete(repo: &str, scope: &str, version: &str) -> Result<bool, String> {
    use std::io::{IsTerminal, Write as _};
    if !std::io::stdin().is_terminal() {
        return Err("非交互环境删除 plan 需显式传入 -y/--yes".into());
    }
    print!(
        "确认删除 {}/{} 版本 {} 的 plan？[y/N] ",
        repo, scope, version
    );
    std::io::stdout().flush().ok();
    let mut line = String::new();
    std::io::stdin()
        .read_line(&mut line)
        .map_err(|e| e.to_string())?;
    Ok(matches!(line.trim(), "y" | "Y" | "yes" | "YES"))
}

fn run_release(action: ReleaseAction) -> Result<(), String> {
    match action {
        ReleaseAction::Audit { scope, remote } => run_release_audit(scope, remote),
        ReleaseAction::Publish {
            version,
            yes,
            force,
            dry_run,
            registry,
        } => {
            let rp = repo_path();
            qtcloud_devops_cli::release::status_with(&rp, false);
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
            qtcloud_devops_cli::release::status_with(&rp, false);
            result.map_err(|e| format!("{}", e))
        }
        ReleaseAction::Status { remote } => {
            qtcloud_devops_cli::release::status_with(&repo_path(), remote);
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

fn run_release_audit(scope: Option<String>, remote: bool) -> Result<(), String> {
    let rp = repo_path();
    let all_items = qtcloud_devops_cli::release::audit_with(&rp, scope.as_deref(), remote)?;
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
    println!("  build status / clean / audit / report");
    println!("  test  status / clean / audit / report");
    println!("  develop status");
    println!(
        "  plan  status / show / init / add / update / done / reopen / remove / clean / delete"
    );
    println!("  release status / audit / publish");
    println!("  deploy init / status / audit");
    println!();
    println!("Cross-stage:");
    println!("  auth  login / status / logout");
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
    qtcloud_devops_cli::develop::status(&rp);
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
