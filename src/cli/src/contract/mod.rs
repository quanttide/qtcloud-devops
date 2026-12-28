//! 契约模块 — CLI 自有的契约模型（内化自 quanttide-devops toolkit 0.5）。
//!
//! 按 Contract 的领域骨架组织：
//! - platform — CI/CD 平台和制品仓库
//! - source   — 配置文件检测和版本源
//! - scope    — 子项目边界定义
//! - version  — 语义化版本校验和状态
//! - stage    — 构建/测试/发布管道阶段
mod core;
mod error;
mod platform;
mod query;
mod scope;
mod source;
mod stage;
mod version;

pub use core::*;
pub use error::*;
pub use platform::*;
pub use query::*;
pub use scope::*;
pub use source::*;
pub use stage::*;
pub use version::*;
