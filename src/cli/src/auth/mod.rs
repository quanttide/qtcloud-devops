//! 身份认证（qtcloud-auth 设备码登录、当前身份、退出）。
//!
//! - 令牌解析优先级：`QTCLOUD_DEVOPS_TOKEN` 环境变量 → 本地凭据文件（0600，与 qtcloud-auth CLI 共用）；
//! - 登录走 qtcloud-auth 设备授权（RFC 8628）：展示确认页与短码，轮询换登录态令牌，
//!   再换长期令牌（PAT）写入本地凭据；
//! - 输出与错误信息不打印令牌明文，只显示前缀。

pub mod client;
pub mod credential;

use std::io::Write;
use std::path::PathBuf;

use thiserror::Error;

pub use client::{
    auth_base_url, AuthClient, DeviceAuthorization, Poll, TokenList, TokenSummary, UserInfo,
    AUTH_BASE_URL_ENV, CLIENT_ID, DEFAULT_AUTH_BASE_URL, SCOPE,
};
pub use credential::{path as credentials_path, Credentials, Entry, Store};

/// 访问令牌环境变量（优先级最高）。
pub const TOKEN_ENV: &str = "QTCLOUD_DEVOPS_TOKEN";
/// 令牌前缀长度：身份云按 `qtpat_` 加 8 位存前缀，命令行按同样长度取，才对得上。
pub const PREFIX_LEN: usize = 14;

/// 认证错误。
#[derive(Debug, Error)]
pub enum AuthError {
    #[error("请求身份云失败：{0}")]
    Http(String),

    #[error("身份云返回 {status}（{code}）：{description}")]
    Remote {
        status: u16,
        code: String,
        description: String,
    },

    #[error("身份云响应解析失败：{0}")]
    Decode(String),

    #[error("{0}")]
    Message(String),

    #[error("还没登录，先执行 `qtcloud-devops auth login`（或设置 QTCLOUD_DEVOPS_TOKEN）")]
    NotLoggedIn,

    #[error("读写凭据失败：{0}")]
    Credential(String),

    #[error("登录没完成：{0}")]
    Login(String),
}

impl From<std::io::Error> for AuthError {
    fn from(error: std::io::Error) -> Self {
        Self::Message(error.to_string())
    }
}

/// 令牌来源。
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum TokenSource {
    /// 环境变量 `QTCLOUD_DEVOPS_TOKEN`。
    Env,
    /// 本地凭据文件。
    File(PathBuf),
}

/// 解析后的访问令牌（含来源与本地记录信息）。
#[derive(Debug, Clone)]
pub struct ResolvedToken {
    pub token: String,
    pub source: TokenSource,
    pub name: String,
    pub created_at: String,
}

/// 读取 `QTCLOUD_DEVOPS_TOKEN`（空串视为未设置）。
pub fn token_env() -> Option<String> {
    std::env::var(TOKEN_ENV)
        .ok()
        .map(|s| s.trim().to_string())
        .filter(|s| !s.is_empty())
}

/// 取令牌前缀（身份云列表里就是这一段）。
pub fn token_prefix(token: &str) -> String {
    token.chars().take(PREFIX_LEN).collect()
}

/// 按 `env_token` → 本地凭据（按 issuer 分节）解析令牌。
fn resolve_token_with_env(
    store: &Store,
    issuer: &str,
    env_token: Option<String>,
) -> Result<Option<ResolvedToken>, AuthError> {
    if let Some(token) = env_token {
        return Ok(Some(ResolvedToken {
            token,
            source: TokenSource::Env,
            name: String::new(),
            created_at: String::new(),
        }));
    }
    let credentials = store.load()?;
    Ok(credentials
        .get(issuer)
        .map(|entry| ResolvedToken {
            token: entry.token.clone(),
            source: TokenSource::File(store.path().to_path_buf()),
            name: entry.name.clone(),
            created_at: entry.created_at.clone(),
        })
        .filter(|resolved| !resolved.token.trim().is_empty()))
}

/// 解析当前令牌（`QTCLOUD_DEVOPS_TOKEN` 优先，其次本地凭据文件）。
pub fn resolve_token_for(store: &Store, issuer: &str) -> Result<Option<ResolvedToken>, AuthError> {
    resolve_token_with_env(store, issuer, token_env())
}

