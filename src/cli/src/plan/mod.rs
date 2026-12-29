//! 版本规划（plan）：provider plan API 的 CLI 封装。
//!
//! 规划正本在 provider（`/repos/{repo}/scopes/{scope}/versions/{version}/plan`）：
//! 本地不落盘、不解析 ROADMAP/TODO 文件、不做 git 操作。
//! 命令行设计见 `docs/api-references/cli/plan.md`。

use std::fmt;
use std::io::Write;
use std::path::Path;

use serde::{Deserialize, Serialize};

use crate::provider::{ProviderClient, ProviderError};

/// CHANGELOG 分类枚举（与 provider 一致）。
pub const CATEGORIES: &[&str] = &[
    "added",
    "changed",
    "fixed",
    "removed",
    "deprecated",
    "security",
];

// ═══════════════════════════════════════════════════════════════════════
// 模型（对齐 provider plan API）
// ═══════════════════════════════════════════════════════════════════════

#[derive(Debug, Clone, Deserialize)]
pub struct PlanItem {
    pub id: String,
    pub title: String,
    #[serde(default)]
    pub category: String,
    pub done: bool,
    #[serde(default)]
    pub created_at: String,
    #[serde(default)]
    pub updated_at: String,
}

#[derive(Debug, Clone, Copy, Default, Deserialize)]
pub struct Progress {
    pub done: usize,
    pub total: usize,
}

#[derive(Debug, Clone, Deserialize)]
pub struct Plan {
    pub id: String,
    #[serde(default)]
    pub repo: String,
    #[serde(default)]
    pub scope: String,
    pub version: String,
    #[serde(default)]
    pub prerelease: bool,
    #[serde(default)]
    pub items: Vec<PlanItem>,
    #[serde(default)]
    pub progress: Progress,
    #[serde(default)]
    pub created_at: String,
    #[serde(default)]
    pub updated_at: String,
}

/// 新增条目 / `--file` 导入的条目输入（与 provider 请求体同形）。
#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ItemInput {
    pub title: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub category: Option<String>,
    #[serde(default)]
    pub done: bool,
}

#[derive(Debug, Serialize)]
struct CreatePlanBody {
    items: Vec<ItemInput>,
}

#[derive(Debug, Serialize)]
struct PatchItemBody {
    #[serde(skip_serializing_if = "Option::is_none")]
    title: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    category: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    done: Option<bool>,
}

// ═══════════════════════════════════════════════════════════════════════
// 错误
// ═══════════════════════════════════════════════════════════════════════

#[derive(Debug)]
pub enum PlanError {
    /// provider 调用错误（保留原始错误体供 `--json` 输出）。
    Provider(ProviderError),
    /// 本地校验 / 提示类错误。
    Message(String),
}

impl PlanError {
    /// provider 原始嵌套错误体（`--json` 场景原样写到 stderr）。
    pub fn provider_body_json(&self) -> Option<&str> {
        match self {
            Self::Provider(e) => e.error_body_json(),
            Self::Message(_) => None,
        }
    }
}

impl fmt::Display for PlanError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::Provider(e) => write!(f, "{}", e),
            Self::Message(message) => f.write_str(message),
        }
    }
}

impl std::error::Error for PlanError {}

impl From<ProviderError> for PlanError {
    fn from(err: ProviderError) -> Self {
        Self::Provider(err)
    }
}

impl From<std::io::Error> for PlanError {
    fn from(err: std::io::Error) -> Self {
        Self::Message(err.to_string())
    }
}

// ═══════════════════════════════════════════════════════════════════════
// 目标解析（repo / scope / version）
// ═══════════════════════════════════════════════════════════════════════

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct PlanScope {
    pub repo: String,
    pub scope: String,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct PlanVersion {
    pub repo: String,
    pub scope: String,
    pub version: String,
}

/// 拆分带 scope 前缀的版本号（`cli/v0.14.0` → `Some("cli")`, `"v0.14.0"`）。
pub fn split_version(raw: &str) -> (Option<&str>, &str) {
    match raw.find('/') {
        Some(idx) => (Some(&raw[..idx]), &raw[idx + 1..]),
        None => (None, raw),
    }
}

/// 仓库名：`--repo` 优先；其次从 git `origin` 远程推断；回退为仓库根目录名。
pub fn resolve_repo(repo_arg: Option<&str>, repo_path: &Path) -> String {
    if let Some(r) = repo_arg.map(str::trim).filter(|s| !s.is_empty()) {
        return r.to_string();
    }
    if let Some(name) = repo_name_from_remote(repo_path) {
        return name;
    }
    repo_path
        .file_name()
        .map(|s| s.to_string_lossy().to_string())
        .unwrap_or_default()
}

fn repo_name_from_remote(repo_path: &Path) -> Option<String> {
    let repo = gix::open(repo_path).ok()?;
    let remote = repo.find_remote("origin").ok()?;
    let url = remote.url(gix::remote::Direction::Fetch)?;
    let raw = url.to_string();
    let trimmed = raw.trim_end_matches('/').trim_end_matches(".git");
    let name = trimmed.rsplit(['/', ':']).next()?;
    if name.is_empty() {
        None
    } else {
        Some(name.to_string())
    }
}

fn resolve_scope_name(
    scope_arg: Option<&str>,
    version_scope: Option<&str>,
    cwd: &Path,
    repo_path: &Path,
) -> Result<String, PlanError> {
    if let (Some(from_arg), Some(from_version)) = (scope_arg, version_scope) {
        if from_arg != from_version {
            return Err(PlanError::Message(format!(
                "版本号中的 scope `{}` 与 --scope `{}` 冲突",
                from_version, from_arg
            )));
        }
    }
    if let Some(scope) = scope_arg.map(str::trim).filter(|s| !s.is_empty()) {
        return Ok(scope.to_string());
    }
    if let Some(scope) = version_scope {
        return Ok(scope.to_string());
    }
    detect_scope(cwd, repo_path)
}

fn detect_scope(cwd: &Path, repo_path: &Path) -> Result<String, PlanError> {
    let contract = crate::contract::load(repo_path);
    if let Some(scope) = contract.find_scope_by_path(repo_path, cwd) {
        return Ok(scope.name.clone());
    }
    Err(PlanError::Message(
        "无法判定当前目录所属 scope，请显式传入 --scope".into(),
    ))
}

/// 解析 repo 与 scope（`plan status` 用）。
pub fn resolve_scope(
    repo_arg: Option<&str>,
    scope_arg: Option<&str>,
    cwd: &Path,
    repo_path: &Path,
) -> Result<PlanScope, PlanError> {
    Ok(PlanScope {
        repo: resolve_repo(repo_arg, repo_path),
        scope: resolve_scope_name(scope_arg, None, cwd, repo_path)?,
    })
}

/// 解析 repo / scope / version（其余 `plan` 子命令用）。
pub fn resolve_version(
    repo_arg: Option<&str>,
    scope_arg: Option<&str>,
    version_arg: &str,
    cwd: &Path,
    repo_path: &Path,
) -> Result<PlanVersion, PlanError> {
    let (version_scope, version) = split_version(version_arg.trim());
    if version.is_empty() {
        return Err(PlanError::Message("版本号不能为空".into()));
    }
    let scope = resolve_scope_name(scope_arg, version_scope, cwd, repo_path)?;
    Ok(PlanVersion {
        repo: resolve_repo(repo_arg, repo_path),
        scope,
        version: version.to_string(),
    })
}

// ═══════════════════════════════════════════════════════════════════════
// 条目引用解析与格式化（纯函数）
// ═══════════════════════════════════════════════════════════════════════

/// 解析条目引用：先按 `item_id` 精确匹配，再按 `title` 精确匹配；
/// 唯一命中才返回，多个命中报歧义并列出候选。
pub fn resolve_item<'a>(plan: &'a Plan, reference: &str) -> Result<&'a PlanItem, String> {
    if let Some(item) = plan.items.iter().find(|i| i.id == reference) {
        return Ok(item);
    }
    let matched: Vec<&PlanItem> = plan.items.iter().filter(|i| i.title == reference).collect();
    match matched.len() {
        1 => Ok(matched[0]),
        0 => Err(format!("条目不存在: {}", reference)),
        _ => {
            let mut msg = format!(
                "条目引用存在歧义（{} 个匹配），请改用 item_id：",
                matched.len()
            );
            for item in matched {
                msg.push_str(&format!("\n  {}  {}", item.id, item.title));
            }
            Err(msg)
        }
    }
}

