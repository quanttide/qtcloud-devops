//! 阶段产出上报：把 build / test 阶段产出写入 provider 账本。
//!
//! 覆盖的 provider 写接口（均为整份 upsert，幂等）：
//! - build：`PUT .../versions/{version}/artifact`（构建制品元数据）
//! - test：`PUT .../versions/{version}/use-case`（能力清单快照）
//! - 阶段完成：`PUT .../versions/{version}/revision`（修订登记）
//! - 审计：`POST /audits`（build / test 审计报告）
//!
//! 自动上报只在存在 qtcloud-auth 登录令牌时进行，失败只告警不阻断主流程。

use std::path::Path;

use serde::{Deserialize, Serialize};

use crate::provider::{ProviderClient, ProviderError};

/// CLI 上报时默认声明的来源（provider 开启写鉴权时由令牌身份推导并忽略该值）。
pub const REPORTED_BY_CLI: &str = "cli";

// ═══════════════════════════════════════════════════════════════════════
// 请求/响应模型（对齐 provider 请求体形状）
// ═══════════════════════════════════════════════════════════════════════

/// 构建制品条目（只存元数据，不存二进制）。
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct ArtifactItem {
    pub name: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub kind: Option<String>,
    pub digest: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub location: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub size: Option<i64>,
}

/// `PUT .../artifact` 的请求体（也是 `--file` 接受的输入形状）。
#[derive(Debug, Clone, Default, Serialize, Deserialize, PartialEq, Eq)]
pub struct ArtifactReportBody {
    #[serde(default)]
    pub artifacts: Vec<ArtifactItem>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reported_by: Option<String>,
}

/// 用例判定规则（given / when / then）。
#[derive(Debug, Clone, Default, Serialize, Deserialize, PartialEq, Eq)]
pub struct UseCaseCriteria {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub given: Option<Vec<String>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub when: Option<Vec<String>>,
    #[serde(default)]
    pub then: Vec<String>,
}

/// 能力用例条目（`key` 为跨版本稳定能力标识）。
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct UseCaseItem {
    pub key: String,
    pub title: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub group: Option<String>,
    pub status: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub evidence: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub criteria: Option<UseCaseCriteria>,
}

/// `PUT .../use-case` 的请求体（能力清单快照）。
#[derive(Debug, Clone, Default, Serialize, Deserialize, PartialEq, Eq)]
pub struct UseCaseReportBody {
    #[serde(default)]
    pub cases: Vec<UseCaseItem>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reported_by: Option<String>,
}

/// 相关 scope 的版本对位。
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct ScopeVersionRef {
    pub scope: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub version: Option<String>,
}

/// `PUT .../revision` 的请求体。
#[derive(Debug, Clone, Default, Serialize, Deserialize, PartialEq, Eq)]
pub struct RevisionReportBody {
    #[serde(default)]
    pub notes: String,
    #[serde(default)]
    pub scopes: Vec<ScopeVersionRef>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reported_by: Option<String>,
}

/// 审计报告中的一条检查项。
#[derive(Debug, Clone, Default, Serialize, Deserialize, PartialEq, Eq)]
pub struct AuditItem {
    pub name: String,
    pub passed: bool,
    #[serde(default)]
    pub detail: String,
}

impl AuditItem {
    pub fn new(name: impl Into<String>, passed: bool, detail: impl Into<String>) -> Self {
        Self {
            name: name.into(),
            passed,
            detail: detail.into(),
        }
    }
}

/// `POST /audits` 的请求体。
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct AuditReportBody {
    pub repo: String,
    pub scope: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub version: Option<String>,
    pub kind: String,
    pub passed: bool,
    #[serde(default)]
    pub items: Vec<AuditItem>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reported_by: Option<String>,
}

// ═══════════════════════════════════════════════════════════════════════
// 路径与上报
// ═══════════════════════════════════════════════════════════════════════