/// 供 [`crate::provider::ProviderClient`] 自动注入令牌：静默失败为 `None`。
pub fn resolve_token_silent() -> Option<String> {
    let store = Store::from_env();
    resolve_token_for(&store, &auth_base_url())
        .ok()
        .flatten()
        .map(|resolved| resolved.token)
}

/// `auth status` 的展示数据（纯数据，便于单测格式化）。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct StatusInfo {
    pub auth_base: String,
    pub source: String,
    pub token_prefix: String,
    pub identity: String,
    pub subject: String,
    pub email: String,
    pub role: String,
    pub expiry: String,
}

/// 格式化 `auth status` 文本（不包含令牌明文）。
pub fn format_status(info: &StatusInfo) -> String {
    fn or_unknown(value: &str) -> String {
        if value.trim().is_empty() {
            "（未返回）".to_string()
        } else {
            value.to_string()
        }
    }
    format!(
        "登录状态\n{}\n  认证服务:  {}\n  令牌来源:  {}\n  令牌前缀:  {}\n  身份:      {}\n  账号 ID:   {}\n  邮箱:      {}\n  角色:      {}\n  有效期:    {}\n",
        "-".repeat(40),
        info.auth_base,
        info.source,
        info.token_prefix,
        info.identity,
        or_unknown(&info.subject),
        or_unknown(&info.email),
        or_unknown(&info.role),
        info.expiry,
    )
}

fn source_text(source: &TokenSource) -> String {
    match source {
        TokenSource::Env => format!("环境变量 {}", TOKEN_ENV),
        TokenSource::File(path) => format!("本地凭据（{}）", path.display()),
    }
}

fn identity_text(user: &UserInfo) -> String {
    match user.extra_display() {
        Some(extra) => format!("{}（{}）", user.primary(), extra),
        None => user.primary(),
    }
}

/// `auth status`：展示当前身份与令牌有效期（不打印令牌）。
pub fn status(client: &AuthClient, store: &Store, out: &mut impl Write) -> Result<(), AuthError> {
    let issuer = client.base_url();
    let resolved = resolve_token_for(store, issuer)?.ok_or(AuthError::NotLoggedIn)?;
    let user = match client.userinfo(&resolved.token) {
        Ok(user) => user,
        Err(AuthError::Remote {
            status: 401,
            code,
            description,
        }) => {
            return Err(AuthError::Message(format!(
                "令牌无效或已过期（{code}：{description}）；请重新执行 `qtcloud-devops auth login`"
            )));
        }
        Err(error) => return Err(error),
    };
    let prefix = token_prefix(&resolved.token);
    let expiry = match client.list_tokens(&resolved.token) {
        Ok(list) => list
            .tokens
            .iter()
            .find(|token| token.prefix == prefix && token.revoked_at.is_none())
            .map(|token| {
                token
                    .expires_at
                    .clone()
                    .filter(|value| !value.trim().is_empty())
                    .unwrap_or_else(|| "永不过期".to_string())
            })
            .unwrap_or_else(|| "未知".to_string()),
        Err(_) => "未知（无法查询）".to_string(),
    };
    let info = StatusInfo {
        auth_base: issuer.to_string(),
        source: source_text(&resolved.source),
        token_prefix: prefix,
        identity: identity_text(&user),
        subject: user.subject.clone(),
        email: user.email.clone(),
        role: user.role.clone(),
        expiry,
    };
    write!(out, "{}", format_status(&info))?;
    Ok(())
}

