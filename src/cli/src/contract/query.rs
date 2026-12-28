//! 契约查询方法：按语言分组、跨 scope 公共依赖、跨 scope 版本一致性。

use std::collections::BTreeMap;
use std::path::Path;

use super::Scope;

/// 跨 scope 共享的依赖（至少 2 个 scope 的清单中出现过）。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SharedDependency {
    pub name: String,
    /// 使用该依赖的 scope 名（按契约声明顺序）。
    pub scopes: Vec<String>,
}

/// 单个 scope 的版本一致性快照。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ScopeVersionConsistency {
    pub scope: String,
    pub tag_version: Option<String>,
    pub config_version: Option<String>,
    pub consistent: bool,
}

impl crate::contract::Contract {
    /// 按语言分组当前仓库的 scope（键为语言的显示名，组内保留声明顺序）。
    ///
    /// ```
    /// use qtcloud_devops_cli::contract::Contract;
    /// let c = Contract::default();
    /// assert!(c.scopes_by_language().is_empty());
    /// ```
    pub fn scopes_by_language(&self) -> BTreeMap<String, Vec<&Scope>> {
        let mut grouped: BTreeMap<String, Vec<&Scope>> = BTreeMap::new();
        for scope in &self.scopes {
            grouped
                .entry(scope.language.as_str().to_string())
                .or_default()
                .push(scope);
        }
        grouped
    }

    /// 跨 scope 共享的依赖名：在至少 2 个 scope 的清单中出现过的依赖。
    ///
    /// 按依赖名升序返回；`scopes` 为使用该依赖的 scope 名（按契约声明顺序）。
    pub fn shared_dependencies(&self, repo_path: &Path) -> Vec<SharedDependency> {
        let mut by_name: BTreeMap<String, Vec<String>> = BTreeMap::new();
        for scope in &self.scopes {
            let scope_dir = repo_path.join(&scope.dir);
            for dep in crate::source::config_file::read_dependency_names(&scope_dir) {
                let entry = by_name.entry(dep).or_default();
                if !entry.contains(&scope.name) {
                    entry.push(scope.name.clone());
                }
            }
        }
        by_name
            .into_iter()
            .filter(|(_, scopes)| scopes.len() >= 2)
            .map(|(name, scopes)| SharedDependency { name, scopes })
            .collect()
    }

    /// 跨 scope 版本一致性：每个 scope 的 Git tag 版本与本地配置版本是否一致。
    ///
    /// 规则与 [`crate::contract::check_version_consistency`] 一致；git 不可用或
    /// 无 tag 时 `tag_version` 为 `None`。结果按契约中的 scope 顺序返回。
    pub fn version_consistency(&self, repo_path: &Path) -> Vec<ScopeVersionConsistency> {
        self.scopes
            .iter()
            .map(|scope| {
                let tag_version = crate::source::git::tag::latest_version(repo_path, &scope.name)
                    .ok()
                    .flatten();
                let config_files =
                    crate::source::config_file::read_config_versions(&repo_path.join(&scope.dir));
                let config_version = config_files.iter().find_map(|(_, v)| v.clone());
                let consistent = crate::contract::check_version_consistency(
                    tag_version.as_deref(),
                    &config_files,
                );
                ScopeVersionConsistency {
                    scope: scope.name.clone(),
                    tag_version,
                    config_version,
                    consistent,
                }
            })
            .collect()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::contract::Contract;

    fn parse_yaml(s: &str) -> Contract {
        serde_yaml::from_str(s).expect("YAML 应能解析")
    }

    #[test]
    fn test_scopes_by_language_groups() {
        let c = parse_yaml(
            r#"
scopes:
  cli:
    dir: src/cli
    language: rust
  provider:
    dir: src/provider
    language: go
  studio:
    dir: src/studio
    language: rust
"#,
        );
        let grouped = c.scopes_by_language();
        assert_eq!(grouped.len(), 2);
        let rust: Vec<&str> = grouped["rust"].iter().map(|s| s.name.as_str()).collect();
        assert_eq!(rust, vec!["cli", "studio"]);
        let go: Vec<&str> = grouped["go"].iter().map(|s| s.name.as_str()).collect();
        assert_eq!(go, vec!["provider"]);
    }

    #[test]
    fn test_scopes_by_language_empty() {
        assert!(Contract::default().scopes_by_language().is_empty());
    }

    #[test]
    fn test_shared_dependencies_across_scopes() {
        let repo = tempfile::tempdir().unwrap();
        std::fs::create_dir_all(repo.path().join("src/cli")).unwrap();
        std::fs::create_dir_all(repo.path().join("src/tool")).unwrap();
        std::fs::write(
            repo.path().join("src/cli/Cargo.toml"),
            "[package]\nname = \"cli\"\nversion = \"0.1.0\"\n\n[dependencies]\nserde = \"1\"\nonly-cli = \"1\"\n",
        )
        .unwrap();
        std::fs::write(
            repo.path().join("src/tool/Cargo.toml"),
            "[package]\nname = \"tool\"\nversion = \"0.1.0\"\n\n[dependencies]\nserde = \"1\"\n",
        )
        .unwrap();
        let c = parse_yaml(
            r#"
scopes:
  cli:
    dir: src/cli
    language: rust
  tool:
    dir: src/tool
    language: rust
"#,
        );
        let shared = c.shared_dependencies(repo.path());
        assert_eq!(
            shared,
            vec![SharedDependency {
                name: "serde".into(),
                scopes: vec!["cli".into(), "tool".into()],
            }]
        );
    }

    #[test]
    fn test_shared_dependencies_none_when_single_scope() {
        let repo = tempfile::tempdir().unwrap();
        std::fs::create_dir_all(repo.path().join("src/cli")).unwrap();
        std::fs::write(
            repo.path().join("src/cli/Cargo.toml"),
            "[package]\nname = \"cli\"\nversion = \"0.1.0\"\n\n[dependencies]\nserde = \"1\"\n",
        )
        .unwrap();
        let c = parse_yaml(
            r#"
scopes:
  cli:
    dir: src/cli
    language: rust
"#,
        );
        assert!(c.shared_dependencies(repo.path()).is_empty());
    }

    #[test]
    fn test_version_consistency_without_git() {
        let repo = tempfile::tempdir().unwrap();
        std::fs::create_dir_all(repo.path().join("src/cli")).unwrap();
        std::fs::write(
            repo.path().join("src/cli/Cargo.toml"),
            "[package]\nname = \"cli\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        let c = parse_yaml(
            r#"
scopes:
  cli:
    dir: src/cli
    language: rust
  empty:
    dir: src/empty
    language: rust
"#,
        );
        let results = c.version_consistency(repo.path());
        assert_eq!(results.len(), 2);
        // 无 git tag 但有配置版本 → 不一致
        assert_eq!(results[0].scope, "cli");
        assert_eq!(results[0].tag_version, None);
        assert_eq!(results[0].config_version.as_deref(), Some("0.1.0"));
        assert!(!results[0].consistent);
        // 既无 tag 也无配置 → 一致（空仓库口径）
        assert_eq!(results[1].scope, "empty");
        assert!(results[1].consistent);
    }

    #[test]
    fn test_version_consistency_empty_contract() {
        let repo = tempfile::tempdir().unwrap();
        assert!(Contract::default()
            .version_consistency(repo.path())
            .is_empty());
    }
}