/// provider 审计报告上报路径。
pub const AUDITS_PATH: &str = "/audits";

fn version_path(repo: &str, scope: &str, version: &str, resource: &str) -> String {
    format!(
        "/repos/{}/scopes/{}/versions/{}/{}",
        repo, scope, version, resource
    )
}

/// 构建制品登记路径。
pub fn artifact_path(repo: &str, scope: &str, version: &str) -> String {
    version_path(repo, scope, version, "artifact")
}

/// 用例能力快照登记路径。
pub fn use_case_path(repo: &str, scope: &str, version: &str) -> String {
    version_path(repo, scope, version, "use-case")
}

/// 代码修订登记路径。
pub fn revision_path(repo: &str, scope: &str, version: &str) -> String {
    version_path(repo, scope, version, "revision")
}

/// 上报构建制品（`PUT .../artifact`，整份 upsert）。
pub fn send_artifact(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
    items: &[ArtifactItem],
) -> Result<(), ProviderError> {
    let body = ArtifactReportBody {
        artifacts: items.to_vec(),
        reported_by: Some(REPORTED_BY_CLI.into()),
    };
    client
        .put(&artifact_path(repo, scope, version), &body)
        .map(|_| ())
}

/// 上报能力清单快照（`PUT .../use-case`，整份 upsert）。
pub fn send_use_case(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
    cases: &[UseCaseItem],
) -> Result<(), ProviderError> {
    let body = UseCaseReportBody {
        cases: cases.to_vec(),
        reported_by: Some(REPORTED_BY_CLI.into()),
    };
    client
        .put(&use_case_path(repo, scope, version), &body)
        .map(|_| ())
}

/// 上报代码修订登记（`PUT .../revision`，整份 upsert）。
pub fn send_revision(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
    notes: &str,
    scopes: &[ScopeVersionRef],
) -> Result<(), ProviderError> {
    let body = RevisionReportBody {
        notes: notes.to_string(),
        scopes: scopes.to_vec(),
        reported_by: Some(REPORTED_BY_CLI.into()),
    };
    client
        .put(&revision_path(repo, scope, version), &body)
        .map(|_| ())
}

/// 上报一条审计报告（`POST /audits`）。
pub fn send_audit(client: &ProviderClient, body: &AuditReportBody) -> Result<(), ProviderError> {
    client.post(AUDITS_PATH, body).map(|_| ())
}

// ═══════════════════════════════════════════════════════════════════════
// 版本与目标解析
// ═══════════════════════════════════════════════════════════════════════

/// 把用户输入或配置版本规范为 provider 版本号（带 `v` 前缀、不带 scope 前缀）。
///
/// ```
/// use qtcloud_devops_cli::stage::report::normalize_provider_version;
/// assert_eq!(normalize_provider_version("cli/v0.12.0-beta.4").as_deref(), Some("v0.12.0-beta.4"));
/// assert_eq!(normalize_provider_version("0.12.0").as_deref(), Some("v0.12.0"));
/// assert_eq!(normalize_provider_version("not-a-version"), None);
/// ```
pub fn normalize_provider_version(raw: &str) -> Option<String> {
    let part = raw.trim().split('/').next_back().unwrap_or("").trim();
    if part.is_empty() {
        return None;
    }
    let normalized = crate::contract::normalize_version(part);
    let with_v = format!("v{}", normalized);
    crate::contract::validate_version(&with_v).then_some(with_v)
}

/// 从目录清单文件的版本号推导 provider 版本号（如 `0.12.0-beta.4` → `v0.12.0-beta.4`）。
pub fn config_provider_version(dir: &Path) -> Option<String> {
    let versions = crate::source::config_file::read_config_versions(dir);
    versions
        .iter()
        .find_map(|(_, v)| v.clone())
        .and_then(|raw| normalize_provider_version(&raw))
}

/// 阶段上报目标（repo / scope / 版本）。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct StageTarget {
    pub repo: String,
    pub scope: String,
    pub version: String,
}