/// `auth login`：走设备授权流程，换得长期令牌并写入本地凭据。
pub fn login(
    client: &AuthClient,
    name: Option<&str>,
    expires_in_days: u32,
    store: &Store,
    out: &mut impl Write,
) -> Result<(), AuthError> {
    let authorization = client.device_authorization(CLIENT_ID, SCOPE)?;
    writeln!(out, "在浏览器打开：{}", authorization.verification_uri)?;
    writeln!(out, "输入短码：{}", authorization.user_code)?;
    if !authorization.verification_uri_complete.is_empty() {
        writeln!(
            out,
            "或直接打开：{}",
            authorization.verification_uri_complete
        )?;
    }
    writeln!(
        out,
        "短码 {} 分钟内有效；确认后这里会自动继续。",
        (authorization.expires_in / 60).max(1)
    )?;
    writeln!(out)?;

    let access_token = client.wait_for_token(&authorization)?;
    let name = name
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .map(str::to_string)
        .unwrap_or_else(|| format!("qtcloud-devops cli @ {}", hostname()));
    let created = client.create_personal_token(&access_token, &name, expires_in_days)?;

    let mut credentials = store.load()?;
    credentials.set(
        client.base_url(),
        Entry {
            token: created.token.clone(),
            name: name.clone(),
            created_at: now_seconds(),
        },
    );
    store.save(&credentials)?;

    writeln!(out, "已登录，令牌保存在 {}", store.path().display())?;
    if let Ok(user) = client.userinfo(&created.token) {
        writeln!(out, "身份：{}", identity_text(&user))?;
    }
    writeln!(out, "令牌前缀：{}", token_prefix(&created.token))?;
    Ok(())
}

/// `auth logout`：先在身份云撤销本地令牌，再删除本地凭据（撤销失败也删本地）。
pub fn logout(client: &AuthClient, store: &Store, out: &mut impl Write) -> Result<(), AuthError> {
    let issuer = client.base_url();
    let mut credentials = store.load()?;
    let Some(entry) = credentials.get(issuer).cloned() else {
        if token_env().is_some() {
            writeln!(
                out,
                "当前令牌来自环境变量 {}，本地没有可清除的凭据；请在 shell 中取消该变量。",
                TOKEN_ENV
            )?;
        } else {
            writeln!(out, "这台机器上没有 {} 的登录记录", issuer)?;
        }
        return Ok(());
    };

    let prefix = token_prefix(&entry.token);
    match client.list_tokens(&entry.token) {
        Ok(list) => {
            for token in list
                .tokens
                .iter()
                .filter(|token| token.prefix == prefix && token.revoked_at.is_none())
            {
                if let Err(error) = client.revoke_token(&entry.token, &token.id) {
                    writeln!(out, "撤销令牌时出错：{}（本地记录仍会删除）", error)?;
                }
            }
        }
        Err(error) => {
            writeln!(out, "撤销令牌时没能问到身份云：{}；本地记录照删", error)?;
        }
    }

    credentials.remove(issuer);
    store.save(&credentials)?;
    writeln!(out, "已退出，本地凭证已清除")?;
    if token_env().is_some() {
        writeln!(
            out,
            "注意：{} 仍设置，写操作仍会使用该环境变量令牌。",
            TOKEN_ENV
        )?;
    }
    Ok(())
}

fn hostname() -> String {
    std::env::var("HOSTNAME")
        .or_else(|_| std::env::var("COMPUTERNAME"))
        .unwrap_or_else(|_| "unknown".to_string())
}

