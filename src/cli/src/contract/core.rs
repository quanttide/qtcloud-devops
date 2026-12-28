//! 契约核心：契约模型（`Contract`）与加载路径。
//!
//! 上半部分为契约模型（内化自 quanttide-devops toolkit）：`Contract` / `Stage` /
//! `Platform` / `Source` / `Scope` 与默认值、scope 覆盖、scope 查找与语言解析；
//! 下半部分「CLI 契约加载」提供 provider `GET /contract` → 本地缓存 → 仓库结构
//! 自动推断的加载入口（`load` / `load_resolved`）与 `status` 输出。

use super::{platform::*, scope::*, source::*, stage::*};
use serde::{Deserialize, Serialize};
use std::path::Path;

// ── Contract ──────────────────────────────────────────────────────────

/// 完整契约（provider 下发的 `/contract` JSON 与 `contract.yaml` 同构）。
///
/// 按四维架构组织：Stage（时序）、Platform（载体）、Source（事实源）、Scope（边界）。
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub struct Contract {
    #[serde(default)]
    pub stages: Stage,
    #[serde(default)]
    pub platform: Platform,
    #[serde(default)]
    pub sources: Source,
    #[serde(default, deserialize_with = "deserialize_scopes")]
    pub scopes: Vec<Scope>,
}

// ── 便捷访问器 ────────────────────────────────────────────────────────

impl Contract {
    /// 获取 scope 的发布配置（scope 级字段浅覆盖全局）。
    ///
    /// 每个字段独立取值：scope 有自定义值用 scope 的，否则用全局，不做深度合并
    /// （如 scope 只覆盖 `changelog` 时 `pre_publish` / `trigger` 仍走全局）。
    pub fn scope_release(&self, scope: &Scope) -> StageRelease {
        let global = &self.stages.release;
        let local = &scope.release;
        let changelog = if local.changelog != "CHANGELOG.md" {
            local.changelog.clone()
        } else {
            global.changelog.clone()
        };
        let pre_publish = if !local.pre_publish.is_empty() {
            local.pre_publish.clone()
        } else {
            global.pre_publish.clone()
        };
        let trigger = if local.trigger.is_some() {
            local.trigger.clone()
        } else {
            global.trigger.clone()
        };
        StageRelease {
            changelog,
            pre_publish,
            trigger,
        }
    }

    /// 全局发布阶段触发状态（缺省 `published`）。
    pub fn release_trigger_status(&self) -> TriggerStatus {
        self.stages.release.trigger_status()
    }

    /// scope 的发布阶段触发状态：scope 级 `release.trigger` 浅覆盖全局。
    pub fn scope_release_trigger(&self, scope: &Scope) -> TriggerStatus {
        self.scope_release(scope).trigger_status()
    }

    /// 获取 scope 的测试阈值。
    pub fn scope_test_threshold(&self, scope: &Scope) -> f64 {
        scope.test_threshold.unwrap_or(self.stages.test.threshold)
    }

    /// 根据路径查找匹配的 scope（最长前缀匹配）。
    ///
    /// `repo_path` 是仓库根目录，`subpath` 可以是绝对路径或相对路径。
    /// 若 `subpath` 是绝对路径，会自动剥离 `repo_path` 前缀。
    ///
    /// 例如当前在 `src/cli/sub` 时，`cli` scope（dir: `src/cli`）
    /// 比 root scope（dir: `.`）优先级高。
    pub fn find_scope_by_path(&self, repo_path: &Path, subpath: &Path) -> Option<&Scope> {
        let relative = subpath.strip_prefix(repo_path).unwrap_or(subpath);
        let relative_str = relative.to_string_lossy();
        self.scopes
            .iter()
            .filter(|s| relative_str.starts_with(&s.dir) || s.dir == ".")
            .max_by_key(|s| s.dir.len())
    }

    /// 语言探测：scope 声明了具体语言则返回，否则按目录文件推测。
    pub fn resolve_language(&self, scope: &Scope, scope_dir: &Path) -> Language {
        match &scope.language {
            Language::Unknown(_) => crate::source::config_file::detect_languages(scope_dir)
                .into_iter()
                .next()
                .unwrap_or(Language::Unknown("无法识别".into())),
            lang => lang.clone(),
        }
    }

