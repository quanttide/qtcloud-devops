//! 本地凭据文件：与 qtcloud-auth CLI 共用 `~/.config/quanttide/credentials.json`（0600），
//! 按身份云地址分节；`QTCLOUD_CREDENTIALS` 可改路径。
//!
//! 只保存长期令牌（PAT）的明文，不保存令牌哈希、密码与登录态 JWT；
//! 与 qtcloud-auth CLI 共用同一文件，意味着任一 CLI 登录后两者都可复用。

use std::collections::BTreeMap;
use std::path::{Path, PathBuf};

use serde::{Deserialize, Serialize};

use super::AuthError;

/// 一条凭据（与 qtcloud-auth CLI 的凭据结构保持一致）。
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct Entry {
    /// 令牌明文（`qtpat_` 前缀）。
    pub token: String,
    /// 令牌名（在身份云上辨认这台机器 / 用途）。
    #[serde(default)]
    pub name: String,
    /// 写入时间（秒级时间戳字符串，记录口径与 qtcloud-auth CLI 一致）。
    #[serde(default)]
    pub created_at: String,
}

/// 全部凭据：身份云地址 → 令牌。
#[derive(Debug, Default, Serialize, Deserialize)]
pub struct Credentials {
    #[serde(flatten)]
    pub entries: BTreeMap<String, Entry>,
}

impl Credentials {
    /// 取某个身份云的凭据。
    pub fn get(&self, issuer: &str) -> Option<&Entry> {
        self.entries.get(issuer)
    }

    /// 写入或覆盖某个身份云的凭据。
    pub fn set(&mut self, issuer: &str, entry: Entry) {
        self.entries.insert(issuer.to_string(), entry);
    }

    /// 删掉某个身份云的凭据，返回删掉的那条。
    pub fn remove(&mut self, issuer: &str) -> Option<Entry> {
        self.entries.remove(issuer)
    }
}

/// 凭据文件路径：`QTCLOUD_CREDENTIALS` 优先，默认 `~/.config/quanttide/credentials.json`。
pub fn path() -> PathBuf {
    if let Ok(custom) = std::env::var("QTCLOUD_CREDENTIALS") {
        if !custom.trim().is_empty() {
            return PathBuf::from(custom.trim());
        }
    }
    let home = std::env::var("HOME").unwrap_or_else(|_| ".".to_string());
    PathBuf::from(home).join(".config/quanttide/credentials.json")
}

/// 凭据存储：把路径收进类型，便于测试传入临时文件。
#[derive(Debug, Clone)]
pub struct Store {
    path: PathBuf,
}

impl Store {
    /// 默认存储（按环境变量定位凭据文件）。
    pub fn from_env() -> Self {
        Self { path: path() }
    }

    /// 指定路径（测试 / 自定义场景）。
    pub fn new(path: impl Into<PathBuf>) -> Self {
        Self { path: path.into() }
    }

    pub fn path(&self) -> &Path {
        &self.path
    }

    /// 读凭据文件；不存在视为空。
    pub fn load(&self) -> Result<Credentials, AuthError> {
        match std::fs::read_to_string(&self.path) {
            Ok(text) => serde_json::from_str(&text).map_err(|error| {
                AuthError::Credential(format!("{}：{error}", self.path.display()))
            }),
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => {
                Ok(Credentials::default())
            }
            Err(error) => Err(AuthError::Credential(format!(
                "{}：{error}",
                self.path.display()
            ))),
        }
    }

    /// 写回凭据文件，目录不存在则建，权限只给本人（0600）。
    pub fn save(&self, credentials: &Credentials) -> Result<(), AuthError> {
        if let Some(parent) = self.path.parent() {
            std::fs::create_dir_all(parent)
                .map_err(|error| AuthError::Credential(format!("{}：{error}", parent.display())))?;
        }
        let text = serde_json::to_string_pretty(credentials)
            .map_err(|error| AuthError::Credential(error.to_string()))?;
        std::fs::write(&self.path, text)
            .map_err(|error| AuthError::Credential(format!("{}：{error}", self.path.display())))?;
        restrict(&self.path)?;
        Ok(())
    }
}

#[cfg(unix)]
fn restrict(file: &Path) -> Result<(), AuthError> {
    use std::os::unix::fs::PermissionsExt;
    let permissions = std::fs::Permissions::from_mode(0o600);
    std::fs::set_permissions(file, permissions)
        .map_err(|error| AuthError::Credential(error.to_string()))
}

#[cfg(not(unix))]
fn restrict(_file: &Path) -> Result<(), AuthError> {
    Ok(())
}