/// 解析阶段上报目标：repo 从参数 / git 远程 / 目录名推导；scope 从参数 / 版本前缀 /
/// 当前目录自动匹配；版本号可显式传入，省略时读该 scope 清单文件的配置版本。
pub fn resolve_stage_target(
    repo_arg: Option<&str>,
    scope_arg: Option<&str>,
    version_arg: Option<&str>,
    cwd: &Path,
    repo_path: &Path,
) -> Result<StageTarget, String> {
    let contract = crate::contract::load(repo_path);
    let (version_scope, version_part) = match version_arg.map(str::trim).filter(|s| !s.is_empty()) {
        Some(raw) => {
            let (s, v) = crate::plan::split_version(raw);
            (s.map(str::to_string), v.trim().to_string())
        }
        None => (None, String::new()),
    };
    if let (Some(arg), Some(from_version)) = (
        scope_arg.map(str::trim).filter(|s| !s.is_empty()),
        version_scope.as_deref(),
    ) {
        if arg != from_version {
            return Err(format!(
                "版本号中的 scope `{}` 与 --scope `{}` 冲突",
                from_version, arg
            ));
        }
    }
    let scope = match scope_arg.map(str::trim).filter(|s| !s.is_empty()) {
        Some(s) => s.to_string(),
        None => match version_scope {
            Some(s) => s,
            None => contract
                .find_scope_by_path(repo_path, cwd)
                .map(|s| s.name.clone())
                .ok_or_else(|| "无法判定当前目录所属 scope，请显式传入 --scope".to_string())?,
        },
    };
    let version = if !version_part.is_empty() {
        normalize_provider_version(&version_part).ok_or_else(|| {
            format!(
                "版本号格式错误: {}（应为 vX.Y.Z，可带预发布后缀）",
                version_part
            )
        })?
    } else {
        let scope_rec = contract
            .scopes
            .iter()
            .find(|s| s.name == scope)
            .ok_or_else(|| {
                format!(
                    "契约中未找到 scope `{}`，无法自动推断版本，请传入 -v",
                    scope
                )
            })?;
        let versions =
            crate::source::config_file::read_config_versions(&repo_path.join(&scope_rec.dir));
        let raw = versions
            .iter()
            .find_map(|(_, v)| v.clone())
            .ok_or_else(|| format!("scope `{}` 的清单文件未找到版本号，请传入 -v", scope))?;
        normalize_provider_version(&raw)
            .ok_or_else(|| format!("配置版本号格式错误: {}（应为 X.Y.Z，可带预发布后缀）", raw))?
    };
    Ok(StageTarget {
        repo: crate::plan::resolve_repo(repo_arg, repo_path),
        scope,
        version,
    })
}

/// 存在 qtcloud-auth 令牌时返回用于自动上报的 provider 客户端；否则 `None`。
///
/// 「有令牌时自动上报，失败仅告警」的入口：调用方只在返回 `Some` 时上报。
pub fn auto_report_client() -> Option<ProviderClient> {
    if crate::auth::resolve_token_silent().is_some() {
        Some(ProviderClient::from_env())
    } else {
        None
    }
}