    /// 验算契约：检查 scope 配置是否合法。
    ///
    /// 返回所有问题的描述列表，空表示合法。
    ///
    /// ```
    /// use std::path::Path;
    /// use qtcloud_devops_cli::contract::Contract;
    ///
    /// let c = Contract::default();
    /// let errors = c.validate(Path::new("/tmp/nonexistent"));
    /// assert!(errors.is_empty()); // 空契约→无 scope 可检查
    /// ```
    pub fn validate(&self, repo_path: &Path) -> Vec<String> {
        let mut errors = Vec::new();
        for scope in &self.scopes {
            let dir = repo_path.join(&scope.dir);
            if !dir.exists() {
                errors.push(format!("scope '{}' 目录不存在: {}", scope.name, scope.dir));
            }
        }
        errors
    }

    /// 根据目录下的配置文件自动推测仓库结构，生成契约。
    ///
    /// 扫描 `src/`、`packages/`、`apps/` 下的子目录，检测每个子目录的编程语言并创建 scope。
    /// 如果根目录也存在已知配置文件，添加一个 `(root)` scope。
    ///
    /// ```
    /// use std::path::Path;
    /// use qtcloud_devops_cli::contract::Contract;
    ///
    /// let c = Contract::auto_detect(Path::new("/tmp/nonexistent"));
    /// assert!(c.scopes.is_empty());
    /// ```
    pub fn auto_detect(repo_path: &Path) -> Self {
        let root_langs = crate::source::config_file::detect_languages(repo_path);

        let mut scopes: Vec<Scope> = Vec::new();
        for base in &["src", "packages", "apps"] {
            let base_dir = repo_path.join(base);
            if !base_dir.is_dir() {
                continue;
            }
            if let Ok(entries) = std::fs::read_dir(&base_dir) {
                for entry in entries.flatten() {
                    let sub = entry.path();
                    if !sub.is_dir() {
                        continue;
                    }
                    let name = match sub.file_name() {
                        Some(n) => n.to_string_lossy().to_string(),
                        None => continue,
                    };
                    let sub_langs = crate::source::config_file::detect_languages(&sub);
                    if sub_langs.is_empty() {
                        continue;
                    }
                    // 子目录通常只有一种语言，取第一个
                    let sub_lang = sub_langs.into_iter().next().unwrap();
                    scopes.push(Scope {
                        name,
                        dir: format!("{}/{}", base, sub.file_name().unwrap().to_string_lossy()),
                        language: sub_lang.clone(),
                        build_tool: sub_lang.default_build_tool(),
                        framework: String::new(),
                        registry: sub_lang.default_registry(),
                        release: StageRelease::default(),
                        test_threshold: None,
                        ci_workflow: None,
                    });
                }
            }
        }

        if let Some(root_lang) = root_langs.into_iter().next() {
            scopes.insert(
                0,
                Scope {
                    name: "(root)".into(),
                    dir: ".".into(),
                    language: root_lang.clone(),
                    build_tool: root_lang.default_build_tool(),
                    framework: String::new(),
                    registry: root_lang.default_registry(),
                    release: StageRelease::default(),
                    test_threshold: None,
                    ci_workflow: None,
                },
            );
        }

        Self {
            stages: Stage {
                build: StageBuild {
                    command: Some("cargo build".into()),
                },
                test: StageTest {
                    command: Some("cargo test".into()),
                    ..StageTest::default()
                },
                release: StageRelease::default(),
            },
            scopes,
            ..Self::default()
        }
    }
}

// ═══════════════════════════════════════════════════════════════════════
// 测试
// ═══════════════════════════════════════════════════════════════════════
// ═══════════════════════════════════════════════════════════════════════

#[cfg(test)]
mod tests {
    use super::*;
    use serde_yaml;

    fn parse_yaml(s: &str) -> Contract {
        serde_yaml::from_str(s).expect("YAML 应能解析")
    }

    // ── 完整契约 ──────────────────────────────────────────────────

