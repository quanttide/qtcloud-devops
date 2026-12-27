use std::path::{Path, PathBuf};

use quanttide_devops::contract::{
    BuildTool, Language, Platform, Registry, Scope, Source, Stage, StageRelease,
};

use crate::provider::ProviderClient;

pub use quanttide_devops::contract::{Contract, ContractError};

/// 契约来源。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ContractSource {
    /// provider `GET /contract`（在线）。
    Provider,
    /// 本地缓存（provider 不可达或响应不可解析）。
    Cache,
    /// 按仓库结构自动推断（离线兜底）。
    AutoDetect,
}

/// 带来源信息的契约加载结果。
#[derive(Debug, Clone)]
pub struct LoadedContract {
    pub contract: Contract,
    pub source: ContractSource,
}

impl LoadedContract {
    fn auto_detect(repo_path: &Path) -> Self {
        Self {
            contract: Contract::auto_detect(repo_path),
            source: ContractSource::AutoDetect,
        }
    }
}

/// 加载契约。
///
/// 配置了 `QTCLOUD_DEVOPS_API_BASE_URL` 时优先请求 provider `GET /contract`，
/// 见 [`load_resolved`]；未配置时不访问网络，按仓库结构自动推断。
pub fn load(repo_path: &Path) -> Contract {
    load_resolved(repo_path).contract
}

/// 按以下顺序解析并加载契约：
/// 1. 配置了 `QTCLOUD_DEVOPS_API_BASE_URL` 时优先请求 provider `GET /contract`；
/// 2. 在线失败回退本地缓存（`$XDG_CACHE_HOME/qtcloud-devops/contract.json`）；
/// 3. 仍未取得契约则按仓库结构自动推断（`Contract::auto_detect`）。
pub fn load_resolved(repo_path: &Path) -> LoadedContract {
    match ProviderClient::from_env_if_configured() {
        Some(client) => load_with_client(&client, repo_path, cache_path().as_deref()),
        None => LoadedContract::auto_detect(repo_path),
    }
}

/// 用指定客户端加载契约（测试可注入假传输与缓存路径）。
pub fn load_with_client(
    client: &ProviderClient,
    repo_path: &Path,
    cache_file: Option<&Path>,
) -> LoadedContract {
    if let Ok(body) = client.get("contract") {
        if let Ok(contract) = parse_contract_json(&body) {
            if let Some(path) = cache_file {
                let _ = write_cache(path, &body);
            }
            return LoadedContract {
                contract,
                source: ContractSource::Provider,
            };
        }
    }
    if let Some(path) = cache_file {
        if let Ok(body) = std::fs::read_to_string(path) {
            if let Ok(contract) = parse_contract_json(&body) {
                return LoadedContract {
                    contract,
                    source: ContractSource::Cache,
                };
            }
        }
    }
    LoadedContract::auto_detect(repo_path)
}

/// 本地缓存路径：`QTCLOUD_DEVOPS_CACHE_DIR` → `XDG_CACHE_HOME` → `$HOME/.cache`。
pub fn cache_path() -> Option<PathBuf> {
    if let Some(dir) = env_nonempty("QTCLOUD_DEVOPS_CACHE_DIR") {
        return Some(PathBuf::from(dir).join("contract.json"));
    }
    if let Some(dir) = env_nonempty("XDG_CACHE_HOME") {
        return Some(PathBuf::from(dir).join("qtcloud-devops/contract.json"));
    }
    if let Some(home) = env_nonempty("HOME") {
        return Some(PathBuf::from(home).join(".cache/qtcloud-devops/contract.json"));
    }
    None
}

fn env_nonempty(key: &str) -> Option<String> {
    std::env::var(key)
        .ok()
        .map(|s| s.trim().to_string())
        .filter(|s| !s.is_empty())
}

fn write_cache(path: &Path, body: &str) -> std::io::Result<()> {
    if let Some(parent) = path.parent() {
        std::fs::create_dir_all(parent)?;
    }
    std::fs::write(path, body)
}