/// 进度百分比（向下取整；无条目时为 0）。
pub fn percent(done: usize, total: usize) -> u32 {
    if total == 0 {
        0
    } else {
        (done as f64 * 100.0 / total as f64).floor() as u32
    }
}

/// `plan status` 的文本输出。
pub fn format_status(repo: &str, scope: &str, plans: &[Plan]) -> String {
    let mut out = format!("规划状态 — {}/{}\n{}\n", repo, scope, "-".repeat(40));
    if plans.is_empty() {
        out.push_str("  暂无版本规划\n");
        return out;
    }
    let width = plans
        .iter()
        .map(|p| p.version.len())
        .max()
        .unwrap_or(0)
        .max(14);
    for p in plans {
        out.push_str(&format!(
            "  {:<width$}  {}/{}  {:>3}%\n",
            p.version,
            p.progress.done,
            p.progress.total,
            percent(p.progress.done, p.progress.total),
            width = width
        ));
    }
    out
}

/// `plan show` 的文本输出。
pub fn format_plan(plan: &Plan) -> String {
    let mut out = format!(
        "{} 规划（{}/{}，{}%）\n{}\n",
        plan.version,
        plan.progress.done,
        plan.progress.total,
        percent(plan.progress.done, plan.progress.total),
        "-".repeat(40)
    );
    if plan.items.is_empty() {
        out.push_str("  （暂无条目）\n");
    }
    for item in &plan.items {
        out.push_str(&format!(
            "  [{}] {}  {}",
            if item.done { "x" } else { " " },
            item.id,
            item.title
        ));
        if !item.category.is_empty() {
            out.push_str(&format!("  [{}]", item.category));
        }
        out.push('\n');
    }
    out
}

// ═══════════════════════════════════════════════════════════════════════
// provider 路径与内部工具
// ═══════════════════════════════════════════════════════════════════════

fn plans_path(repo: &str, scope: &str) -> String {
    format!("/repos/{}/scopes/{}/plans", repo, scope)
}

fn plan_path(repo: &str, scope: &str, version: &str) -> String {
    format!("/repos/{}/scopes/{}/versions/{}/plan", repo, scope, version)
}

fn items_path(repo: &str, scope: &str, version: &str) -> String {
    format!("{}/items", plan_path(repo, scope, version))
}

fn item_path(repo: &str, scope: &str, version: &str, item_id: &str) -> String {
    format!("{}/items/{}", plan_path(repo, scope, version), item_id)
}

fn clean_path(repo: &str, scope: &str, version: &str) -> String {
    format!("{}/clean", plan_path(repo, scope, version))
}

fn roadmap_path(repo: &str, scope: &str) -> String {
    format!("/repos/{}/scopes/{}/roadmap", repo, scope)
}

fn todo_path(repo: &str, scope: &str, version: &str) -> String {
    format!("/repos/{}/scopes/{}/versions/{}/todo", repo, scope, version)
}

fn decode<T: serde::de::DeserializeOwned>(body: &str) -> Result<T, PlanError> {
    serde_json::from_str(body)
        .map_err(|e| PlanError::Provider(ProviderError::Decode(e.to_string())))
}

fn write_json(out: &mut impl Write, body: &str) -> Result<(), PlanError> {
    writeln!(out, "{}", body.trim_end())?;
    Ok(())
}

fn map_plan_not_found(err: ProviderError, version: &str, json: bool) -> PlanError {
    if !json && err.is_not_found() {
        PlanError::Message(format!(
            "版本 {} 的 plan 不存在，先执行 `qtcloud-devops plan init -v {}`",
            version, version
        ))
    } else {
        PlanError::Provider(err)
    }
}

fn fetch_plan(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
    json: bool,
) -> Result<Plan, PlanError> {
    let body = client
        .get(&plan_path(repo, scope, version))
        .map_err(|e| map_plan_not_found(e, version, json))?;
    decode(&body)
}

fn load_items_file(file: Option<&str>) -> Result<Vec<ItemInput>, PlanError> {
    let content = match file {
        None => return Ok(Vec::new()),
        Some("-") => {
            let mut buf = String::new();
            std::io::Read::read_to_string(&mut std::io::stdin(), &mut buf)?;
            buf
        }
        Some(path) => std::fs::read_to_string(path)
            .map_err(|e| PlanError::Message(format!("读取 {} 失败: {}", path, e)))?,
    };
    if content.trim().is_empty() {
        return Ok(Vec::new());
    }
    serde_json::from_str::<Vec<ItemInput>>(&content).map_err(|e| {
        PlanError::Message(format!(
            "--file 必须是条目 JSON 数组（每项 title / category? / done?）: {}",
            e
        ))
    })
}

// ═══════════════════════════════════════════════════════════════════════
// 子命令实现
// ═══════════════════════════════════════════════════════════════════════

