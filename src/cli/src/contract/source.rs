//! 来源配置：版本号来源与发布事实源。

use serde::de::{Deserializer, Error as _};
use serde::{Deserialize, Serialize};
use std::path::Path;

// ── Sources（事实源维度）──────────────────────────────────────────────

/// 事实源配置。
#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub struct Source {
    #[serde(default)]
    pub version: VersionSource,
    #[serde(default)]
    pub release: ReleaseSource,
}

impl Default for Source {
    fn default() -> Self {
        Self {
            version: VersionSource {
                source_type: SourceType::Auto,
                path: None,
            },
            release: ReleaseSource::default(),
        }
    }
}

/// 发布记录事实源配置（YAML 键为 type）。
#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub struct ReleaseSource {
    #[serde(default, rename = "type")]
    pub source_type: ReleaseSourceType,
}

impl Default for ReleaseSource {
    fn default() -> Self {
        Self {
            source_type: ReleaseSourceType::Tag,
        }
    }
}

/// 发布事实源：`tag`（Git tag，缺省）或 `release`（provider 发布记录）。
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum ReleaseSourceType {
    #[default]
    Tag,
    Release,
}

impl ReleaseSourceType {
    /// 返回枚举的显示名称（`tag` / `release`）。
    pub fn as_str(&self) -> &'static str {
        match self {
            Self::Tag => "tag",
            Self::Release => "release",
        }
    }
}

impl<'de> Deserialize<'de> for ReleaseSourceType {
    fn deserialize<D>(deserializer: D) -> Result<Self, D::Error>
    where
        D: Deserializer<'de>,
    {
        let s = String::deserialize(deserializer)?;
        match s.trim() {
            "" | "tag" => Ok(Self::Tag),
            "release" => Ok(Self::Release),
            other => Err(D::Error::custom(format!(
                "未知发布事实源: {other}（允许 tag / release）"
            ))),
        }
    }
}

/// 版本号来源配置。
#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub struct VersionSource {
    /// YAML key 为 `type`（Rust 保留字，故字段命名避开）。
    #[serde(default, rename = "type")]
    pub source_type: SourceType,
    #[serde(default)]
    pub path: Option<String>,
}

impl Default for VersionSource {
    fn default() -> Self {
        Self {
            source_type: SourceType::Auto,
            path: None,
        }
    }
}

/// 版本号读取来源。
#[derive(Debug, Clone, PartialEq, Default, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum SourceType {
    Cargo,
    Pyproject,
    /// 不从配置文件读版本，只从 git tag 读。
    TagOnly,
    Pubspec,
    #[serde(rename = "package.json")]
    PackageJson,
    /// 自动检测。
    #[default]
    Auto,
}

impl SourceType {
    /// 根据目录下的文件自动检测版本源类型。
    pub fn detect(dir: &Path) -> Self {
        if dir.join("Cargo.toml").exists() {
            Self::Cargo
        } else if dir.join("pyproject.toml").exists() {
            Self::Pyproject
        } else if dir.join("pubspec.yaml").exists() {
            Self::Pubspec
        } else if dir.join("package.json").exists() {
            Self::PackageJson
        } else {
            Self::TagOnly
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_source_default() {
        let s = Source::default();
        assert_eq!(s.version.source_type, SourceType::Auto);
        assert_eq!(s.version.path, None);
        assert_eq!(s.release.source_type, ReleaseSourceType::Tag);
    }

    #[test]
    fn test_release_source_parse() {
        let s: Source = serde_yaml::from_str("release:\n  type: release\n").unwrap();
        assert_eq!(s.release.source_type, ReleaseSourceType::Release);
        let s: Source = serde_yaml::from_str("release: {}\n").unwrap();
        assert_eq!(s.release.source_type, ReleaseSourceType::Tag);
        let s: Source = serde_yaml::from_str("release:\n  type: \"\"\n").unwrap();
        assert_eq!(s.release.source_type, ReleaseSourceType::Tag);
        assert!(serde_yaml::from_str::<Source>("release:\n  type: bogus\n").is_err());
    }

    #[test]
    fn test_version_source_default() {
        let vs = VersionSource::default();
        assert_eq!(vs.source_type, SourceType::Auto);
        assert_eq!(vs.path, None);
    }
}

// ── CLI 便捷函数 ──────────────────────────────────────────────────────

pub use crate::source::config_file::{detect_languages, read_config_versions};

use super::Language;

/// 按目录中的文件推测语言。
pub fn detect_by_files(dir: &Path) -> Language {
    detect_languages(dir)
        .into_iter()
        .next()
        .unwrap_or(Language::Unknown(String::new()))
}

#[cfg(test)]
mod cli_tests {
    use super::*;

    #[test]
    fn test_detect_by_files_empty_dir() {
        let d = tempfile::tempdir().unwrap();
        let lang = detect_by_files(d.path());
        assert!(matches!(lang, Language::Unknown(_)));
    }

    #[test]
    fn test_detect_by_files_cargo_toml() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("Cargo.toml"), "").unwrap();
        let lang = detect_by_files(d.path());
        assert_eq!(lang.as_str(), "rust");
    }

    #[test]
    fn test_detect_by_files_python() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("pyproject.toml"), "").unwrap();
        let lang = detect_by_files(d.path());
        assert_eq!(lang.as_str(), "python");
    }
}