/// 从文件或 stdin（`-`）读取 JSON 上报体。
pub fn load_report_file<T: serde::de::DeserializeOwned>(path: &str) -> Result<T, String> {
    let content = if path == "-" {
        let mut buf = String::new();
        std::io::Read::read_to_string(&mut std::io::stdin(), &mut buf)
            .map_err(|e| format!("读取 stdin 失败: {}", e))?;
        buf
    } else {
        std::fs::read_to_string(path).map_err(|e| format!("读取 {} 失败: {}", path, e))?
    };
    serde_json::from_str(&content).map_err(|e| format!("解析 {} 的 JSON 失败: {}", path, e))
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::provider::{HttpRequest, HttpResponse, RetryPolicy, Transport};
    use std::sync::{Arc, Mutex};
    use std::time::Duration;

    struct RecordingTransport {
        calls: Mutex<Vec<HttpRequest>>,
    }

    impl RecordingTransport {
        fn new() -> Arc<Self> {
            Arc::new(Self {
                calls: Mutex::new(Vec::new()),
            })
        }

        fn last(&self) -> HttpRequest {
            self.calls.lock().unwrap().last().cloned().unwrap()
        }
    }

    impl Transport for RecordingTransport {
        fn send(&self, req: &HttpRequest) -> Result<HttpResponse, String> {
            self.calls.lock().unwrap().push(req.clone());
            Ok(HttpResponse {
                status: 200,
                body: "{}".into(),
            })
        }
    }

    fn client() -> (ProviderClient, Arc<RecordingTransport>) {
        let t = RecordingTransport::new();
        let c = ProviderClient::with_transport(
            "http://provider.test",
            t.clone(),
            RetryPolicy {
                max_attempts: 1,
                delay: Duration::ZERO,
            },
            Duration::from_secs(1),
        );
        (c, t)
    }

    #[test]
    fn test_normalize_provider_version() {
        assert_eq!(
            normalize_provider_version("cli/v0.12.0-beta.4").as_deref(),
            Some("v0.12.0-beta.4")
        );
        assert_eq!(
            normalize_provider_version("0.12.0").as_deref(),
            Some("v0.12.0")
        );
        assert_eq!(
            normalize_provider_version("v0.1.0").as_deref(),
            Some("v0.1.0")
        );
        assert_eq!(normalize_provider_version("not-a-version"), None);
        assert_eq!(normalize_provider_version(""), None);
    }

    #[test]
    fn test_paths() {
        assert_eq!(
            artifact_path("qtcloud-devops", "cli", "v0.12.0"),
            "/repos/qtcloud-devops/scopes/cli/versions/v0.12.0/artifact"
        );
        assert_eq!(
            use_case_path("qtcloud-devops", "cli", "v0.12.0"),
            "/repos/qtcloud-devops/scopes/cli/versions/v0.12.0/use-case"
        );
        assert_eq!(
            revision_path("qtcloud-devops", "cli", "v0.12.0"),
            "/repos/qtcloud-devops/scopes/cli/versions/v0.12.0/revision"
        );
        assert_eq!(AUDITS_PATH, "/audits");
    }

    #[test]
    fn test_artifact_report_body_deserializes_provider_shape() {
        let json = r#"{
            "artifacts": [
                {"name": "cli-linux", "kind": "binary", "digest": "sha256:abc",
                 "location": "oss://x", "size": 42}
            ]
        }"#;
        let body: ArtifactReportBody = serde_json::from_str(json).unwrap();
        assert_eq!(body.artifacts.len(), 1);
        assert_eq!(body.artifacts[0].name, "cli-linux");
        assert_eq!(body.artifacts[0].size, Some(42));
        assert_eq!(body.reported_by, None);
    }

    #[test]
    fn test_use_case_report_body_deserializes_provider_shape() {
        let json = r#"{
            "cases": [
                {"key": "auth.login", "title": "登录", "group": "auth", "status": "passed",
                 "criteria": {"given": ["未登录"], "when": ["执行 auth login"], "then": ["写入凭据"]}}
            ]
        }"#;
        let body: UseCaseReportBody = serde_json::from_str(json).unwrap();
        assert_eq!(body.cases.len(), 1);
        assert_eq!(body.cases[0].key, "auth.login");
        assert_eq!(
            body.cases[0].criteria.as_ref().unwrap().then,
            vec!["写入凭据".to_string()]
        );
    }

    #[test]
    fn test_send_artifact_request_shape() {
        let (c, t) = client();
        let item = ArtifactItem {
            name: "cli".into(),
            kind: Some("binary".into()),
            digest: "sha256:abc".into(),
            location: None,
            size: None,
        };
        send_artifact(&c, "qtcloud-devops", "cli", "v0.12.0", &[item]).unwrap();
        let req = t.last();
        assert_eq!(req.method, "PUT");
        assert_eq!(
            req.url,
            "http://provider.test/repos/qtcloud-devops/scopes/cli/versions/v0.12.0/artifact"
        );
        let body: serde_json::Value = serde_json::from_str(req.body.as_deref().unwrap()).unwrap();
        assert_eq!(body["reported_by"], "cli");
        assert_eq!(body["artifacts"][0]["name"], "cli");
        assert!(body["artifacts"][0].get("location").is_none());
    }

    #[test]
    fn test_send_use_case_and_revision_and_audit() {
        let (c, t) = client();
        let case = UseCaseItem {
            key: "plan.show".into(),
            title: "查看规划".into(),
            group: Some("plan".into()),
            status: "passed".into(),
            evidence: None,
            criteria: None,
        };
        send_use_case(&c, "r", "s", "v1.0.0", &[case]).unwrap();
        assert_eq!(t.last().method, "PUT");
        assert!(t.last().url.ends_with("/versions/v1.0.0/use-case"));

        send_revision(
            &c,
            "r",
            "s",
            "v1.0.0",
            "stage done",
            &[ScopeVersionRef {
                scope: "provider".into(),
                version: Some("v0.1.0".into()),
            }],
        )
        .unwrap();
        assert_eq!(t.last().method, "PUT");
        assert!(t.last().url.ends_with("/versions/v1.0.0/revision"));
        let body: serde_json::Value =
            serde_json::from_str(t.last().body.as_deref().unwrap()).unwrap();
        assert_eq!(body["notes"], "stage done");
        assert_eq!(body["scopes"][0]["scope"], "provider");

        let audit = AuditReportBody {
            repo: "r".into(),
            scope: "s".into(),
            version: Some("v1.0.0".into()),
            kind: "build".into(),
            passed: true,
            items: vec![AuditItem::new("compiler", true, "ok")],
            reported_by: Some(REPORTED_BY_CLI.into()),
        };
        send_audit(&c, &audit).unwrap();
        assert_eq!(t.last().method, "POST");
        assert_eq!(t.last().url, "http://provider.test/audits");
    }

    #[test]
    fn test_resolve_stage_target_auto_scope_and_version() {
        let repo = tempfile::tempdir().unwrap();
        std::fs::create_dir_all(repo.path().join("src/cli")).unwrap();
        std::fs::write(
            repo.path().join("src/cli/Cargo.toml"),
            "[package]\nname = \"cli\"\nversion = \"0.12.0-beta.4\"\n",
        )
        .unwrap();
        let cwd = repo.path().join("src/cli");
        let t = resolve_stage_target(None, None, None, &cwd, repo.path()).unwrap();
        assert_eq!(t.scope, "cli");
        assert_eq!(t.version, "v0.12.0-beta.4");
        assert!(!t.repo.is_empty());
    }

    #[test]
    fn test_resolve_stage_target_explicit_and_conflict() {
        let repo = tempfile::tempdir().unwrap();
        std::fs::create_dir_all(repo.path().join("src/cli")).unwrap();
        std::fs::write(
            repo.path().join("src/cli/Cargo.toml"),
            "[package]\nname = \"cli\"\nversion = \"0.12.0\"\n",
        )
        .unwrap();
        let cwd = repo.path().join("src/cli");
        let t = resolve_stage_target(
            Some("qtcloud-devops"),
            Some("cli"),
            Some("cli/v0.12.0"),
            &cwd,
            repo.path(),
        )
        .unwrap();
        assert_eq!(t.repo, "qtcloud-devops");
        assert_eq!(t.scope, "cli");
        assert_eq!(t.version, "v0.12.0");
        let err = resolve_stage_target(
            None,
            Some("provider"),
            Some("cli/v0.12.0"),
            &cwd,
            repo.path(),
        )
        .unwrap_err();
        assert!(err.contains("冲突"));
    }
}