fn now_seconds() -> String {
    let seconds = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|duration| duration.as_secs())
        .unwrap_or(0);
    seconds.to_string()
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::provider::{HttpRequest, HttpResponse, Transport};
    use std::collections::VecDeque;
    use std::sync::{Arc, Mutex};
    use std::time::Duration;

    struct ScriptedTransport {
        responses: Mutex<VecDeque<Result<HttpResponse, String>>>,
        calls: Mutex<Vec<HttpRequest>>,
    }

    impl ScriptedTransport {
        fn new(responses: Vec<Result<HttpResponse, String>>) -> Arc<Self> {
            Arc::new(Self {
                responses: Mutex::new(responses.into()),
                calls: Mutex::new(Vec::new()),
            })
        }

        fn calls(&self) -> Vec<HttpRequest> {
            self.calls.lock().unwrap().clone()
        }
    }

    impl Transport for ScriptedTransport {
        fn send(&self, req: &HttpRequest) -> Result<HttpResponse, String> {
            self.calls.lock().unwrap().push(req.clone());
            self.responses
                .lock()
                .unwrap()
                .pop_front()
                .unwrap_or_else(|| Err("脚本未提供更多响应".into()))
        }
    }

    fn ok(body: &str) -> Result<HttpResponse, String> {
        Ok(HttpResponse {
            status: 200,
            body: body.to_string(),
        })
    }

    fn client(transport: Arc<ScriptedTransport>) -> AuthClient {
        AuthClient::with_transport("http://auth.test", transport)
            .with_wake_retry(1, Duration::ZERO)
            .with_sleep(|_| {})
    }

    fn store_with_token(token: &str) -> (tempfile::TempDir, Store) {
        let dir = tempfile::tempdir().unwrap();
        let store = Store::new(dir.path().join("credentials.json"));
        let mut credentials = Credentials::default();
        credentials.set(
            "http://auth.test",
            Entry {
                token: token.to_string(),
                name: "dev".to_string(),
                created_at: "1".to_string(),
            },
        );
        store.save(&credentials).unwrap();
        (dir, store)
    }

    #[test]
    fn test_credentials_roundtrip_keeps_other_entries_and_0600() {
        let dir = tempfile::tempdir().unwrap();
        let store = Store::new(dir.path().join("nested/credentials.json"));
        let mut credentials = Credentials::default();
        credentials.set(
            "https://other.example/auth",
            Entry {
                token: "other-token".into(),
                name: "other".into(),
                created_at: "1".into(),
            },
        );
        store.save(&credentials).unwrap();
        let loaded = store.load().unwrap();
        assert_eq!(
            loaded.get("https://other.example/auth").unwrap().token,
            "other-token"
        );
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let mode = std::fs::metadata(store.path())
                .unwrap()
                .permissions()
                .mode()
                & 0o777;
            assert_eq!(mode, 0o600);
        }
    }

    #[test]
    fn test_resolve_token_priority_and_trim() {
        let dir = tempfile::tempdir().unwrap();
        let store = Store::new(dir.path().join("credentials.json"));
        assert!(resolve_token_with_env(&store, "http://auth.test", None)
            .unwrap()
            .is_none());

        let mut credentials = Credentials::default();
        credentials.set(
            "http://auth.test",
            Entry {
                token: "file-token".into(),
                name: "n".into(),
                created_at: "1".into(),
            },
        );
        store.save(&credentials).unwrap();

        let from_file = resolve_token_with_env(&store, "http://auth.test", None)
            .unwrap()
            .unwrap();
        assert_eq!(from_file.token, "file-token");
        assert!(matches!(from_file.source, TokenSource::File(_)));

        let from_env = resolve_token_with_env(&store, "http://auth.test", Some("env-token".into()))
            .unwrap()
            .unwrap();
        assert_eq!(from_env.token, "env-token");
        assert_eq!(from_env.source, TokenSource::Env);
    }

    #[test]
    fn test_token_prefix_matches_qtcloud_auth_length() {
        assert_eq!(token_prefix("qtpat_1234567890abcdef"), "qtpat_12345678");
        assert_eq!(token_prefix("short"), "short");
    }

    #[test]
    fn test_format_status_hides_full_token() {
        let info = StatusInfo {
            auth_base: "http://auth.test".into(),
            source: "本地凭据（/tmp/x）".into(),
            token_prefix: "qtpat_12345678".into(),
            identity: "alice（Alice）".into(),
            subject: "u1".into(),
            email: "alice@example.com".into(),
            role: "admin".into(),
            expiry: "永不过期".into(),
        };
        let text = format_status(&info);
        assert!(text.contains("登录状态"));
        assert!(text.contains("qtpat_12345678"));
        assert!(!text.contains("qtpat_12345678-secret"));
        assert!(text.contains("永不过期"));
    }

    #[test]
    fn test_login_flow_saves_credentials_and_prints_code() {
        let transport = ScriptedTransport::new(vec![
            ok(
                r#"{"device_code":"dc","user_code":"BCDF-GHJK","verification_uri":"https://auth/activate","verification_uri_complete":"https://auth/activate?user_code=BCDFGHJK","expires_in":600,"interval":5}"#,
            ),
            ok(r#"{"access_token":"login-jwt"}"#),
            ok(r#"{"token":"qtpat_12345678secret","expires_at":null}"#),
            ok(r#"{"sub":"u1","preferred_username":"alice","name":"Alice"}"#),
        ]);
        let c = client(transport.clone());
        let dir = tempfile::tempdir().unwrap();
        let store = Store::new(dir.path().join("credentials.json"));
        let mut out = Vec::new();
        login(&c, Some("dev"), 0, &store, &mut out).unwrap();
        let text = String::from_utf8(out).unwrap();
        assert!(text.contains("https://auth/activate"));
        assert!(text.contains("BCDF-GHJK"));
        assert!(text.contains("已登录"));
        assert!(text.contains("身份：alice（Alice）"));
        assert!(
            !text.contains("qtpat_12345678secret"),
            "login 输出不得打印令牌明文"
        );

        let loaded = store.load().unwrap();
        let entry = loaded.get("http://auth.test").unwrap();
        assert_eq!(entry.token, "qtpat_12345678secret");
        assert_eq!(entry.name, "dev");

        let calls = transport.calls();
        assert_eq!(calls.len(), 4);
        assert_eq!(calls[1].url, "http://auth.test/oauth/token");
        assert_eq!(calls[2].url, "http://auth.test/tokens");
        assert_eq!(
            calls[2]
                .headers
                .iter()
                .find(|(k, _)| k == "Authorization")
                .map(|(_, v)| v.as_str()),
            Some("Bearer login-jwt")
        );
    }

    #[test]
    fn test_status_shows_identity_and_expiry_without_token() {
        let transport = ScriptedTransport::new(vec![
            ok(
                r#"{"sub":"u1","preferred_username":"alice","name":"Alice","email":"alice@example.com","role":"admin"}"#,
            ),
            ok(
                r#"{"tokens":[{"id":"t1","prefix":"qtpat_12345678","expires_at":"2027-01-01T00:00:00Z","revoked_at":null}]}"#,
            ),
        ]);
        let c = client(transport);
        let (_dir, store) = store_with_token("qtpat_12345678secret");
        let mut out = Vec::new();
        status(&c, &store, &mut out).unwrap();
        let text = String::from_utf8(out).unwrap();
        assert!(text.contains("alice（Alice）"));
        assert!(text.contains("本地凭据"));
        assert!(text.contains("2027-01-01T00:00:00Z"));
        assert!(!text.contains("qtpat_12345678secret"));
    }

    #[test]
    fn test_status_not_logged_in() {
        let transport = ScriptedTransport::new(vec![]);
        let c = client(transport);
        let dir = tempfile::tempdir().unwrap();
        let store = Store::new(dir.path().join("credentials.json"));
        let mut out = Vec::new();
        let err = status(&c, &store, &mut out).unwrap_err();
        assert!(matches!(err, AuthError::NotLoggedIn));
    }

    #[test]
    fn test_status_expired_token_gives_relogin_hint() {
        let transport = ScriptedTransport::new(vec![Ok(HttpResponse {
            status: 401,
            body: r#"{"error":"token_expired","error_description":"令牌已过期"}"#.into(),
        })]);
        let c = client(transport);
        let (_dir, store) = store_with_token("qtpat_12345678secret");
        let mut out = Vec::new();
        let err = status(&c, &store, &mut out).unwrap_err();
        let text = err.to_string();
        assert!(
            text.contains("auth login"),
            "错误信息应提示重新登录: {text}"
        );
    }

    #[test]
    fn test_logout_revokes_and_removes_local_credential() {
        let transport = ScriptedTransport::new(vec![
            ok(
                r#"{"tokens":[{"id":"t1","prefix":"qtpat_12345678","expires_at":null,"revoked_at":null},{"id":"t2","prefix":"qtpat_12345678","revoked_at":"2026-01-01T00:00:00Z"}]}"#,
            ),
            ok(""),
        ]);
        let c = client(transport.clone());
        let (_dir, store) = store_with_token("qtpat_12345678secret");
        let mut out = Vec::new();
        logout(&c, &store, &mut out).unwrap();
        let text = String::from_utf8(out).unwrap();
        assert!(text.contains("已退出"));
        assert!(store.load().unwrap().get("http://auth.test").is_none());
        let calls = transport.calls();
        assert_eq!(calls[1].method, "DELETE");
        assert_eq!(calls[1].url, "http://auth.test/tokens/t1");
        assert_eq!(calls.len(), 2, "已撤销的令牌不应再次撤销");
    }

    #[test]
    fn test_logout_without_local_entry_is_noop() {
        let transport = ScriptedTransport::new(vec![]);
        let c = client(transport);
        let dir = tempfile::tempdir().unwrap();
        let store = Store::new(dir.path().join("credentials.json"));
        let mut out = Vec::new();
        logout(&c, &store, &mut out).unwrap();
        let text = String::from_utf8(out).unwrap();
        assert!(text.contains("没有"));
    }
}
