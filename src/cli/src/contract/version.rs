pub use quanttide_devops::contract::{normalize_version, validate_version, VersionState};

use std::path::Path;

use crate::contract::Scope;

/// 去掉版本号中的构建号（`0.1.0+4` → `0.1.0`）。
///
/// `+N` 是 semver 的 build metadata（Flutter 发布号就写在这里），
/// 按规范不参与版本相等判断。
fn strip_build_metadata(version: &str) -> String {
    version
        .split('+')
        .next()
        .unwrap_or(version)
        .trim()
        .to_string()
}

/// 两个版本号是否相等：忽略 scope 前缀、`v` 前缀与构建号。
///
/// `pubspec.yaml` 的 `version: 0.1.0+4` 与 tag `studio/v0.1.0` 是同一版，
/// 直接按字符串比会把它判成「版本不一致」。
pub fn versions_equal(a: &str, b: &str) -> bool {
    strip_build_metadata(&normalize_version(a)) == strip_build_metadata(&normalize_version(b))
}

/// 检查 tag 版本与配置文件版本是否一致。
///
/// 规则同 toolkit：有 tag 时所有带版本号的配置文件必须与 tag 相等；
/// 无 tag 时配置文件不得带版本号。比较前去掉构建号。
pub fn check_version_consistency(
    tag_version: Option<&str>,
    config_files: &[(String, Option<String>)],
) -> bool {
    match tag_version {
        Some(t) => config_files
            .iter()
            .all(|(_, v)| v.as_deref().map(|cv| versions_equal(cv, t)).unwrap_or(true)),
        None => config_files.iter().all(|(_, v)| v.is_none()),
    }
}

/// 从 tag 和配置文件读取版本号，验证一致性。
///
/// 不用 toolkit 的同名函数：那边直接按原串比，会把 pubspec 的构建号当成不一致。
pub fn verify_version(
    repo_path: &Path,
    scope: &Scope,
) -> Result<VersionState, Box<dyn std::error::Error>> {
    let tag_version = quanttide_devops::source::git::tag::latest_version(repo_path, &scope.name)?;
    let scope_dir = repo_path.join(&scope.dir);
    let config_files = crate::contract::read_config_versions(&scope_dir);
    let config_version = config_files
        .iter()
        .find(|(_, v)| v.is_some())
        .and_then(|(_, v)| v.clone());
    let consistent = check_version_consistency(tag_version.as_deref(), &config_files);
    Ok(VersionState {
        tag_version,
        config_version,
        consistent,
        config_files,
    })
}

/// 检查 scope 版本一致性。失败时返回空状态。
pub fn version_status(repo_path: &Path, scope: &Scope) -> VersionState {
    verify_version(repo_path, scope).unwrap_or_else(|e| {
        eprintln!("  ⚠ 版本状态检查失败: {}", e);
        VersionState {
            tag_version: None,
            config_version: None,
            consistent: false,
            config_files: vec![],
        }
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    fn tmpdir() -> tempfile::TempDir {
        tempfile::tempdir().unwrap()
    }

    #[test]
    fn test_version_status_no_repo() {
        let d = tmpdir();
        let scope = Scope {
            name: "test".into(),
            dir: ".".into(),
            language: crate::contract::Language::Unknown(String::new()),
            framework: String::new(),
            build_tool: crate::contract::BuildTool::Unknown(String::new()),
            registry: crate::contract::Registry::None,
            release: crate::contract::StageRelease::default(),
            test_threshold: None,
            ci_workflow: None,
        };
        let state = version_status(d.path(), &scope);
        assert!(!state.consistent);
    }

    #[test]
    fn test_versions_equal_ignores_build_metadata() {
        assert!(versions_equal("0.1.0+4", "studio/v0.1.0"));
        assert!(versions_equal("v0.1.0", "0.1.0+4"));
        assert!(!versions_equal("0.1.0+4", "0.1.1"));
    }

    #[test]
    fn test_check_consistency_ignores_build_metadata() {
        assert!(check_version_consistency(
            Some("0.1.0"),
            &[("pubspec.yaml".to_string(), Some("0.1.0+4".to_string()))],
        ));
        assert!(!check_version_consistency(
            Some("0.1.0"),
            &[("pubspec.yaml".to_string(), Some("0.1.1+4".to_string()))],
        ));
    }
}