    #[test]
    fn test_full_contract() {
        let yaml = r#"
stages:
  build:
    command: cargo build
  test:
    command: cargo test
    threshold: 80.0
  release:
    changelog: CHANGELOG.md
    pre_publish:
      - cargo publish

platform:
  source_control: github
  pipeline: github_actions
  artifact_registry: crates

sources:
  version:
    type: cargo

scopes:
  cli:
    dir: src/cli
    language: rust
    build_tool: cargo
    registry: crates
    test_threshold: 90.0
  web:
    dir: src/web
    language: typescript
    build_tool: npm
"#;
        let c: Contract = parse_yaml(yaml);
        assert_eq!(c.stages.build.command.as_deref(), Some("cargo build"));
        assert_eq!(c.stages.test.threshold, 80.0);
        assert_eq!(c.stages.test.command.as_deref(), Some("cargo test"));
        assert_eq!(c.stages.release.changelog, "CHANGELOG.md");
        assert_eq!(
            c.stages.release.pre_publish,
            vec!["cargo publish".to_string()]
        );
        assert_eq!(c.stages.release.trigger_status(), TriggerStatus::Published);

        assert_eq!(c.platform.source_control, SourceControl::Github);
        assert_eq!(c.platform.pipeline, Pipeline::GithubActions);
        assert_eq!(c.platform.artifact_registry, Registry::Crates);

        assert_eq!(c.sources.version.source_type, SourceType::Cargo);
        assert_eq!(
            c.sources.release.source_type,
            crate::contract::ReleaseSourceType::Tag
        );

        assert_eq!(c.scopes.len(), 2);

        let cli = &c.scopes[0];
        assert_eq!(cli.name, "cli");
        assert_eq!(cli.dir, "src/cli");
        assert_eq!(cli.language, Language::Rust);
        assert_eq!(cli.build_tool, BuildTool::Cargo);
        assert_eq!(cli.registry, Registry::Crates);
        assert_eq!(cli.test_threshold, Some(90.0));

        let web = &c.scopes[1];
        assert_eq!(web.name, "web");
        assert_eq!(web.language, Language::TypeScript);
        assert_eq!(web.build_tool, BuildTool::Npm);
    }

    // ── 最小契约（全默认值） ──────────────────────────────────────

    #[test]
    fn test_empty_contract() {
        let yaml = r#"
stages:
scopes:
"#;
        let c: Contract = parse_yaml(yaml);
        assert_eq!(c.stages.build.command, None);
        assert_eq!(c.stages.test.threshold, 80.0);
        assert_eq!(c.stages.release.changelog, "CHANGELOG.md");
        assert_eq!(c.platform.source_control, SourceControl::Github);
        assert_eq!(c.sources.version.source_type, SourceType::Auto);
        assert!(c.scopes.is_empty());
    }

    #[test]
    fn test_fully_empty_yaml() {
        let c: Contract = serde_yaml::from_str("").unwrap_or_default();
        assert_eq!(c.stages.test.threshold, 80.0);
        assert!(c.scopes.is_empty());
    }

    // ── Language 解析 ─────────────────────────────────────────────

    #[test]
    fn test_language_parse() {
        let c: Contract = parse_yaml(
            r#"
scopes:
  a:
    dir: .
    language: rust
  b:
    dir: .
    language: typescript
  c:
    dir: .
    language: ts
  d:
    dir: .
    language: node
  e:
    dir: .
    language: unknown_lang
"#,
        );
        assert_eq!(c.scopes[0].language, Language::Rust);
        assert_eq!(c.scopes[1].language, Language::TypeScript);
        assert_eq!(c.scopes[2].language, Language::TypeScript);
        assert_eq!(c.scopes[3].language, Language::TypeScript);
        assert_eq!(
            c.scopes[4].language,
            Language::Unknown("unknown_lang".into())
        );
    }

    // ── Registry 解析 ─────────────────────────────────────────────

    #[test]
    fn test_registry_parse() {
        let c: Contract = parse_yaml(
            r#"
platform:
  artifact_registry: pypi
scopes:
  s:
    dir: .
    registry: github_releases
"#,
        );
        assert_eq!(c.platform.artifact_registry, Registry::PyPI);
        assert_eq!(c.scopes[0].registry, Registry::GitHubReleases);
    }

    // ── SourceType 解析 ───────────────────────────────────────────

    #[test]
    fn test_source_type() {
        let c: Contract = parse_yaml(
            r#"
sources:
  version:
    type: package.json
"#,
        );
        assert_eq!(c.sources.version.source_type, SourceType::PackageJson);
    }

    // ── 便捷访问器 ────────────────────────────────────────────────

    #[test]
    fn test_scope_release_fallback() {
        let c: Contract = parse_yaml(
            r#"
stages:
  release:
    changelog: CHANGELOG.md
    pre_publish:
      - cargo publish
scopes:
  cli:
    dir: src/cli
    language: rust
"#,
        );
        let cli = &c.scopes[0];
        let rel = c.scope_release(cli);
        assert_eq!(rel.pre_publish, vec!["cargo publish".to_string()]);
    }