/// `plan status`：列出 scope 下所有版本的 plan。
pub fn status(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    json: bool,
    out: &mut impl Write,
) -> Result<(), PlanError> {
    let body = client.get(&plans_path(repo, scope))?;
    if json {
        return write_json(out, &body);
    }
    let plans: Vec<Plan> = decode(&body)?;
    write!(out, "{}", format_status(repo, scope, &plans))?;
    Ok(())
}

/// `plan show`：查看单个版本 plan。
pub fn show(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
    json: bool,
    out: &mut impl Write,
) -> Result<(), PlanError> {
    let body = client
        .get(&plan_path(repo, scope, version))
        .map_err(|e| map_plan_not_found(e, version, json))?;
    if json {
        return write_json(out, &body);
    }
    let plan: Plan = decode(&body)?;
    write!(out, "{}", format_plan(&plan))?;
    Ok(())
}

/// `plan init`：创建版本 plan（可带初始条目）。
pub fn init(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
    file: Option<&str>,
    json: bool,
    out: &mut impl Write,
) -> Result<(), PlanError> {
    let items = load_items_file(file)?;
    let body = CreatePlanBody { items };
    match client.post(&plan_path(repo, scope, version), &body) {
        Ok(raw) => {
            if json {
                return write_json(out, &raw);
            }
            let plan: Plan = decode(&raw)?;
            writeln!(
                out,
                "✓ 已创建 {} 的 plan（{} 条）",
                version,
                plan.items.len()
            )?;
            Ok(())
        }
        Err(e) => {
            if !json && e.status() == Some(409) {
                return Err(PlanError::Message(format!(
                    "版本 {} 的 plan 已存在，可用 `plan show` 查看或 `plan add` 追加条目",
                    version
                )));
            }
            Err(PlanError::Provider(e))
        }
    }
}

/// `plan add`：新增条目。
#[allow(clippy::too_many_arguments)]
pub fn add(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
    title: &str,
    category: Option<&str>,
    done: bool,
    json: bool,
    out: &mut impl Write,
) -> Result<(), PlanError> {
    let body = ItemInput {
        title: title.to_string(),
        category: category.map(|s| s.to_string()),
        done,
    };
    let raw = client.post(&items_path(repo, scope, version), &body)?;
    if json {
        return write_json(out, &raw);
    }
    let plan: Plan = decode(&raw)?;
    let new_item = plan.items.last();
    let id = new_item.map(|i| i.id.as_str()).unwrap_or("-");
    let shown_title = new_item.map(|i| i.title.as_str()).unwrap_or(title);
    writeln!(
        out,
        "✓ 已添加 {}：{}（进度 {}/{}）",
        id, shown_title, plan.progress.done, plan.progress.total
    )?;
    Ok(())
}

/// `plan update`：修改条目标题或分类。
#[allow(clippy::too_many_arguments)]
pub fn update(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
    item_ref: &str,
    title: Option<&str>,
    category: Option<&str>,
    json: bool,
    out: &mut impl Write,
) -> Result<(), PlanError> {
    if title.is_none() && category.is_none() {
        return Err(PlanError::Message(
            "plan update 至少提供 --title 或 --category".into(),
        ));
    }
    let plan = fetch_plan(client, repo, scope, version, json)?;
    let item_id = resolve_item(&plan, item_ref)
        .map_err(PlanError::Message)?
        .id
        .clone();
    let patch = PatchItemBody {
        title: title.map(str::to_string),
        category: category.map(str::to_string),
        done: None,
    };
    let raw = client.patch(&item_path(repo, scope, version, &item_id), &patch)?;
    if json {
        return write_json(out, &raw);
    }
    let updated: Plan = decode(&raw)?;
    let shown = updated
        .items
        .iter()
        .find(|i| i.id == item_id)
        .map(|i| i.title.as_str())
        .unwrap_or(item_ref);
    writeln!(
        out,
        "✓ 已更新 {}：{}（进度 {}/{}）",
        item_id, shown, updated.progress.done, updated.progress.total
    )?;
    Ok(())
}

/// `plan done` / `plan reopen`：标记完成状态。
#[allow(clippy::too_many_arguments)]
pub fn set_done(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
    item_ref: &str,
    done: bool,
    json: bool,
    out: &mut impl Write,
) -> Result<(), PlanError> {
    let plan = fetch_plan(client, repo, scope, version, json)?;
    let item_id = resolve_item(&plan, item_ref)
        .map_err(PlanError::Message)?
        .id
        .clone();
    let patch = PatchItemBody {
        title: None,
        category: None,
        done: Some(done),
    };
    let raw = client.patch(&item_path(repo, scope, version, &item_id), &patch)?;
    if json {
        return write_json(out, &raw);
    }
    let updated: Plan = decode(&raw)?;
    let shown = updated
        .items
        .iter()
        .find(|i| i.id == item_id)
        .map(|i| i.title.as_str())
        .unwrap_or(item_ref);
    let action = if done { "已完成" } else { "已重新打开" };
    writeln!(
        out,
        "✓ {} {}：{}（进度 {}/{}）",
        action, item_id, shown, updated.progress.done, updated.progress.total
    )?;
    Ok(())
}

/// `plan remove`：删除条目。
pub fn remove(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
    item_ref: &str,
    json: bool,
    out: &mut impl Write,
) -> Result<(), PlanError> {
    let plan = fetch_plan(client, repo, scope, version, json)?;
    let item = resolve_item(&plan, item_ref)
        .map_err(PlanError::Message)?
        .clone();
    let raw = client.delete(&item_path(repo, scope, version, &item.id))?;
    if json {
        return write_json(out, &raw);
    }
    let updated: Plan = decode(&raw)?;
    writeln!(
        out,
        "✓ 已删除 {}：{}（进度 {}/{}）",
        item.id, item.title, updated.progress.done, updated.progress.total
    )?;
    Ok(())
}

/// `plan clean`：清理已完成条目（plan 本身保留）。
pub fn clean(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
    json: bool,
    out: &mut impl Write,
) -> Result<(), PlanError> {
    let before = fetch_plan(client, repo, scope, version, json)?;
    let removed = before.items.iter().filter(|i| i.done).count();
    let raw = client.post(&clean_path(repo, scope, version), &serde_json::json!({}))?;
    if json {
        return write_json(out, &raw);
    }
    let after: Plan = decode(&raw)?;
    writeln!(
        out,
        "✓ 已清理 {} 条已完成条目（剩余 {} 条）",
        removed,
        after.items.len()
    )?;
    Ok(())
}

/// `plan delete`：删除整个版本 plan（确认逻辑在调用方）。
pub fn delete(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
    json: bool,
    out: &mut impl Write,
) -> Result<(), PlanError> {
    match client.delete(&plan_path(repo, scope, version)) {
        Ok(_) => {
            if json {
                writeln!(out, "{{\"deleted\":true}}")?;
            } else {
                writeln!(out, "✓ 已删除 {} 的 plan", version)?;
            }
            Ok(())
        }
        Err(e) => Err(map_plan_not_found(e, version, json)),
    }
}