/// 解析 provider `GET /contract` 的 JSON 响应为 toolkit `Contract`。
///
/// provider 下发的 `scopes` 是数组（每项带 `name`），而 toolkit `Contract` 的
/// `Deserialize` 期望 YAML 映射；这里用中间结构承接数组，并按 toolkit 默认值补齐
/// provider 未下发的字段（provider 不补默认值）。
pub fn parse_contract_json(body: &str) -> Result<Contract, String> {
    #[derive(serde::Deserialize)]
    struct RemoteContract {
        #[serde(default)]
        stages: Stage,
        #[serde(default)]
        platform: Platform,
        #[serde(default)]
        sources: Source,
        #[serde(default)]
        scopes: Vec<RemoteScope>,
    }
    #[derive(serde::Deserialize)]
    struct RemoteScope {
        #[serde(default)]
        name: String,
        #[serde(default)]
        dir: String,
        #[serde(default)]
        language: Option<Language>,
        #[serde(default)]
        framework: String,
        #[serde(default)]
        build_tool: Option<BuildTool>,
        #[serde(default)]
        registry: Option<Registry>,
        #[serde(default)]
        release: Option<StageRelease>,
        #[serde(default)]
        test_threshold: Option<f64>,
        #[serde(default)]
        ci_workflow: Option<String>,
    }

    let remote: RemoteContract =
        serde_json::from_str(body).map_err(|e| format!("契约 JSON 解析失败: {}", e))?;
    let scopes = remote
        .scopes
        .into_iter()
        .map(|s| Scope {
            name: s.name,
            dir: s.dir,
            language: s.language.unwrap_or_default(),
            framework: s.framework,
            build_tool: s.build_tool.unwrap_or_default(),
            registry: s.registry.unwrap_or_default(),
            release: s.release.unwrap_or_default(),
            test_threshold: s.test_threshold,
            ci_workflow: s.ci_workflow,
        })
        .collect();
    Ok(Contract {
        stages: remote.stages,
        platform: remote.platform,
        sources: remote.sources,
        scopes,
    })
}

/// 显示当前契约的完整状态。
pub fn status(repo_path: &Path) {
    let mut stdout = std::io::stdout();
    status_to(&mut stdout, repo_path).ok();
}

