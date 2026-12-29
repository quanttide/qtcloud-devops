//! provider 发布事实源（release / ledger / release-audits）的客户端封装与数据模型。
//!
//! 对应 provider 端点：
//! - `POST /releases`：登记发布记录（`staged`）
//! - `GET /repos/{repo}/scopes/{scope}/versions/{version}/ledger`：版本账本与 `readiness`
//! - `GET /release-audits?repo=&scope=`：发布合规审计云视图

use serde::{Deserialize, Serialize};

use crate::provider::{ProviderClient, ProviderError};

/// 创建发布记录时使用的初始状态。
pub(crate) const RELEASE_STATUS_STAGED: &str = "staged";

/// 账本发布就绪判定（与 provider `POST /releases/{id}/publish` 同源）。
#[derive(Debug, Clone, Default, Deserialize, PartialEq, Eq)]
pub struct Readiness {
    #[serde(default)]
    pub ready: bool,
    #[serde(default)]
    pub missing: Vec<String>,
}

/// 账本中的 plan 条目子集。
#[derive(Debug, Clone, Default, Deserialize)]
pub struct LedgerPlanItem {
    #[serde(default)]
    pub title: String,
    #[serde(default)]
    pub category: String,
    #[serde(default)]
    pub done: bool,
}

/// plan 进度。
#[derive(Debug, Clone, Default, Deserialize)]
pub struct PlanProgress {
    #[serde(default)]
    pub done: u32,
    #[serde(default)]
    pub total: u32,
}

/// 账本中的 plan 子集。
#[derive(Debug, Clone, Default, Deserialize)]
pub struct LedgerPlan {
    #[serde(default)]
    pub items: Vec<LedgerPlanItem>,
    #[serde(default)]
    pub progress: Option<PlanProgress>,
}

/// 账本中的 revision 子集。
#[derive(Debug, Clone, Default, Deserialize)]
pub struct LedgerRevision {
    #[serde(default)]
    pub notes: String,
}

/// 发布记录（release）。
#[allow(dead_code)]
#[derive(Debug, Clone, Default, Deserialize)]
pub struct ReleaseRecord {
    #[serde(default)]
    pub id: String,
    #[serde(default)]
    pub repo: String,
    #[serde(default)]
    pub scope: String,
    #[serde(default)]
    pub version: String,
    #[serde(default)]
    pub prerelease: bool,
    #[serde(default)]
    pub status: String,
    #[serde(default)]
    pub notes: String,
    #[serde(default)]
    pub reported_by: String,
}

/// 版本账本响应（五个实体 + readiness）。
#[allow(dead_code)]
#[derive(Debug, Clone, Deserialize)]
pub struct Ledger {
    #[serde(default)]
    pub repo: String,
    #[serde(default)]
    pub scope: String,
    #[serde(default)]
    pub version: String,
    #[serde(default)]
    pub prerelease: bool,
    #[serde(default)]
    pub plan: Option<LedgerPlan>,
    #[serde(default)]
    pub revision: Option<LedgerRevision>,
    #[serde(default)]
    pub artifact: Option<serde_json::Value>,
    #[serde(default)]
    pub use_case: Option<serde_json::Value>,
    #[serde(default)]
    pub release: Option<ReleaseRecord>,
    #[serde(default)]
    pub readiness: Readiness,
}

/// 发布合规审计中的单项检查。
#[derive(Debug, Clone, Default, Deserialize)]
pub struct AuditCheck {
    #[serde(default)]
    pub name: String,
    #[serde(default)]
    pub passed: bool,
    #[serde(default)]
    pub detail: String,
}

/// 一条发布记录对应的发布合规审计视图（`GET /release-audits`）。
#[allow(dead_code)]
#[derive(Debug, Clone, Default, Deserialize)]
pub struct ReleaseAudit {
    #[serde(default)]
    pub repo: String,
    #[serde(default)]
    pub scope: String,
    #[serde(default)]
    pub version: String,
    #[serde(default)]
    pub prerelease: bool,
    #[serde(default)]
    pub release_status: String,
    #[serde(default)]
    pub checks: Vec<AuditCheck>,
    #[serde(default)]
    pub passed: bool,
}

