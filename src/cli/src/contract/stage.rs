//! 阶段配置：构建、测试、发布的默认值与自定义覆盖。

use serde::de::{Deserializer, Error as _};
use serde::{Deserialize, Serialize};

// ── Stages（时序维度）────────────────────────────────────────────────

/// 生命周期阶段配置。
///
/// 不规定"怎么做"，只规定"什么时候检查什么"。
#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub struct Stage {
    #[serde(default)]
    pub build: StageBuild,
    #[serde(default)]
    pub test: StageTest,
    #[serde(default)]
    pub release: StageRelease,
}

impl Default for Stage {
    fn default() -> Self {
        Self {
            build: StageBuild { command: None },
            test: StageTest {
                command: None,
                threshold: 80.0,
            },
            release: StageRelease::default(),
        }
    }
}

/// 构建阶段。
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub struct StageBuild {
    #[serde(default)]
    pub command: Option<String>,
}

/// 测试阶段。
#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub struct StageTest {
    #[serde(default)]
    pub command: Option<String>,
    #[serde(default = "default_threshold")]
    pub threshold: f64,
}

impl Default for StageTest {
    fn default() -> Self {
        Self {
            command: None,
            threshold: 80.0,
        }
    }
}

const fn default_threshold() -> f64 {
    80.0
}

/// 发布阶段。
#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub struct StageRelease {
    #[serde(default = "default_changelog")]
    pub changelog: String,
    #[serde(default)]
    pub pre_publish: Vec<String>,
    #[serde(default)]
    pub trigger: Option<ReleaseTrigger>,
}

impl StageRelease {
    /// 发布阶段触发状态：scope 有值时用 scope，否则由全局给出，缺省 `published`。
    ///
    /// ```
    /// use qtcloud_devops_cli::contract::{StageRelease, TriggerStatus};
    /// assert_eq!(StageRelease::default().trigger_status(), TriggerStatus::Published);
    /// ```
    pub fn trigger_status(&self) -> TriggerStatus {
        self.trigger.as_ref().map(|t| t.status).unwrap_or_default()
    }
}

fn default_changelog() -> String {
    "CHANGELOG.md".into()
}

impl Default for StageRelease {
    fn default() -> Self {
        Self {
            changelog: "CHANGELOG.md".into(),
            pre_publish: Vec::new(),
            trigger: None,
        }
    }
}

/// 发布阶段触发条件：发布记录处于指定状态时触发 CI。
#[derive(Debug, Clone, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "snake_case")]
pub struct ReleaseTrigger {
    #[serde(default)]
    pub status: TriggerStatus,
}

/// 发布记录状态：`staged` / `published`（缺省由消费方解释为 `published`）。
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum TriggerStatus {
    Staged,
    #[default]
    Published,
}

impl TriggerStatus {
    /// 返回枚举的显示名称（`staged` / `published`）。
    pub fn as_str(&self) -> &'static str {
        match self {
            Self::Staged => "staged",
            Self::Published => "published",
        }
    }
}

impl<'de> Deserialize<'de> for TriggerStatus {
    fn deserialize<D>(deserializer: D) -> Result<Self, D::Error>
    where
        D: Deserializer<'de>,
    {
        let s = String::deserialize(deserializer)?;
        match s.trim() {
            "" | "published" => Ok(Self::Published),
            "staged" => Ok(Self::Staged),
            other => Err(D::Error::custom(format!(
                "未知发布触发状态: {other}（允许 staged / published）"
            ))),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_stage_build_default() {
        let s = StageBuild::default();
        assert_eq!(s.command, None);
    }

    #[test]
    fn test_stage_test_default() {
        let s = StageTest::default();
        assert_eq!(s.command, None);
        assert_eq!(s.threshold, 80.0);
    }

    #[test]
    fn test_default_threshold_fn() {
        assert_eq!(default_threshold(), 80.0);
    }

    #[test]
    fn test_default_changelog_fn() {
        assert_eq!(default_changelog(), "CHANGELOG.md");
    }

    #[test]
    fn test_release_trigger_default_status() {
        assert_eq!(
            StageRelease::default().trigger_status(),
            TriggerStatus::Published
        );
        let t: ReleaseTrigger = serde_yaml::from_str("").unwrap();
        assert_eq!(t.status, TriggerStatus::Published);
        let d: TriggerStatus = serde_yaml::from_str("staged").unwrap();
        assert_eq!(d, TriggerStatus::Staged);
        let d: TriggerStatus = serde_yaml::from_str("\"\"").unwrap();
        assert_eq!(d, TriggerStatus::Published);
        assert!(serde_yaml::from_str::<TriggerStatus>("bogus").is_err());
    }

    #[test]
    fn test_release_trigger_parse() {
        let rel: StageRelease =
            serde_yaml::from_str("changelog: CHANGELOG.md\ntrigger:\n  status: staged\n").unwrap();
        assert_eq!(rel.trigger_status(), TriggerStatus::Staged);
        assert_eq!(rel.trigger.unwrap().status, TriggerStatus::Staged);
    }
}