    #[test]
    fn test_scope_release_override() {
        let c: Contract = parse_yaml(
            r#"
stages:
  release:
    changelog: CHANGELOG.md
    pre_publish:
      - cargo publish
scopes:
  cli:
    dir: src/cli
    language: rust
    release:
      changelog: docs/CHANGELOG.md
"#,
        );
        let cli = &c.scopes[0];
        let rel = c.scope_release(cli);
        // 浅覆盖：scope 只覆盖 changelog，pre_publish 仍走全局
        assert_eq!(rel.changelog, "docs/CHANGELOG.md");
        assert_eq!(rel.pre_publish, vec!["cargo publish".to_string()]);
    }

    #[test]
    fn test_scope_release_trigger_override() {
        let c: Contract = parse_yaml(
            r#"
stages:
  release:
    trigger:
      status: staged
scopes:
  cli:
    dir: src/cli
    release:
      trigger:
        status: published
  web:
    dir: src/web
"#,
        );
        assert_eq!(c.release_trigger_status(), TriggerStatus::Staged);
        assert_eq!(
            c.scope_release_trigger(&c.scopes[0]),
            TriggerStatus::Published
        );
        assert_eq!(c.scope_release_trigger(&c.scopes[1]), TriggerStatus::Staged);
    }

    #[test]
    fn test_release_trigger_defaults_to_published() {
        let c = Contract::default();
        assert_eq!(c.release_trigger_status(), TriggerStatus::Published);
    }

    #[test]
    fn test_scope_test_threshold() {
        let c: Contract = parse_yaml(
            r#"
stages:
  test:
    threshold: 70.0
scopes:
  a:
    dir: .
  b:
    dir: .
    test_threshold: 90.0
"#,
        );
        assert_eq!(c.scope_test_threshold(&c.scopes[0]), 70.0);
        assert_eq!(c.scope_test_threshold(&c.scopes[1]), 90.0);
    }

    // ── find_scope_by_path ────────────────────────────────────────

    #[test]
    fn test_find_scope_by_path() {
        let c: Contract = parse_yaml(
            r#"
scopes:
  root:
    dir: .
  cli:
    dir: src/cli
  web:
    dir: src/web
"#,
        );
        let repo = std::path::Path::new("/repo");
        assert_eq!(
            c.find_scope_by_path(repo, std::path::Path::new("src/cli/sub"))
                .map(|s| s.name.as_str()),
            Some("cli")
        );
        assert_eq!(
            c.find_scope_by_path(repo, std::path::Path::new("src/web"))
                .map(|s| s.name.as_str()),
            Some("web")
        );
        assert_eq!(
            c.find_scope_by_path(repo, std::path::Path::new("unknown"))
                .map(|s| s.name.as_str()),
            Some("root")
        );
    }

    // ── resolve_language ──────────────────────────────────────────

    #[test]
    fn test_resolve_language_declared() {
        let c: Contract = parse_yaml(
            r#"
scopes:
  cli:
    dir: .
    language: rust
"#,
        );
        let lang = c.resolve_language(&c.scopes[0], std::path::Path::new("/tmp"));
        assert_eq!(lang, Language::Rust);
    }

    #[test]
    fn test_resolve_language_auto() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("Cargo.toml"), "").unwrap();
        let c: Contract = parse_yaml(
            r#"
scopes:
  cli:
    dir: .
"#,
        );
        let lang = c.resolve_language(&c.scopes[0], d.path());
        assert_eq!(lang, Language::Rust);
    }
}

// ═══════════════════════════════════════════════════════════════════════
// CLI 契约加载（provider → 本地缓存 → 自动推断）
// ═══════════════════════════════════════════════════════════════════════

use std::path::PathBuf;