/// `POST /releases` 请求体。
#[derive(Debug, Clone, Serialize)]
pub(crate) struct ReleaseCreateBody<'a> {
    pub repo: &'a str,
    pub scope: &'a str,
    pub version: &'a str,
    pub notes: &'a str,
    pub status: &'a str,
    pub reported_by: &'a str,
}

/// 版本账本路径（`version` 为 registry 版本号，不带 scope 前缀，如 `v0.14.0`）。
pub(crate) fn ledger_path(repo: &str, scope: &str, version: &str) -> String {
    format!(
        "/repos/{}/scopes/{}/versions/{}/ledger",
        repo, scope, version
    )
}

/// 发布合规审计路径。
pub(crate) fn release_audits_path(repo: &str, scope: Option<&str>) -> String {
    match scope.map(str::trim).filter(|s| !s.is_empty()) {
        Some(s) => format!("/release-audits?repo={}&scope={}", repo, s),
        None => format!("/release-audits?repo={}", repo),
    }
}

/// 读取版本账本。
pub(crate) fn fetch_ledger(
    client: &ProviderClient,
    repo: &str,
    scope: &str,
    version: &str,
) -> Result<Ledger, ProviderError> {
    client.get_json(&ledger_path(repo, scope, version))
}

/// 读取发布合规审计云视图。
pub(crate) fn fetch_release_audits(
    client: &ProviderClient,
    repo: &str,
    scope: Option<&str>,
) -> Result<Vec<ReleaseAudit>, ProviderError> {
    client.get_json(&release_audits_path(repo, scope))
}

/// 登记一条发布记录（默认 `staged`）。
pub(crate) fn create_release(
    client: &ProviderClient,
    body: &ReleaseCreateBody<'_>,
) -> Result<ReleaseRecord, ProviderError> {
    client.post_json("/releases", body)
}

/// 从账本派生 CHANGELOG 版本段正文：
/// 优先 revision 账本的 `notes`，缺失时按 plan 条目的 `category` 分组生成。
pub(crate) fn notes_from_ledger(ledger: &Ledger) -> Option<String> {
    if let Some(revision) = &ledger.revision {
        let notes = revision.notes.trim();
        if !notes.is_empty() {
            return Some(notes.to_string());
        }
    }
    ledger
        .plan
        .as_ref()
        .and_then(|plan| notes_from_plan_items(&plan.items))
}