/// `plan export`：导出 ROADMAP（省略 version）或 TODO（指定正式版）Markdown。
///
/// - 省略 `version`：`GET /repos/{repo}/scopes/{scope}/roadmap`，导出 scope 下正式版本计划；
/// - 指定 `version`：`GET .../versions/{version}/todo`，导出该正式版下预发布版本计划；
/// - `--json` 以 `?format=json` 取 `{"markdown":"..."}` 并原样输出；
/// - `--output` 写 Markdown 文件（`--json` 时提取 `markdown` 字段写入）。
#[allow(clippy::too_many_arguments)]
pub fn export(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: Option<&str>,
    output: Option<&str>,
    json: bool,
    out: &mut impl Write,
) -> Result<(), PlanError> {
    let path = match version {
        Some(v) => todo_path(repo, scope, v),
        None => roadmap_path(repo, scope),
    };
    let request_path = if json {
        format!("{}?format=json", path)
    } else {
        path
    };
    let body = client
        .get(&request_path)
        .map_err(|e| map_export_error(e, json))?;
    if let Some(file) = output {
        let markdown = if json {
            markdown_from_json(&body)?
        } else {
            body.clone()
        };
        std::fs::write(file, markdown.as_bytes())
            .map_err(|e| PlanError::Message(format!("写入 {} 失败: {}", file, e)))?;
        if json {
            return write_json(out, &body);
        }
        writeln!(out, "✓ 已导出到 {}", file)?;
        return Ok(());
    }
    if json {
        return write_json(out, &body);
    }
    write!(out, "{}", body)?;
    if !body.ends_with('\n') {
        writeln!(out)?;
    }
    Ok(())
}

fn markdown_from_json(body: &str) -> Result<String, PlanError> {
    let value: serde_json::Value = decode(body)?;
    value
        .get("markdown")
        .and_then(|m| m.as_str())
        .map(str::to_string)
        .ok_or_else(|| PlanError::Provider(ProviderError::Decode("响应缺少 markdown 字段".into())))
}

fn map_export_error(err: ProviderError, json: bool) -> PlanError {
    if json {
        return PlanError::Provider(err);
    }
    if let (Some(status), Some((code, message))) = (err.status(), err.nested_error()) {
        match (status, code.as_str()) {
            (503, "llm_unavailable") => {
                return PlanError::Message(format!(
                    "provider 未配置 DeepSeek（LLM_API_KEY / DEEPSEEK_API_KEY），导出不可用（503 llm_unavailable）：{}",
                    message
                ))
            }
            (502, "llm_error") => {
                return PlanError::Message(format!(
                    "provider 调用 DeepSeek 失败（502 llm_error）：{}",
                    message
                ))
            }
            (400, "invalid_request") if message.contains("预发布版本") => {
                return PlanError::Message(format!(
                    "{}；TODO 仅支持正式版本，请传入其所属正式版（如 v0.12.0）",
                    message
                ))
            }
            _ => {}
        }
    }
    PlanError::Provider(err)
}

#[derive(Serialize)]
struct ImportBody<'a> {
    markdown: &'a str,
}

/// `plan import`：读取 ROADMAP（省略 version）或 TODO（指定正式版）Markdown 并导入 provider。
///
/// - 省略 `version`：`PUT /repos/{repo}/scopes/{scope}/roadmap`；
/// - 指定 `version`：`PUT .../versions/{version}/todo`；
/// - `--json` 原样输出 provider 返回的 `PlanResponse[]`。
#[allow(clippy::too_many_arguments)]
pub fn import(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: Option<&str>,
    file: &str,
    json: bool,
    out: &mut impl Write,
) -> Result<(), PlanError> {
    let markdown = read_markdown_file(file)?;
    let path = match version {
        Some(v) => todo_path(repo, scope, v),
        None => roadmap_path(repo, scope),
    };
    let body = ImportBody {
        markdown: &markdown,
    };
    let raw = client
        .put(&path, &body)
        .map_err(|e| map_import_error(e, json))?;
    if json {
        return write_json(out, &raw);
    }
    let plans: Vec<Plan> = decode(&raw)?;
    let total: usize = plans.iter().map(|p| p.items.len()).sum();
    writeln!(out, "✓ 已导入 {} 个版本（{} 条条目）", plans.len(), total)?;
    write!(out, "{}", format_status(repo, scope, &plans))?;
    Ok(())
}

fn read_markdown_file(file: &str) -> Result<String, PlanError> {
    if file == "-" {
        let mut buf = String::new();
        std::io::Read::read_to_string(&mut std::io::stdin(), &mut buf)?;
        return Ok(buf);
    }
    std::fs::read_to_string(file)
        .map_err(|e| PlanError::Message(format!("读取 {} 失败: {}", file, e)))
}