use crate::provider::ProviderClient;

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
        "  Stages:\n    build:    {}\n    test:     {}（阈值 {}%）\n    release:  {}（pre_publish: {:?}，trigger: {}）\n\n",
        c.stages.build.command.as_deref().unwrap_or("—"),
        c.stages.test.command.as_deref().unwrap_or("—"),
        c.stages.test.threshold,
        c.stages.release.changelog,
        c.stages.release.pre_publish,
        c.stages.release.trigger_status().as_str(),
    ));
    o.push_str(&format!(
        "  Platform:\n    source_control:   {:?}\n    pipeline:         {:?}\n    artifact_registry: {}\n\n",
        c.platform.source_control, c.platform.pipeline, c.platform.artifact_registry,
    ));
    o.push_str(&format!(
        "  Sources:\n    version:  {:?} {:?}\n    release:  {}\n\n",
        c.sources.version.source_type,
        c.sources.version.path,
        c.sources.release.source_type.as_str(),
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
    // 契约与 registry 的 scope 元数据对齐：仅在线取得契约时同步 package。
    if loaded.source == ContractSource::Provider {
        if let Some(client) = ProviderClient::from_env_if_configured() {
            let repo = crate::plan::resolve_repo(None, repo_path);
            let _ = sync_packages_to(&mut o, &client, &repo, repo_path, c);
        }
    }
    write!(writer, "{}", o)
}

// ═══════════════════════════════════════════════════════════════════════
// package 元数据同步（registry Scope.package ↔ 本地清单包名）
// ═══════════════════════════════════════════════════════════════════════

/// registry 返回的 scope 元数据子集（`GET /repos/{repo}/scopes`）。
#[derive(Debug, Clone, Deserialize)]
pub struct RegistryScope {
    pub name: String,
    #[serde(default)]
    pub package: String,
    #[serde(default)]
    pub language: String,
}

/// package 同步动作（纯计算结果）。
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum PackageSyncAction {
    InSync {
        scope: String,
        package: String,
    },
    Update {
        scope: String,
        from: String,
        to: String,
    },
    Unregistered {
        scope: String,
    },
}

/// 计算需要同步的 package：本地清单包名 vs registry Scope.package。
///
/// 只对能从本地清单读出包名、且已在 registry 登记的 scope 产出动作；
/// 本地包名与 registry 一致时仅展示，不一致需要 PATCH。
pub fn plan_package_sync(
    contract: &Contract,
    repo_path: &Path,
    remote: &[RegistryScope],
) -> Vec<PackageSyncAction> {
    let mut actions = Vec::new();
    for scope in &contract.scopes {
        let Some(local) =
            crate::source::config_file::read_package_name(&repo_path.join(&scope.dir))
        else {
            continue;
        };
        let local = local.trim();
        if local.is_empty() {
            continue;
        }
        match remote.iter().find(|r| r.name == scope.name) {
            None => actions.push(PackageSyncAction::Unregistered {
                scope: scope.name.clone(),
            }),
            Some(r) if r.package.trim() == local => actions.push(PackageSyncAction::InSync {
                scope: scope.name.clone(),
                package: local.to_string(),
            }),
            Some(r) => actions.push(PackageSyncAction::Update {
                scope: scope.name.clone(),
                from: r.package.clone(),
                to: local.to_string(),
            }),
        }
    }
    actions
}

#[derive(Serialize)]
struct PatchPackageBody<'a> {
    package: &'a str,
}

/// 校验并同步 `Scope.package`：不一致时 PATCH `/repos/{repo}/scopes/{scope}`。
///
/// 所有错误只作为告警写入输出，不中断 `contract status`。
pub fn sync_packages_to(
    out: &mut String,
    client: &ProviderClient,
    repo: &str,
    repo_path: &Path,
    contract: &Contract,
) -> std::io::Result<()> {
    let register_path = format!("/repos/{}/scopes", repo);
    let remote: Vec<RegistryScope> = match client.get_json(&register_path) {
        Ok(list) => list,
        Err(e) => {
            out.push_str(&format!(
                "\n  Package 同步: ⚠ 读取 registry scope 失败: {}\n",
                e
            ));
            return Ok(());
        }
    };
    let actions = plan_package_sync(contract, repo_path, &remote);
    if actions.is_empty() {
        return Ok(());
    }
    out.push_str("\n  Package 同步:\n");
    for action in actions {
        match action {
            PackageSyncAction::InSync { scope, package } => {
                out.push_str(&format!("    {:<12} ✅ {}\n", scope, package));
            }
            PackageSyncAction::Unregistered { scope } => {
                out.push_str(&format!(
                    "    {:<12} ⚠ registry 未登记 scope，跳过\n",
                    scope
                ));
            }
            PackageSyncAction::Update { scope, from, to } => {
                let path = format!("/repos/{}/scopes/{}", repo, scope);
                match client.patch(&path, &PatchPackageBody { package: &to }) {
                    Ok(_) => out.push_str(&format!(
                        "    {:<12} ✅ 已同步 {} → {}\n",
                        scope,
                        if from.trim().is_empty() {
                            "(空)"
                        } else {
                            from.as_str()
                        },
                        to
                    )),
                    Err(e) => {
                        out.push_str(&format!("    {:<12} ⚠ 同步失败（{}）: {}\n", scope, to, e))
                    }
                }
            }
        }
    }
    Ok(())
}