/// 按 category 将 plan 条目分组为 CHANGELOG 正文（`### Added` / `### Changed` / ...）。
pub(crate) fn notes_from_plan_items(items: &[LedgerPlanItem]) -> Option<String> {
    const ORDER: &[(&str, &str)] = &[
        ("added", "Added"),
        ("changed", "Changed"),
        ("fixed", "Fixed"),
        ("removed", "Removed"),
        ("deprecated", "Deprecated"),
        ("security", "Security"),
    ];

    let mut out = String::new();
    for (key, title) in ORDER {
        let lines: Vec<&str> = items
            .iter()
            .filter(|it| it.category.trim().eq_ignore_ascii_case(key))
            .filter_map(|it| {
                let title = it.title.trim();
                (!title.is_empty()).then_some(title)
            })
            .collect();
        if lines.is_empty() {
            continue;
        }
        out.push_str(&format!("### {}\n", title));
        for line in lines {
            out.push_str(&format!("- {}\n", line));
        }
        out.push('\n');
    }

    let others: Vec<&str> = items
        .iter()
        .filter(|it| {
            let category = it.category.trim().to_ascii_lowercase();
            !ORDER.iter().any(|(key, _)| *key == category)
        })
        .filter_map(|it| {
            let title = it.title.trim();
            (!title.is_empty()).then_some(title)
        })
        .collect();
    if !others.is_empty() {
        out.push_str("### Uncategorized\n");
        for line in others {
            out.push_str(&format!("- {}\n", line));
        }
    }

    let trimmed = out.trim_end().to_string();
    if trimmed.is_empty() {
        None
    } else {
        Some(trimmed)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_paths() {
        assert_eq!(
            ledger_path("qtcloud-devops", "cli", "v0.12.0-beta.5"),
            "/repos/qtcloud-devops/scopes/cli/versions/v0.12.0-beta.5/ledger"
        );
        assert_eq!(
            release_audits_path("qtcloud-devops", Some("cli")),
            "/release-audits?repo=qtcloud-devops&scope=cli"
        );
        assert_eq!(
            release_audits_path("qtcloud-devops", None),
            "/release-audits?repo=qtcloud-devops"
        );
    }

    #[test]
    fn test_parse_ledger() {
        let body = r#"{
            "repo":"qtcloud-devops","scope":"cli","version":"v0.12.0-beta.5","prerelease":true,
            "plan":{"items":[{"title":"item","category":"added","done":true}],"progress":{"done":1,"total":1}},
            "revision":null,"artifact":{"id":"a"},"use_case":null,"release":{"status":"staged","version":"cli/v0.12.0-beta.5"},
            "readiness":{"ready":false,"missing":["revision"]}
        }"#;
        let ledger: Ledger = serde_json::from_str(body).unwrap();
        assert_eq!(ledger.scope, "cli");
        assert!(ledger.plan.is_some());
        assert!(ledger.revision.is_none());
        assert!(ledger.artifact.is_some());
        assert!(ledger.use_case.is_none());
        assert_eq!(ledger.release.unwrap().status, "staged");
        assert!(!ledger.readiness.ready);
        assert_eq!(ledger.readiness.missing, vec!["revision"]);
    }

    #[test]
    fn test_parse_release_audit() {
        let body = r#"[{
            "repo":"qtcloud-devops","scope":"cli","version":"cli/v0.14.0","prerelease":false,
            "release_status":"published",
            "checks":[{"name":"plan","passed":true,"detail":"plan 已完成"}],
            "passed":true
        }]"#;
        let audits: Vec<ReleaseAudit> = serde_json::from_str(body).unwrap();
        assert_eq!(audits.len(), 1);
        assert_eq!(audits[0].release_status, "published");
        assert_eq!(audits[0].checks[0].name, "plan");
    }

    #[test]
    fn test_notes_prefer_revision_notes() {
        let ledger = Ledger {
            repo: "r".into(),
            scope: "s".into(),
            version: "v1.0.0".into(),
            prerelease: false,
            plan: Some(LedgerPlan {
                items: vec![LedgerPlanItem {
                    title: "ignored".into(),
                    category: "added".into(),
                    done: true,
                }],
                progress: None,
            }),
            revision: Some(LedgerRevision {
                notes: "### Fixed\n- from revision".into(),
            }),
            artifact: None,
            use_case: None,
            release: None,
            readiness: Readiness::default(),
        };
        assert_eq!(
            notes_from_ledger(&ledger).as_deref(),
            Some("### Fixed\n- from revision")
        );
    }

    #[test]
    fn test_notes_grouped_by_category_when_revision_missing() {
        let items = vec![
            LedgerPlanItem {
                title: "新功能".into(),
                category: "added".into(),
                done: true,
            },
            LedgerPlanItem {
                title: "修缺陷".into(),
                category: "fixed".into(),
                done: true,
            },
            LedgerPlanItem {
                title: "无分类".into(),
                category: "".into(),
                done: true,
            },
            LedgerPlanItem {
                title: "重复修复".into(),
                category: "fixed".into(),
                done: true,
            },
            LedgerPlanItem {
                title: "  ".into(),
                category: "added".into(),
                done: true,
            },
        ];
        let notes = notes_from_plan_items(&items).unwrap();
        assert!(notes.contains("### Added\n- 新功能"));
        assert!(notes.contains("### Fixed\n- 修缺陷\n- 重复修复"));
        assert!(notes.contains("### Uncategorized\n- 无分类"));
        assert!(notes.find("### Added").unwrap() < notes.find("### Fixed").unwrap());
    }

    #[test]
    fn test_notes_from_empty_plan_is_none() {
        assert!(notes_from_plan_items(&[]).is_none());
        assert!(notes_from_plan_items(&[LedgerPlanItem {
            title: "".into(),
            category: "added".into(),
            done: false
        }])
        .is_none());
    }

    struct ScriptedTransport {
        requests: std::sync::Mutex<Vec<crate::provider::HttpRequest>>,
        responses: std::sync::Mutex<std::collections::VecDeque<(u16, String)>>,
    }

    impl crate::provider::Transport for ScriptedTransport {
        fn send(
            &self,
            req: &crate::provider::HttpRequest,
        ) -> Result<crate::provider::HttpResponse, String> {
            self.requests.lock().unwrap().push(req.clone());
            let (status, body) = self
                .responses
                .lock()
                .unwrap()
                .pop_front()
                .expect("脚本未提供更多响应");
            Ok(crate::provider::HttpResponse { status, body })
        }
    }

    fn scripted_client(
        responses: Vec<(u16, String)>,
    ) -> (ProviderClient, std::sync::Arc<ScriptedTransport>) {
        let transport = std::sync::Arc::new(ScriptedTransport {
            requests: std::sync::Mutex::new(Vec::new()),
            responses: std::sync::Mutex::new(responses.into()),
        });
        let client = ProviderClient::with_transport(
            "http://provider.test",
            transport.clone(),
            crate::provider::RetryPolicy {
                max_attempts: 1,
                delay: std::time::Duration::ZERO,
            },
            std::time::Duration::from_secs(1),
        );
        (client, transport)
    }

    #[test]
    fn test_fetch_ledger_gets_ledger_endpoint_and_parses() {
        let (c, t) = scripted_client(vec![(
            200,
            r#"{"repo":"r","scope":"cli","version":"v1.0.0","readiness":{"ready":true,"missing":[]}}"#
                .to_string(),
        )]);
        let ledger = fetch_ledger(&c, "r", "cli", "v1.0.0").unwrap();
        assert!(ledger.readiness.ready);
        let reqs = t.requests.lock().unwrap();
        assert_eq!(reqs.len(), 1);
        assert_eq!(reqs[0].method, "GET");
        assert_eq!(
            reqs[0].url,
            "http://provider.test/repos/r/scopes/cli/versions/v1.0.0/ledger"
        );
    }

    #[test]
    fn test_fetch_release_audits_gets_endpoint_and_parses() {
        let (c, t) = scripted_client(vec![(
            200,
            r#"[{"repo":"r","scope":"cli","version":"cli/v1.0.0","release_status":"published","checks":[],"passed":true}]"#
                .to_string(),
        )]);
        let audits = fetch_release_audits(&c, "r", Some("cli")).unwrap();
        assert_eq!(audits.len(), 1);
        assert_eq!(audits[0].release_status, "published");
        let reqs = t.requests.lock().unwrap();
        assert_eq!(reqs[0].method, "GET");
        assert_eq!(
            reqs[0].url,
            "http://provider.test/release-audits?repo=r&scope=cli"
        );
    }

    #[test]
    fn test_create_release_posts_to_releases_endpoint() {
        let (c, t) = scripted_client(vec![(
            201,
            r#"{"id":"r1","repo":"r","scope":"cli","version":"cli/v1.0.0","status":"staged"}"#
                .to_string(),
        )]);
        let body = ReleaseCreateBody {
            repo: "r",
            scope: "cli",
            version: "cli/v1.0.0",
            notes: "notes",
            status: RELEASE_STATUS_STAGED,
            reported_by: "cli",
        };
        let rec = create_release(&c, &body).unwrap();
        assert_eq!(rec.status, "staged");
        let reqs = t.requests.lock().unwrap();
        assert_eq!(reqs.len(), 1);
        assert_eq!(reqs[0].method, "POST");
        assert_eq!(reqs[0].url, "http://provider.test/releases");
        let sent: serde_json::Value =
            serde_json::from_str(reqs[0].body.as_deref().unwrap()).unwrap();
        assert_eq!(sent["repo"], "r");
        assert_eq!(sent["scope"], "cli");
        assert_eq!(sent["version"], "cli/v1.0.0");
        assert_eq!(sent["status"], "staged");
        assert_eq!(sent["reported_by"], "cli");
    }
}