fn map_import_error(err: ProviderError, json: bool) -> PlanError {
    if json {
        return PlanError::Provider(err);
    }
    if let (Some(status), Some((code, message))) = (err.status(), err.nested_error()) {
        match (status, code.as_str()) {
            (503, "llm_unavailable") => {
                return PlanError::Message(format!(
                    "provider 未配置 DeepSeek（LLM_API_KEY / DEEPSEEK_API_KEY），导入不可用（503 llm_unavailable）：{}",
                    message
                ))
            }
            (502, "llm_error") => {
                return PlanError::Message(format!(
                    "provider 调用 DeepSeek 失败（502 llm_error）：{}",
                    message
                ))
            }
            (400, "invalid_request") if message.contains("预发布版本") => {
                return PlanError::Message(format!(
                    "{}；TODO 仅支持正式版本，请传入其所属正式版（如 v0.12.0）",
                    message
                ))
            }
            _ => {}
        }
    }
    if err.status() == Some(504) {
        return PlanError::Message(
            "provider 返回 504（网关超时）：导入写请求不自动重试，FC 可能已处理完成；重试前请先确认 plan，或将 QTCLOUD_DEVOPS_API_BASE_URL 指向直连地址 / 带 Idempotency-Key 重试"
                .into(),
        );
    }
    PlanError::Provider(err)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::provider::{HttpRequest, HttpResponse, RetryPolicy, Transport};
    use std::collections::VecDeque;
    use std::sync::{Arc, Mutex};
    use std::time::Duration;

    const PLAN_JSON: &str = r#"{
        "id": "p1",
        "repo": "qtcloud-devops",
        "scope": "cli",
        "version": "v0.14.0",
        "prerelease": false,
        "items": [
            {"id": "i1", "title": "contract 消费对齐云端", "category": "changed", "done": true, "created_at": "", "updated_at": ""},
            {"id": "i2", "title": "plan CLI 对接云端", "category": "added", "done": false, "created_at": "", "updated_at": ""}
        ],
        "progress": {"done": 1, "total": 2},
        "created_at": "",
        "updated_at": ""
    }"#;

    #[derive(Debug, Clone, PartialEq, Eq)]
    struct Recorded {
        method: String,
        url: String,
        body: Option<String>,
    }

    struct ScriptedTransport {
        responses: Mutex<VecDeque<Result<(u16, String), String>>>,
        calls: Mutex<Vec<Recorded>>,
    }

    impl ScriptedTransport {
        fn new(responses: Vec<Result<(u16, String), String>>) -> Arc<Self> {
            Arc::new(Self {
                responses: Mutex::new(responses.into()),
                calls: Mutex::new(Vec::new()),
            })
        }

        fn calls(&self) -> Vec<Recorded> {
            self.calls.lock().unwrap().clone()
        }
    }

    impl Transport for ScriptedTransport {
        fn send(&self, req: &HttpRequest) -> Result<HttpResponse, String> {
            self.calls.lock().unwrap().push(Recorded {
                method: req.method.to_string(),
                url: req.url.clone(),
                body: req.body.clone(),
            });
            match self
                .responses
                .lock()
                .unwrap()
                .pop_front()
                .unwrap_or_else(|| Err("脚本未提供更多响应".into()))
            {
                Ok((status, body)) => Ok(HttpResponse { status, body }),
                Err(message) => Err(message),
            }
        }
    }

    fn client(
        responses: Vec<Result<(u16, String), String>>,
    ) -> (ProviderClient, Arc<ScriptedTransport>) {
        let transport = ScriptedTransport::new(responses);
        let client = ProviderClient::with_transport(
            "http://provider.test",
            transport.clone(),
            RetryPolicy {
                max_attempts: 1,
                delay: Duration::ZERO,
            },
            Duration::from_secs(1),
        );
        (client, transport)
    }

    fn ok(body: &str) -> Result<(u16, String), String> {
        Ok((200, body.to_string()))
    }

    fn not_found() -> Result<(u16, String), String> {
        Ok((
            404,
            "{\"error\":{\"code\":\"not_found\",\"message\":\"版本 v0.14.0 的 plan 不存在\"}}"
                .to_string(),
        ))
    }

    fn parse_plan() -> Plan {
        serde_json::from_str(PLAN_JSON).unwrap()
    }

    #[test]
    fn test_split_version() {
        assert_eq!(split_version("v0.14.0"), (None, "v0.14.0"));
        assert_eq!(split_version("cli/v0.14.0"), (Some("cli"), "v0.14.0"));
    }

    #[test]
    fn test_resolve_version_from_prefix_and_repo_arg() {
        let d = tempfile::tempdir().unwrap();
        let target = resolve_version(
            Some("qtcloud-devops"),
            None,
            "cli/v0.14.0",
            d.path(),
            d.path(),
        )
        .unwrap();
        assert_eq!(
            target,
            PlanVersion {
                repo: "qtcloud-devops".into(),
                scope: "cli".into(),
                version: "v0.14.0".into()
            }
        );
    }

    #[test]
    fn test_resolve_version_scope_conflict() {
        let d = tempfile::tempdir().unwrap();
        let err = resolve_version(
            Some("qtcloud-devops"),
            Some("cli"),
            "provider/v0.1.0",
            d.path(),
            d.path(),
        )
        .unwrap_err();
        assert!(err.to_string().contains("冲突"));
    }

    #[test]
    fn test_resolve_scope_requires_arg_when_undetectable() {
        let d = tempfile::tempdir().unwrap();
        let err = resolve_scope(Some("r"), None, d.path(), d.path()).unwrap_err();
        assert!(err.to_string().contains("--scope"));
        let ok = resolve_scope(Some("r"), Some("cli"), d.path(), d.path()).unwrap();
        assert_eq!(ok.scope, "cli");
    }

    #[test]
    fn test_percent() {
        assert_eq!(percent(1, 2), 50);
        assert_eq!(percent(2, 2), 100);
        assert_eq!(percent(0, 1), 0);
        assert_eq!(percent(0, 0), 0);
        assert_eq!(percent(2, 3), 66);
    }

    #[test]
    fn test_format_status() {
        let plans = vec![parse_plan()];
        let out = format_status("qtcloud-devops", "cli", &plans);
        assert!(out.contains("规划状态 — qtcloud-devops/cli"));
        assert!(out.contains("v0.14.0"));
        assert!(out.contains("1/2"));
        assert!(out.contains(" 50%"));
        let empty = format_status("qtcloud-devops", "cli", &[]);
        assert!(empty.contains("暂无版本规划"));
    }

    #[test]
    fn test_format_plan() {
        let out = format_plan(&parse_plan());
        assert!(out.contains("v0.14.0 规划（1/2，50%）"));
        assert!(out.contains("[x] i1  contract 消费对齐云端  [changed]"));
        assert!(out.contains("[ ] i2  plan CLI 对接云端  [added]"));
    }

    #[test]
    fn test_resolve_item() {
        let plan = parse_plan();
        assert_eq!(
            resolve_item(&plan, "i1").unwrap().title,
            "contract 消费对齐云端"
        );
        assert_eq!(resolve_item(&plan, "plan CLI 对接云端").unwrap().id, "i2");
        let missing = resolve_item(&plan, "不存在").unwrap_err();
        assert!(missing.contains("条目不存在"));
        // 歧义：同一标题两条
        let mut ambiguous = parse_plan();
        ambiguous.items[1].title = "contract 消费对齐云端".into();
        let err = resolve_item(&ambiguous, "contract 消费对齐云端").unwrap_err();
        assert!(err.contains("歧义"));
        assert!(err.contains("i1"));
        assert!(err.contains("i2"));
    }

    #[test]
    fn test_status_text_and_json() {
        let (c, t) = client(vec![
            ok(&format!("[{}]", PLAN_JSON)),
            ok(&format!("[{}]", PLAN_JSON)),
        ]);
        let mut out = Vec::new();
        status(&c, "qtcloud-devops", "cli", false, &mut out).unwrap();
        let text = String::from_utf8(out).unwrap();
        assert!(text.contains("规划状态 — qtcloud-devops/cli"));
        assert_eq!(
            t.calls()[0].url,
            "http://provider.test/repos/qtcloud-devops/scopes/cli/plans"
        );
        let mut out = Vec::new();
        status(&c, "qtcloud-devops", "cli", true, &mut out).unwrap();
        let json = String::from_utf8(out).unwrap();
        assert!(json.trim_start().starts_with('['));
        assert!(json.contains("v0.14.0"));
    }

    #[test]
    fn test_show_text_and_404_hint() {
        let (c, _t) = client(vec![ok(PLAN_JSON), not_found(), not_found()]);
        let mut out = Vec::new();
        show(&c, "qtcloud-devops", "cli", "v0.14.0", false, &mut out).unwrap();
        assert!(String::from_utf8(out).unwrap().contains("[x] i1"));

        // 文本模式 404 → 提示 plan init
        let mut out = Vec::new();
        let err = show(&c, "qtcloud-devops", "cli", "v0.14.0", false, &mut out).unwrap_err();
        assert!(err.to_string().contains("plan init"));

        // --json 模式 404 → 保留 provider 原始错误体
        let mut out = Vec::new();
        let err = show(&c, "qtcloud-devops", "cli", "v0.14.0", true, &mut out).unwrap_err();
        assert!(err.provider_body_json().unwrap().contains("not_found"));
    }

    #[test]
    fn test_init_with_file_and_empty() {
        let d = tempfile::tempdir().unwrap();
        let file = d.path().join("items.json");
        std::fs::write(
            &file,
            r#"[{"title":"a","category":"added"},{"title":"b","done":true}]"#,
        )
        .unwrap();
        let (c, t) = client(vec![
            ok("{\"id\":\"p1\",\"version\":\"v0.14.0\",\"items\":[{\"id\":\"i1\",\"title\":\"a\",\"category\":\"added\",\"done\":false},{\"id\":\"i2\",\"title\":\"b\",\"category\":\"\",\"done\":true}],\"progress\":{\"done\":1,\"total\":2}}"),
            ok("{\"id\":\"p1\",\"version\":\"v0.15.0\",\"items\":[],\"progress\":{\"done\":0,\"total\":0}}"),
        ]);
        let mut out = Vec::new();
        init(
            &c,
            "qtcloud-devops",
            "cli",
            "v0.14.0",
            Some(file.to_str().unwrap()),
            false,
            &mut out,
        )
        .unwrap();
        assert!(String::from_utf8(out)
            .unwrap()
            .contains("已创建 v0.14.0 的 plan（2 条）"));
        let body = t.calls()[0].body.clone().unwrap();
        assert!(body.contains("\"items\""));
        assert!(body.contains("\"category\":\"added\""));
        // 省略 --file 时创建空 plan
        let mut out = Vec::new();
        init(
            &c,
            "qtcloud-devops",
            "cli",
            "v0.15.0",
            None,
            false,
            &mut out,
        )
        .unwrap();
        assert_eq!(t.calls()[1].body.as_deref(), Some("{\"items\":[]}"));
    }

    #[test]
    fn test_init_conflict_hint_only_in_text_mode() {
        let conflict = || {
            Ok((
                409,
                "{\"error\":{\"code\":\"conflict\",\"message\":\"plan 已存在\"}}".to_string(),
            ))
        };
        let (c, _t) = client(vec![conflict(), conflict()]);
        let mut out = Vec::new();
        let err = init(&c, "r", "cli", "v0.14.0", None, false, &mut out).unwrap_err();
        assert!(err.to_string().contains("已存在"));
        let mut out = Vec::new();
        let err = init(&c, "r", "cli", "v0.14.0", None, true, &mut out).unwrap_err();
        assert!(err.provider_body_json().unwrap().contains("conflict"));
    }

    #[test]
    fn test_add_prints_new_item_id() {
        let updated = r#"{"id":"p1","version":"v0.14.0","items":[{"id":"i1","title":"a","category":"","done":true},{"id":"i2","title":"b","category":"","done":false},{"id":"i3","title":"新增条目","category":"added","done":false}],"progress":{"done":1,"total":3}}"#;
        let (c, t) = client(vec![ok(updated)]);
        let mut out = Vec::new();
        add(
            &c,
            "qtcloud-devops",
            "cli",
            "v0.14.0",
            "新增条目",
            Some("added"),
            false,
            false,
            &mut out,
        )
        .unwrap();
        let text = String::from_utf8(out).unwrap();
        assert!(text.contains("已添加 i3：新增条目"));
        assert!(text.contains("1/3"));
        assert_eq!(t.calls()[0].method, "POST");
        assert!(t.calls()[0].url.ends_with("/plan/items"));
        assert!(t.calls()[0]
            .body
            .as_deref()
            .unwrap()
            .contains("\"done\":false"));
    }

    #[test]
    fn test_update_requires_title_or_category() {
        let (c, _t) = client(vec![]);
        let mut out = Vec::new();
        let err = update(&c, "r", "cli", "v0.14.0", "i1", None, None, false, &mut out).unwrap_err();
        assert!(err.to_string().contains("至少提供"));
    }

    #[test]
    fn test_update_by_title_sends_patch() {
        let (c, t) = client(vec![ok(PLAN_JSON), ok(PLAN_JSON)]);
        let mut out = Vec::new();
        update(
            &c,
            "qtcloud-devops",
            "cli",
            "v0.14.0",
            "plan CLI 对接云端",
            Some("新标题"),
            None,
            false,
            &mut out,
        )
        .unwrap();
        assert!(String::from_utf8(out).unwrap().contains("已更新 i2"));
        assert_eq!(t.calls()[0].method, "GET");
        let patch_call = &t.calls()[1];
        assert_eq!(patch_call.method, "PATCH");
        assert!(patch_call.url.ends_with("/plan/items/i2"));
        assert_eq!(patch_call.body.as_deref(), Some("{\"title\":\"新标题\"}"));
    }

    #[test]
    fn test_update_clear_category_sends_empty_string() {
        let (c, t) = client(vec![ok(PLAN_JSON), ok(PLAN_JSON)]);
        let mut out = Vec::new();
        update(
            &c,
            "r",
            "cli",
            "v0.14.0",
            "i1",
            None,
            Some(""),
            false,
            &mut out,
        )
        .unwrap();
        assert_eq!(t.calls()[1].body.as_deref(), Some("{\"category\":\"\"}"));
    }

    #[test]
    fn test_done_and_reopen() {
        let (c, t) = client(vec![
            ok(PLAN_JSON),
            ok(PLAN_JSON),
            ok(PLAN_JSON),
            ok(PLAN_JSON),
        ]);
        let mut out = Vec::new();
        set_done(&c, "r", "cli", "v0.14.0", "i1", true, false, &mut out).unwrap();
        assert!(String::from_utf8(out).unwrap().contains("已完成 i1"));
        assert_eq!(t.calls()[1].body.as_deref(), Some("{\"done\":true}"));
        let mut out = Vec::new();
        set_done(&c, "r", "cli", "v0.14.0", "i1", false, false, &mut out).unwrap();
        assert!(String::from_utf8(out).unwrap().contains("已重新打开 i1"));
        assert_eq!(t.calls()[3].body.as_deref(), Some("{\"done\":false}"));
    }

    #[test]
    fn test_remove_item() {
        let after = r#"{"id":"p1","version":"v0.14.0","items":[{"id":"i2","title":"plan CLI 对接云端","category":"added","done":false}],"progress":{"done":0,"total":1}}"#;
        let (c, t) = client(vec![ok(PLAN_JSON), ok(after)]);
        let mut out = Vec::new();
        remove(&c, "r", "cli", "v0.14.0", "i1", false, &mut out).unwrap();
        let text = String::from_utf8(out).unwrap();
        assert!(text.contains("已删除 i1：contract 消费对齐云端"));
        assert!(text.contains("0/1"));
        assert_eq!(t.calls()[1].method, "DELETE");
    }

    #[test]
    fn test_clean_counts_removed() {
        let after = r#"{"id":"p1","version":"v0.14.0","items":[{"id":"i2","title":"plan CLI 对接云端","category":"added","done":false}],"progress":{"done":0,"total":1}}"#;
        let (c, t) = client(vec![ok(PLAN_JSON), ok(after)]);
        let mut out = Vec::new();
        clean(&c, "r", "cli", "v0.14.0", false, &mut out).unwrap();
        let text = String::from_utf8(out).unwrap();
        assert!(text.contains("已清理 1 条已完成条目"));
        assert!(text.contains("剩余 1 条"));
        assert!(t.calls()[1].url.ends_with("/plan/clean"));
        assert_eq!(t.calls()[1].method, "POST");
    }

    #[test]
    fn test_delete_outputs_json_or_text() {
        let (c, _t) = client(vec![ok(""), ok("")]);
        let mut out = Vec::new();
        delete(&c, "r", "cli", "v0.14.0", true, &mut out).unwrap();
        assert_eq!(String::from_utf8(out).unwrap().trim(), "{\"deleted\":true}");
        let mut out = Vec::new();
        delete(&c, "r", "cli", "v0.14.0", false, &mut out).unwrap();
        assert!(String::from_utf8(out)
            .unwrap()
            .contains("已删除 v0.14.0 的 plan"));
    }

    #[test]
    fn test_export_roadmap_text_and_url() {
        let md = "# ROADMAP\n\n## [v0.14.0]\n";
        let (c, t) = client(vec![ok(md)]);
        let mut out = Vec::new();
        export(&c, "qtcloud-devops", "cli", None, None, false, &mut out).unwrap();
        assert_eq!(String::from_utf8(out).unwrap(), md);
        assert_eq!(t.calls()[0].method, "GET");
        assert_eq!(
            t.calls()[0].url,
            "http://provider.test/repos/qtcloud-devops/scopes/cli/roadmap"
        );
    }

    #[test]
    fn test_export_todo_url_and_json() {
        let body = r##"{"markdown":"# TODO\n"}"##;
        let (c, t) = client(vec![ok(body)]);
        let mut out = Vec::new();
        export(&c, "r", "cli", Some("v0.12.0"), None, true, &mut out).unwrap();
        assert_eq!(String::from_utf8(out).unwrap().trim(), body);
        assert_eq!(
            t.calls()[0].url,
            "http://provider.test/repos/r/scopes/cli/versions/v0.12.0/todo?format=json"
        );
    }

    #[test]
    fn test_export_output_writes_markdown_file() {
        let d = tempfile::tempdir().unwrap();
        let file = d.path().join("ROADMAP.md");
        let md = "# ROADMAP\n\nbody\n";
        let (c, _t) = client(vec![ok(md)]);
        let mut out = Vec::new();
        export(
            &c,
            "r",
            "cli",
            None,
            Some(file.to_str().unwrap()),
            false,
            &mut out,
        )
        .unwrap();
        assert_eq!(std::fs::read_to_string(&file).unwrap(), md);
        assert!(String::from_utf8(out).unwrap().contains("已导出到"));
    }

    #[test]
    fn test_export_output_in_json_mode_writes_markdown_and_prints_json() {
        let d = tempfile::tempdir().unwrap();
        let file = d.path().join("TODO.md");
        let body = r##"{"markdown":"# TODO\n\nbody\n"}"##;
        let (c, _t) = client(vec![ok(body)]);
        let mut out = Vec::new();
        export(
            &c,
            "r",
            "cli",
            Some("v0.12.0"),
            Some(file.to_str().unwrap()),
            true,
            &mut out,
        )
        .unwrap();
        assert_eq!(std::fs::read_to_string(&file).unwrap(), "# TODO\n\nbody\n");
        assert_eq!(String::from_utf8(out).unwrap().trim(), body);
    }

    #[test]
    fn test_export_output_write_failure_reports_path() {
        let d = tempfile::tempdir().unwrap();
        let file = d.path().join("missing-dir").join("ROADMAP.md");
        let (c, _t) = client(vec![ok("# ROADMAP\n")]);
        let mut out = Vec::new();
        let err = export(
            &c,
            "r",
            "cli",
            None,
            Some(file.to_str().unwrap()),
            false,
            &mut out,
        )
        .unwrap_err();
        assert!(
            err.to_string().contains("missing-dir/ROADMAP.md"),
            "{}",
            err
        );
    }

    #[test]
    fn test_export_llm_error_hints_in_text_mode() {
        let unavailable = || {
            Ok((
                503,
                "{\"error\":{\"code\":\"llm_unavailable\",\"message\":\"LLM 未配置\"}}".to_string(),
            ))
        };
        let (c, _t) = client(vec![unavailable()]);
        let mut out = Vec::new();
        let err = export(&c, "r", "cli", None, None, false, &mut out).unwrap_err();
        let msg = err.to_string();
        assert!(msg.contains("DeepSeek"), "{msg}");
        assert!(msg.contains("llm_unavailable"), "{msg}");

        let llm_error = || {
            Ok((
                502,
                "{\"error\":{\"code\":\"llm_error\",\"message\":\"上游失败\"}}".to_string(),
            ))
        };
        let (c, _t) = client(vec![llm_error()]);
        let mut out = Vec::new();
        let err = export(&c, "r", "cli", None, None, false, &mut out).unwrap_err();
        let msg = err.to_string();
        assert!(msg.contains("llm_error"), "{msg}");
        assert!(msg.contains("上游失败"), "{msg}");
    }

    #[test]
    fn test_export_todo_prerelease_hint() {
        let body = "{\"error\":{\"code\":\"invalid_request\",\"message\":\"TODO 仅支持正式版本作为基准：v0.14.0-rc.1 是预发布版本\"}}";
        let (c, _t) = client(vec![Ok((400, body.to_string()))]);
        let mut out = Vec::new();
        let err = export(&c, "r", "cli", Some("v0.14.0-rc.1"), None, false, &mut out).unwrap_err();
        let msg = err.to_string();
        assert!(msg.contains("预发布版本"), "{msg}");
        assert!(msg.contains("正式版"), "{msg}");
    }

    #[test]
    fn test_export_unauthorized_hint_and_json_passthrough() {
        let unauthorized = || {
            Ok((
                401,
                "{\"error\":{\"code\":\"invalid_token\",\"message\":\"令牌无效\"}}".to_string(),
            ))
        };
        let (c, _t) = client(vec![unauthorized()]);
        let mut out = Vec::new();
        let err = export(&c, "r", "cli", None, None, false, &mut out).unwrap_err();
        assert!(err.to_string().contains("auth login"), "{}", err);

        let (c, _t) = client(vec![unauthorized()]);
        let mut out = Vec::new();
        let err = export(&c, "r", "cli", None, None, true, &mut out).unwrap_err();
        assert!(err.provider_body_json().unwrap().contains("invalid_token"));
    }

    #[test]
    fn test_export_retries_on_503_then_success() {
        let transport = ScriptedTransport::new(vec![
            Ok((
                503,
                "{\"error\":{\"code\":\"llm_unavailable\",\"message\":\"x\"}}".to_string(),
            )),
            ok("# ROADMAP\n"),
        ]);
        let c = ProviderClient::with_transport(
            "http://provider.test",
            transport.clone(),
            RetryPolicy {
                max_attempts: 2,
                delay: Duration::ZERO,
            },
            Duration::from_secs(1),
        );
        let mut out = Vec::new();
        export(&c, "r", "cli", None, None, false, &mut out).unwrap();
        assert_eq!(transport.calls().len(), 2);
    }

    #[test]
    fn test_import_roadmap_reads_file_and_puts_markdown() {
        let d = tempfile::tempdir().unwrap();
        let file = d.path().join("ROADMAP.md");
        std::fs::write(&file, "# ROADMAP\n\n## [v0.14.0]\n").unwrap();
        let (c, t) = client(vec![ok(&format!("[{}]", PLAN_JSON))]);
        let mut out = Vec::new();
        import(
            &c,
            "qtcloud-devops",
            "cli",
            None,
            file.to_str().unwrap(),
            false,
            &mut out,
        )
        .unwrap();
        assert_eq!(t.calls()[0].method, "PUT");
        assert_eq!(
            t.calls()[0].url,
            "http://provider.test/repos/qtcloud-devops/scopes/cli/roadmap"
        );
        let body = t.calls()[0].body.clone().unwrap();
        assert!(body.contains("# ROADMAP"), "{body}");
        assert!(body.contains("\"markdown\""), "{body}");
        let text = String::from_utf8(out).unwrap();
        assert!(text.contains("已导入 1 个版本（2 条条目）"), "{text}");
        assert!(text.contains("v0.14.0"), "{text}");
    }

    #[test]
    fn test_import_todo_uses_version_path_and_json_output() {
        let d = tempfile::tempdir().unwrap();
        let file = d.path().join("TODO.md");
        std::fs::write(&file, "# TODO\n").unwrap();
        let body = format!("[{}]", PLAN_JSON);
        let (c, t) = client(vec![ok(&body)]);
        let mut out = Vec::new();
        import(
            &c,
            "r",
            "cli",
            Some("v0.14.0"),
            file.to_str().unwrap(),
            true,
            &mut out,
        )
        .unwrap();
        assert_eq!(
            t.calls()[0].url,
            "http://provider.test/repos/r/scopes/cli/versions/v0.14.0/todo"
        );
        assert_eq!(String::from_utf8(out).unwrap().trim(), body);
    }

    #[test]
    fn test_import_missing_file_fails_locally_without_request() {
        let d = tempfile::tempdir().unwrap();
        let file = d.path().join("missing.md");
        let (c, t) = client(vec![]);
        let mut out = Vec::new();
        let err = import(
            &c,
            "r",
            "cli",
            None,
            file.to_str().unwrap(),
            false,
            &mut out,
        )
        .unwrap_err();
        assert!(err.to_string().contains("missing.md"), "{}", err);
        assert!(t.calls().is_empty());
    }

    #[test]
    fn test_import_error_hints() {
        let d = tempfile::tempdir().unwrap();
        let file = d.path().join("ROADMAP.md");
        std::fs::write(&file, "# ROADMAP\n").unwrap();
        let path = file.to_str().unwrap();

        let err_case = |status: u16, body: &str| {
            let (c, _t) = client(vec![Ok((status, body.to_string()))]);
            let mut out = Vec::new();
            import(&c, "r", "cli", None, path, false, &mut out).unwrap_err()
        };

        let err = err_case(
            401,
            "{\"error\":{\"code\":\"invalid_token\",\"message\":\"令牌无效\"}}",
        );
        assert!(err.to_string().contains("auth login"), "{}", err);

        let err = err_case(
            400,
            "{\"error\":{\"code\":\"invalid_request\",\"message\":\"版本 v9.9.9 未登记\"}}",
        );
        assert!(err.to_string().contains("v9.9.9"), "{}", err);

        let err = err_case(
            400,
            "{\"error\":{\"code\":\"invalid_request\",\"message\":\"TODO 仅支持正式版本作为基准：v0.14.0-rc.1 是预发布版本\"}}",
        );
        assert!(err.to_string().contains("正式版"), "{}", err);

        let err = err_case(
            502,
            "{\"error\":{\"code\":\"llm_error\",\"message\":\"上游失败\"}}",
        );
        assert!(err.to_string().contains("llm_error"), "{}", err);

        let err = err_case(
            503,
            "{\"error\":{\"code\":\"llm_unavailable\",\"message\":\"LLM 未配置\"}}",
        );
        assert!(err.to_string().contains("DeepSeek"), "{}", err);

        // 504：写请求不自动重试，提示直连 / Idempotency-Key
        let (c, t) = client(vec![Ok((504, "gateway timeout".to_string()))]);
        let mut out = Vec::new();
        let err = import(&c, "r", "cli", None, path, false, &mut out).unwrap_err();
        let msg = err.to_string();
        assert!(msg.contains("504"), "{msg}");
        assert!(msg.contains("Idempotency-Key"), "{msg}");
        assert_eq!(t.calls().len(), 1);

        // --json 保留 provider 原始错误体
        let (c, _t) = client(vec![Ok((
            400,
            "{\"error\":{\"code\":\"invalid_request\",\"message\":\"bad\"}}".to_string(),
        ))]);
        let mut out = Vec::new();
        let err = import(&c, "r", "cli", None, path, true, &mut out).unwrap_err();
        assert!(err
            .provider_body_json()
            .unwrap()
            .contains("invalid_request"));
    }
}