#[cfg(test)]
mod cli_tests {
    use super::*;
    use crate::provider::{HttpRequest, HttpResponse, RetryPolicy, Transport};
    use std::sync::Arc;
    use std::time::Duration;

    const SAMPLE_JSON: &str = r#"{
        "stages": {
            "build": {"command": "cargo build --release"},
            "test": {"command": "cargo test", "threshold": 70},
            "release": {"changelog": "CHANGELOG.md", "trigger": {"status": "staged"}}
        },
        "platform": {
            "source_control": "github",
            "pipeline": "github_actions",
            "artifact_registry": "github_releases"
        },
        "sources": {"version": {}, "release": {"type": "release"}},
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
        assert!(output.contains("trigger: published"));
        assert!(output.contains("release:  tag"));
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
            crate::contract::Registry::GitHubReleases
        );
        assert_eq!(
            c.sources.version.source_type,
            crate::contract::SourceType::Auto
        );
        assert_eq!(c.stages.release.trigger_status(), TriggerStatus::Staged);
        assert_eq!(
            c.sources.release.source_type,
            crate::contract::ReleaseSourceType::Release
        );
        assert_eq!(c.scopes.len(), 2);
        // root scope 未下发 registry / release / test_threshold：按 toolkit 默认值补齐
        assert_eq!(c.scopes[0].name, "root");
        assert_eq!(c.scopes[0].registry, crate::contract::Registry::None);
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

    fn contract_with_cli_scope() -> Contract {
        serde_yaml::from_str(
            "scopes:\n  cli:\n    dir: src/cli\n    language: rust\n  provider:\n    dir: src/provider\n    language: go\n  docs:\n    dir: docs\n    language: python\n",
        )
        .unwrap()
    }

    #[test]
    fn test_plan_package_sync_actions() {
        let d = tmpdir();
        std::fs::create_dir_all(d.path().join("src/cli")).unwrap();
        std::fs::write(
            d.path().join("src/cli/Cargo.toml"),
            "[package]\nname = \"new-cli\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        std::fs::create_dir_all(d.path().join("src/provider")).unwrap();
        std::fs::write(
            d.path().join("src/provider/go.mod"),
            "module github.com/q/provider\n",
        )
        .unwrap();
        let c = contract_with_cli_scope();
        let remote = vec![
            RegistryScope {
                name: "cli".into(),
                package: "old-cli".into(),
                language: "rust".into(),
            },
            RegistryScope {
                name: "provider".into(),
                package: "github.com/q/provider".into(),
                language: "go".into(),
            },
        ];
        let actions = plan_package_sync(&c, d.path(), &remote);
        assert_eq!(
            actions,
            vec![
                PackageSyncAction::Update {
                    scope: "cli".into(),
                    from: "old-cli".into(),
                    to: "new-cli".into(),
                },
                PackageSyncAction::InSync {
                    scope: "provider".into(),
                    package: "github.com/q/provider".into(),
                },
            ]
        );
    }

    #[test]
    fn test_plan_package_sync_unregistered_and_skip_no_manifest() {
        let d = tmpdir();
        std::fs::create_dir_all(d.path().join("src/cli")).unwrap();
        std::fs::write(
            d.path().join("src/cli/Cargo.toml"),
            "[package]\nname = \"cli-pkg\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        let c = contract_with_cli_scope();
        let actions = plan_package_sync(&c, d.path(), &[]);
        assert_eq!(
            actions,
            vec![PackageSyncAction::Unregistered {
                scope: "cli".into()
            }]
        );
    }

    #[test]
    fn test_sync_packages_to_patches_mismatch() {
        let d = tmpdir();
        std::fs::create_dir_all(d.path().join("src/cli")).unwrap();
        std::fs::write(
            d.path().join("src/cli/Cargo.toml"),
            "[package]\nname = \"new-cli\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        let c = contract_with_cli_scope();
        let client = client_with(Ok(
            "[{\"name\":\"cli\",\"package\":\"old-cli\",\"language\":\"rust\"}]".into(),
        ));
        let mut out = String::new();
        sync_packages_to(&mut out, &client, "repo", d.path(), &c).unwrap();
        assert!(out.contains("已同步 old-cli → new-cli"), "{}", out);
    }

    #[test]
    fn test_sync_packages_to_reports_get_failure() {
        let d = tmpdir();
        let c = contract_with_cli_scope();
        let client = client_with(Err("unreachable".into()));
        let mut out = String::new();
        sync_packages_to(&mut out, &client, "repo", d.path(), &c).unwrap();
        assert!(out.contains("读取 registry scope 失败"));
    }
}