/// 写入指定 writer 的版本（可测试）。
pub fn status_to(writer: &mut impl std::io::Write, repo_path: &Path) -> std::io::Result<()> {
    let loaded = load_resolved(repo_path);
    let c = &loaded.contract;
    let source = match loaded.source {
        ContractSource::Provider => "provider GET /contract（在线）",
        ContractSource::Cache => "本地缓存（provider 不可达）",
        ContractSource::AutoDetect => {
            if c.scopes.is_empty() {
                "默认配置（未识别到 scope）"
            } else {
                "按仓库结构自动推断"
            }
        }
    };

    let mut o = format!("契约状态\n{}\n  来源:      {}\n\n", "-".repeat(40), source,);
    o.push_str(&format!(
        "  Stages:\n    build:    {}\n    test:     {}（阈值 {}%）\n    release:  {}（pre_publish: {:?}）\n\n",
        c.stages.build.command.as_deref().unwrap_or("—"),
        c.stages.test.command.as_deref().unwrap_or("—"),
        c.stages.test.threshold,
        c.stages.release.changelog,
        c.stages.release.pre_publish,
    ));
    o.push_str(&format!(
        "  Platform:\n    source_control:   {:?}\n    pipeline:         {:?}\n    artifact_registry: {}\n\n",
        c.platform.source_control, c.platform.pipeline, c.platform.artifact_registry,
    ));
    o.push_str(&format!(
        "  Sources:\n    version:  {:?} {:?}\n\n",
        c.sources.version.source_type, c.sources.version.path,
    ));
    if c.scopes.is_empty() {
        o.push_str("  Scopes:  0 个\n    未定义 scope\n");
    } else {
        o.push_str(&format!("  Scopes:  {} 个\n", c.scopes.len()));
        for s in &c.scopes {
            o.push_str(&format!(
                "    {:<12} dir: {:<24} {} / {}\n",
                s.name,
                s.dir,
                s.language.as_str(),
                s.build_tool.as_str()
            ));
        }
    }
    let langs = crate::contract::detect_languages(repo_path);
    if !langs.is_empty() {
        o.push_str(&format!(
            "\n  语言:      {}\n",
            langs
                .iter()
                .map(|l| l.as_str())
                .collect::<Vec<_>>()
                .join(", ")
        ));
    }
    write!(writer, "{}", o)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::provider::{HttpRequest, HttpResponse, RetryPolicy, Transport};
    use std::sync::Arc;
    use std::time::Duration;

    const SAMPLE_JSON: &str = r#"{
        "stages": {
            "build": {"command": "cargo build --release"},
            "test": {"command": "cargo test", "threshold": 70},
            "release": {"changelog": "CHANGELOG.md"}
        },
        "platform": {
            "source_control": "github",
            "pipeline": "github_actions",
            "artifact_registry": "github_releases"
        },
        "sources": {"version": {}},
        "scopes": [
            {"name": "root", "dir": ".", "language": "python", "build_tool": "uv", "ci_workflow": "deploy-docs"},
            {"name": "cli", "dir": "src/cli", "language": "rust", "framework": "clap", "build_tool": "cargo", "registry": "crates", "test_threshold": 90, "ci_workflow": "release-cli"}
        ]
    }"#;

    struct StaticTransport {
        result: Result<String, String>,
    }

    impl Transport for StaticTransport {
        fn send(&self, _req: &HttpRequest) -> Result<HttpResponse, String> {
            match &self.result {
                Ok(body) => Ok(HttpResponse {
                    status: 200,
                    body: body.clone(),
                }),
                Err(message) => Err(message.clone()),
            }
        }
    }

    fn client_with(result: Result<String, String>) -> ProviderClient {
        ProviderClient::with_transport(
            "http://provider.test",
            Arc::new(StaticTransport { result }),
            RetryPolicy {
                max_attempts: 1,
                delay: Duration::ZERO,
            },
            Duration::from_secs(1),
        )
    }

    fn tmpdir() -> tempfile::TempDir {
        tempfile::tempdir().unwrap()
    }

    #[test]
    fn test_load_default_contract() {
        let d = tmpdir();
        let c = load(d.path());
        assert!(c.scopes.is_empty());
    }

    #[test]
    fn test_status_to_empty_dir() {
        let d = tmpdir();
        let mut buf = Vec::new();
        status_to(&mut buf, d.path()).unwrap();
        let output = String::from_utf8_lossy(&buf);
        assert!(output.contains("默认配置"));
        assert!(output.contains("Scopes:"));
    }

    #[test]
    fn test_status_to_with_auto_detect_scope() {
        let d = tmpdir();
        std::fs::create_dir_all(d.path().join("src/cli")).unwrap();
        std::fs::write(
            d.path().join("src/cli/Cargo.toml"),
            "[package]\nname = \"cli\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        let mut buf = Vec::new();
        status_to(&mut buf, d.path()).unwrap();
        let output = String::from_utf8_lossy(&buf);
        assert!(output.contains("自动推断"));
        assert!(output.contains("cli"));
    }

    #[test]
    fn test_parse_contract_json_maps_provider_shape() {
        let c = parse_contract_json(SAMPLE_JSON).unwrap();
        assert_eq!(c.stages.test.threshold, 70.0);
        assert_eq!(
            c.stages.build.command.as_deref(),
            Some("cargo build --release")
        );
        assert_eq!(
            c.platform.artifact_registry,
            quanttide_devops::contract::Registry::GitHubReleases
        );
        assert_eq!(
            c.sources.version.source_type,
            quanttide_devops::contract::SourceType::Auto
        );
        assert_eq!(c.scopes.len(), 2);
        // root scope 未下发 registry / release / test_threshold：按 toolkit 默认值补齐
        assert_eq!(c.scopes[0].name, "root");
        assert_eq!(
            c.scopes[0].registry,
            quanttide_devops::contract::Registry::None
        );
        assert_eq!(c.scopes[0].release.changelog, "CHANGELOG.md");
        assert_eq!(c.scopes[0].test_threshold, None);
        // cli scope 对齐字段
        let cli = &c.scopes[1];
        assert_eq!(cli.name, "cli");
        assert_eq!(cli.language, Language::Rust);
        assert_eq!(cli.build_tool, BuildTool::Cargo);
        assert_eq!(cli.registry, Registry::Crates);
        assert_eq!(cli.test_threshold, Some(90.0));
        assert_eq!(cli.ci_workflow.as_deref(), Some("release-cli"));
    }

    #[test]
    fn test_parse_contract_json_invalid() {
        assert!(parse_contract_json("not-json").is_err());
        assert!(parse_contract_json("{\"scopes\": {}}").is_err());
    }

    #[test]
    fn test_load_with_client_provider_and_cache_written() {
        let d = tmpdir();
        let cache = d.path().join("cache/contract.json");
        let client = client_with(Ok(SAMPLE_JSON.to_string()));
        let loaded = load_with_client(&client, d.path(), Some(&cache));
        assert_eq!(loaded.source, ContractSource::Provider);
        assert_eq!(loaded.contract.scopes.len(), 2);
        assert!(cache.exists(), "在线成功后应写入本地缓存");
    }

    #[test]
    fn test_load_with_client_falls_back_to_cache() {
        let d = tmpdir();
        let cache = d.path().join("contract.json");
        std::fs::write(&cache, SAMPLE_JSON).unwrap();
        let client = client_with(Err("unreachable".into()));
        let loaded = load_with_client(&client, d.path(), Some(&cache));
        assert_eq!(loaded.source, ContractSource::Cache);
        assert_eq!(loaded.contract.scopes[1].name, "cli");
    }

    #[test]
    fn test_load_with_client_falls_back_to_auto_detect() {
        let d = tmpdir();
        let cache = d.path().join("missing.json");
        let client = client_with(Err("unreachable".into()));
        let loaded = load_with_client(&client, d.path(), Some(&cache));
        assert_eq!(loaded.source, ContractSource::AutoDetect);
        assert!(loaded.contract.scopes.is_empty());
    }
}
