//! qtcloud-auth 的 HTTP 客户端：设备授权（RFC 8628）、令牌、/userinfo 与 PAT 管理。
//!
//! 复用 provider 模块的 [`Transport`] 抽象：线上用 ureq，测试用脚本化传输离线覆盖。
//! 网关 / FC 冷启动的 502/503/504 自动重试（默认 3 次 × 3 秒），与 qtcloud-auth CLI 一致。

use std::sync::Arc;
use std::time::{Duration, Instant};

use serde::de::DeserializeOwned;
use serde::{Deserialize, Serialize};

use super::AuthError;
use crate::provider::{HttpRequest, HttpResponse, Transport, UreqTransport};

/// 身份云地址环境变量（与 qtcloud-auth CLI 同名）。
pub const AUTH_BASE_URL_ENV: &str = "QTCLOUD_AUTH_BASE_URL";
/// 默认身份云地址：走 API 网关的身份云前缀。
pub const DEFAULT_AUTH_BASE_URL: &str = "https://api.quanttide.com/qtcloud-auth";
/// 本 CLI 在身份云的 client_id（与 qtcloud-auth-cli 对齐：CLI 名即公共客户端标识）。
pub const CLIENT_ID: &str = "qtcloud-devops-cli";
/// 设备授权申请的范围（与 qtcloud-auth CLI 一致）。
pub const SCOPE: &str = "openid records:write";
/// RFC 8628 设备码授权类型。
const DEVICE_CODE_GRANT: &str = "urn:ietf:params:oauth:grant-type:device_code";
/// 表单内容类型。
const FORM: &str = "application/x-www-form-urlencoded";
/// 单次请求超时。
pub const DEFAULT_TIMEOUT: Duration = Duration::from_secs(30);
/// 身份云冷启动（502/503/504）重试次数与间隔。
const DEFAULT_WAKE_ATTEMPTS: usize = 3;
const DEFAULT_WAKE_DELAY: Duration = Duration::from_secs(3);

/// 当前使用的身份云地址（`QTCLOUD_AUTH_BASE_URL` 优先，去尾斜杠）。
pub fn auth_base_url() -> String {
    let raw = std::env::var(AUTH_BASE_URL_ENV)
        .ok()
        .map(|s| s.trim().to_string())
        .filter(|s| !s.is_empty())
        .unwrap_or_else(|| DEFAULT_AUTH_BASE_URL.to_string());
    raw.trim_end_matches('/').to_string()
}

/// 设备授权响应（RFC 8628 §3.2）。
#[derive(Debug, Clone, Deserialize)]
pub struct DeviceAuthorization {
    pub device_code: String,
    pub user_code: String,
    pub verification_uri: String,
    #[serde(default)]
    pub verification_uri_complete: String,
    #[serde(default = "default_expires_in")]
    pub expires_in: u64,
    #[serde(default = "default_interval")]
    pub interval: u64,
}

fn default_expires_in() -> u64 {
    600
}

fn default_interval() -> u64 {
    5
}

/// 设备码轮询的三种结局。
#[derive(Debug)]
pub enum Poll {
    /// 人还没确认，接着等。
    Pending,
    /// 轮得太快，按 RFC 8628 放慢。
    SlowDown,
    /// 人确认了，给回登录态令牌。
    Granted { access_token: String },
}

/// 创建的长期令牌（明文只此一次）。
#[derive(Debug, Clone, Deserialize)]
pub struct CreatedToken {
    pub token: String,
    #[serde(default)]
    pub expires_at: Option<String>,
}

/// `/userinfo` 返回的身份信息（标准 claims 子集）。
#[derive(Debug, Clone, Deserialize, Serialize)]
pub struct UserInfo {
    #[serde(rename = "sub", default)]
    pub subject: String,
    #[serde(default)]
    pub username: String,
    #[serde(default)]
    pub preferred_username: String,
    #[serde(default)]
    pub name: String,
    #[serde(default)]
    pub nickname: String,
    #[serde(default)]
    pub email: String,
    #[serde(default)]
    pub role: String,
}

impl UserInfo {
    /// 适合展示的主体标识：preferred_username → username → name → nickname → sub。
    pub fn primary(&self) -> String {
        for candidate in [
            &self.preferred_username,
            &self.username,
            &self.name,
            &self.nickname,
            &self.subject,
        ] {
            let trimmed = candidate.trim();
            if !trimmed.is_empty() {
                return trimmed.to_string();
            }
        }
        "未命名账号".to_string()
    }

    /// 展示名（与主体标识不同才返回）。
    pub fn extra_display(&self) -> Option<String> {
        let primary = self.primary();
        for candidate in [&self.name, &self.nickname] {
            let trimmed = candidate.trim();
            if !trimmed.is_empty() && trimmed != primary {
                return Some(trimmed.to_string());
            }
        }
        None
    }
}

#[derive(Debug, Clone, Deserialize)]
pub struct TokenList {
    #[serde(default)]
    pub tokens: Vec<TokenSummary>,
}

/// 个人令牌列表项（不含明文与哈希）。
#[derive(Debug, Clone, Deserialize)]
pub struct TokenSummary {
    pub id: String,
    #[serde(default)]
    pub prefix: String,
    #[serde(default)]
    pub expires_at: Option<String>,
    #[serde(default)]
    pub revoked_at: Option<String>,
}

/// 身份云客户端。
pub struct AuthClient {
    base_url: String,
    transport: Arc<dyn Transport>,
    timeout: Duration,
    wake_attempts: usize,
    wake_delay: Duration,
    sleep_fn: Arc<dyn Fn(Duration) + Send + Sync>,
}

impl AuthClient {
    /// 按给定基址创建默认客户端（ureq 传输 + 冷启动重试）。
    pub fn new(base_url: impl Into<String>) -> Self {
        Self::with_transport(base_url, Arc::new(UreqTransport))
    }

    /// 读取 `QTCLOUD_AUTH_BASE_URL`，未配置时回退为线上网关。
    pub fn from_env() -> Self {
        Self::new(auth_base_url())
    }

    /// 注入传输层（测试用）。
    pub fn with_transport(base_url: impl Into<String>, transport: Arc<dyn Transport>) -> Self {
        Self {
            base_url: base_url.into().trim().trim_end_matches('/').to_string(),
            transport,
            timeout: DEFAULT_TIMEOUT,
            wake_attempts: DEFAULT_WAKE_ATTEMPTS,
            wake_delay: DEFAULT_WAKE_DELAY,
            sleep_fn: Arc::new(|duration| std::thread::sleep(duration)),
        }
    }

    pub fn with_timeout(mut self, timeout: Duration) -> Self {
        self.timeout = timeout;
        self
    }

    /// 冷启动重试策略（`attempts` 含首次尝试）。
    pub fn with_wake_retry(mut self, attempts: usize, delay: Duration) -> Self {
        self.wake_attempts = attempts.max(1);
        self.wake_delay = delay;
        self
    }

    /// 替换等待函数（测试用，避免真实 sleep）。
    pub fn with_sleep(mut self, sleep: impl Fn(Duration) + Send + Sync + 'static) -> Self {
        self.sleep_fn = Arc::new(sleep);
        self
    }

    pub fn base_url(&self) -> &str {
        &self.base_url
    }

    fn endpoint(&self, path: &str) -> String {
        format!(
            "{}/{}",
            self.base_url.trim_end_matches('/'),
            path.trim_start_matches('/')
        )
    }

    fn send(
        &self,
        method: &'static str,
        path: &str,
        body: Option<String>,
        content_type: Option<&str>,
        bearer: Option<&str>,
    ) -> Result<HttpResponse, AuthError> {
        let url = self.endpoint(path);
        let mut headers = Vec::new();
        if let Some(content_type) = content_type {
            headers.push(("Content-Type".to_string(), content_type.to_string()));
        }
        if let Some(token) = bearer {
            headers.push(("Authorization".to_string(), format!("Bearer {token}")));
        }
        let attempts = self.wake_attempts.max(1);
        let mut last_error: Option<AuthError> = None;
        for attempt in 0..attempts {
            if attempt > 0 {
                (self.sleep_fn)(self.wake_delay);
            }
            let req = HttpRequest {
                method,
                url: url.clone(),
                body: body.clone(),
                timeout: self.timeout,
                headers: headers.clone(),
            };
            match self.transport.send(&req) {
                Ok(resp) if matches!(resp.status, 502..=504) && attempt + 1 < attempts => {
                    last_error = Some(AuthError::Http(format!(
                        "身份云网关返回 {}（服务唤醒中）",
                        resp.status
                    )));
                }
                Ok(resp) => return Ok(resp),
                Err(message) if attempt + 1 < attempts => {
                    last_error = Some(AuthError::Http(message));
                }
                Err(message) => return Err(AuthError::Http(message)),
            }
        }
        Err(last_error.unwrap_or_else(|| AuthError::Http("请求身份云失败".to_string())))
    }

    /// 领一组设备码。
    pub fn device_authorization(
        &self,
        client_id: &str,
        scope: &str,
    ) -> Result<DeviceAuthorization, AuthError> {
        let body = form_encode(&[("client_id", client_id), ("scope", scope)]);
        let resp = self.send(
            "POST",
            "/oauth/device_authorization",
            Some(body),
            Some(FORM),
            None,
        )?;
        decode_json(resp)
    }

    /// 轮询一次令牌端点。
    pub fn poll_token(&self, device_code: &str, client_id: &str) -> Result<Poll, AuthError> {
        let body = form_encode(&[
            ("grant_type", DEVICE_CODE_GRANT),
            ("device_code", device_code),
            ("client_id", client_id),
        ]);
        let resp = self.send("POST", "/oauth/token", Some(body), Some(FORM), None)?;
        if (200..300).contains(&resp.status) {
            #[derive(Deserialize)]
            struct Token {
                access_token: String,
            }
            let token: Token =
                serde_json::from_str(&resp.body).map_err(|e| AuthError::Decode(e.to_string()))?;
            return Ok(Poll::Granted {
                access_token: token.access_token,
            });
        }
        let error = remote_error(resp.status, &resp.body);
        if let AuthError::Remote { code, .. } = &error {
            if code == "authorization_pending" {
                return Ok(Poll::Pending);
            }
            if code == "slow_down" {
                return Ok(Poll::SlowDown);
            }
        }
        Err(error)
    }

    /// 一直等到人确认为止，或短码过期。
    pub fn wait_for_token(&self, authorization: &DeviceAuthorization) -> Result<String, AuthError> {
        let deadline = Instant::now() + Duration::from_secs(authorization.expires_in.max(1));
        let mut interval = authorization.interval.max(1);
        loop {
            match self.poll_token(&authorization.device_code, CLIENT_ID)? {
                Poll::Granted { access_token } => return Ok(access_token),
                Poll::Pending => {}
                Poll::SlowDown => interval += 5,
            }
            if Instant::now() >= deadline {
                return Err(AuthError::Login(
                    "短码已过期，请重新执行 `qtcloud-devops auth login`".to_string(),
                ));
            }
            (self.sleep_fn)(Duration::from_secs(interval));
        }
    }

    /// 用登录态令牌建一个长期令牌（PAT），返回明文与到期时间（明文只此一次）。
    pub fn create_personal_token(
        &self,
        access_token: &str,
        name: &str,
        expires_in_days: u32,
    ) -> Result<CreatedToken, AuthError> {
        #[derive(Serialize)]
        struct Body<'a> {
            name: &'a str,
            expires_in_days: u32,
        }
        let body = serde_json::to_string(&Body {
            name,
            expires_in_days,
        })
        .map_err(|e| AuthError::Decode(e.to_string()))?;
        let resp = self.send(
            "POST",
            "/tokens",
            Some(body),
            Some("application/json"),
            Some(access_token),
        )?;
        decode_json(resp)
    }

    /// 当前令牌对应的账号身份。
    pub fn userinfo(&self, token: &str) -> Result<UserInfo, AuthError> {
        let resp = self.send("GET", "/userinfo", None, None, Some(token))?;
        decode_json(resp)
    }

    /// 列本人的长期令牌。
    pub fn list_tokens(&self, token: &str) -> Result<TokenList, AuthError> {
        let resp = self.send("GET", "/tokens", None, None, Some(token))?;
        decode_json(resp)
    }

    /// 撤销一个长期令牌。
    pub fn revoke_token(&self, token: &str, id: &str) -> Result<(), AuthError> {
        let path = format!("/tokens/{}", encode_component(id));
        let resp = self.send("DELETE", &path, None, None, Some(token))?;
        expect_success(resp)
    }
}

fn decode_json<T: DeserializeOwned>(resp: HttpResponse) -> Result<T, AuthError> {
    if (200..300).contains(&resp.status) {
        serde_json::from_str(&resp.body).map_err(|e| AuthError::Decode(e.to_string()))
    } else {
        Err(remote_error(resp.status, &resp.body))
    }
}

fn expect_success(resp: HttpResponse) -> Result<(), AuthError> {
    if (200..300).contains(&resp.status) {
        Ok(())
    } else {
        Err(remote_error(resp.status, &resp.body))
    }
}

/// 把身份云的非 2xx 响应翻译成 [`AuthError::Remote`]。
fn remote_error(status: u16, body: &str) -> AuthError {
    #[derive(Deserialize)]
    struct Failure {
        #[serde(default)]
        error: String,
        #[serde(default)]
        error_description: String,
        #[serde(default)]
        message: String,
    }
    if let Ok(failure) = serde_json::from_str::<Failure>(body) {
        let code = if failure.error.trim().is_empty() {
            "unknown".to_string()
        } else {
            failure.error.trim().to_string()
        };
        let description = if !failure.error_description.trim().is_empty() {
            failure.error_description.trim().to_string()
        } else if !failure.message.trim().is_empty() {
            failure.message.trim().to_string()
        } else {
            body.trim().to_string()
        };
        return AuthError::Remote {
            status,
            code,
            description,
        };
    }
    AuthError::Remote {
        status,
        code: "unknown".to_string(),
        description: body.trim().to_string(),
    }
}

fn form_encode(pairs: &[(&str, &str)]) -> String {
    pairs
        .iter()
        .map(|(key, value)| format!("{}={}", encode_component(key), encode_component(value)))
        .collect::<Vec<_>>()
        .join("&")
}

fn encode_component(raw: &str) -> String {
    let mut out = String::new();
    for byte in raw.bytes() {
        match byte {
            b'A'..=b'Z' | b'a'..=b'z' | b'0'..=b'9' | b'-' | b'.' | b'_' | b'~' => {
                out.push(byte as char)
            }
            _ => out.push_str(&format!("%{byte:02X}")),
        }
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::collections::VecDeque;
    use std::sync::Mutex;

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

        fn last_request(&self) -> HttpRequest {
            self.calls.lock().unwrap().last().cloned().unwrap()
        }

        fn call_count(&self) -> usize {
            self.calls.lock().unwrap().len()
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

    fn client(transport: Arc<ScriptedTransport>) -> AuthClient {
        AuthClient::with_transport("http://auth.test/", transport)
            .with_wake_retry(1, Duration::ZERO)
            .with_sleep(|_| {})
    }

    fn ok(body: &str) -> Result<HttpResponse, String> {
        Ok(HttpResponse {
            status: 200,
            body: body.to_string(),
        })
    }

    fn status(code: u16, body: &str) -> Result<HttpResponse, String> {
        Ok(HttpResponse {
            status: code,
            body: body.to_string(),
        })
    }

    #[test]
    fn test_form_encode_percent_encodes() {
        assert_eq!(
            form_encode(&[
                ("client_id", "qtcloud-devops-cli"),
                ("scope", "openid records:write")
            ]),
            "client_id=qtcloud-devops-cli&scope=openid%20records%3Awrite"
        );
    }

    #[test]
    fn test_device_authorization_posts_form_and_parses() {
        let t = ScriptedTransport::new(vec![ok(
            r#"{"device_code":"dc","user_code":"BCDF-GHJK","verification_uri":"https://auth/activate","verification_uri_complete":"https://auth/activate?user_code=BCDFGHJK","expires_in":600,"interval":5}"#,
        )]);
        let c = client(t.clone());
        let auth = c.device_authorization(CLIENT_ID, SCOPE).unwrap();
        assert_eq!(auth.device_code, "dc");
        assert_eq!(auth.user_code, "BCDF-GHJK");
        assert_eq!(auth.expires_in, 600);
        assert_eq!(auth.interval, 5);
        let req = t.last_request();
        assert_eq!(req.method, "POST");
        assert_eq!(req.url, "http://auth.test/oauth/device_authorization");
        assert_eq!(
            req.headers
                .iter()
                .find(|(k, _)| k == "Content-Type")
                .map(|(_, v)| v.as_str()),
            Some(FORM)
        );
        assert_eq!(
            req.body.as_deref(),
            Some("client_id=qtcloud-devops-cli&scope=openid%20records%3Awrite")
        );
        assert!(req.headers.iter().all(|(k, _)| k != "Authorization"));
    }

    #[test]
    fn test_poll_token_outcomes() {
        let t = ScriptedTransport::new(vec![
            status(400, r#"{"error":"authorization_pending"}"#),
            status(400, r#"{"error":"slow_down"}"#),
            ok(r#"{"access_token":"jwt"}"#),
        ]);
        let c = client(t.clone());
        assert!(matches!(
            c.poll_token("dc", CLIENT_ID).unwrap(),
            Poll::Pending
        ));
        assert!(matches!(
            c.poll_token("dc", CLIENT_ID).unwrap(),
            Poll::SlowDown
        ));
        match c.poll_token("dc", CLIENT_ID).unwrap() {
            Poll::Granted { access_token } => assert_eq!(access_token, "jwt"),
            other => panic!("期望 Granted，得到 {:?}", other),
        }
        let req = t.last_request();
        assert!(req
            .body
            .as_deref()
            .unwrap()
            .contains("grant_type=urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Adevice_code"));
        assert!(req
            .body
            .as_deref()
            .unwrap()
            .contains("client_id=qtcloud-devops-cli"));
    }

    #[test]
    fn test_wait_for_token_stops_on_grant_and_slow_down_increases_interval() {
        let t = ScriptedTransport::new(vec![
            status(400, r#"{"error":"slow_down"}"#),
            ok(r#"{"access_token":"jwt"}"#),
        ]);
        let sleeps = Arc::new(Mutex::new(Vec::new()));
        let sleeps_clone = sleeps.clone();
        let c = AuthClient::with_transport("http://auth.test", t)
            .with_wake_retry(1, Duration::ZERO)
            .with_sleep(move |d| sleeps_clone.lock().unwrap().push(d));
        let auth = DeviceAuthorization {
            device_code: "dc".into(),
            user_code: "code".into(),
            verification_uri: "https://auth/activate".into(),
            verification_uri_complete: String::new(),
            expires_in: 60,
            interval: 5,
        };
        assert_eq!(c.wait_for_token(&auth).unwrap(), "jwt");
        // slow_down 后 interval 变为 10 秒，只等待一次。
        assert_eq!(
            sleeps.lock().unwrap().as_slice(),
            &[Duration::from_secs(10)]
        );
    }

    #[test]
    fn test_create_personal_token_sends_json_and_bearer() {
        let t = ScriptedTransport::new(vec![ok(
            r#"{"id":"t1","name":"n","prefix":"qtpat_1234","token":"qtpat_123456789","expires_at":null}"#,
        )]);
        let c = client(t.clone());
        let created = c.create_personal_token("login-jwt", "dev", 0).unwrap();
        assert_eq!(created.token, "qtpat_123456789");
        assert_eq!(created.expires_at, None);
        let req = t.last_request();
        assert_eq!(req.method, "POST");
        assert_eq!(req.url, "http://auth.test/tokens");
        assert_eq!(
            req.headers
                .iter()
                .find(|(k, _)| k == "Authorization")
                .map(|(_, v)| v.as_str()),
            Some("Bearer login-jwt")
        );
        assert_eq!(
            req.body.as_deref(),
            Some(r#"{"name":"dev","expires_in_days":0}"#)
        );
    }

    #[test]
    fn test_userinfo_and_unauthorized_error() {
        let t = ScriptedTransport::new(vec![
            ok(
                r#"{"sub":"u1","preferred_username":"alice","name":"Alice","email":"alice@example.com","role":"admin"}"#,
            ),
            status(
                401,
                r#"{"error":"token_expired","error_description":"令牌已过期"}"#,
            ),
        ]);
        let c = client(t.clone());
        let user = c.userinfo("token").unwrap();
        assert_eq!(user.subject, "u1");
        assert_eq!(user.primary(), "alice");
        assert_eq!(user.extra_display().as_deref(), Some("Alice"));
        let err = c.userinfo("token").unwrap_err();
        match err {
            AuthError::Remote {
                status,
                code,
                description,
            } => {
                assert_eq!(status, 401);
                assert_eq!(code, "token_expired");
                assert_eq!(description, "令牌已过期");
            }
            other => panic!("期望 Remote，得到 {other:?}"),
        }
    }

    #[test]
    fn test_list_and_revoke_tokens() {
        let t = ScriptedTransport::new(vec![
            ok(
                r#"{"tokens":[{"id":"t1","prefix":"qtpat_12345678","expires_at":null,"revoked_at":null}]}"#,
            ),
            ok(""),
        ]);
        let c = client(t.clone());
        let list = c.list_tokens("token").unwrap();
        assert_eq!(list.tokens.len(), 1);
        assert_eq!(list.tokens[0].id, "t1");
        c.revoke_token("token", "t1").unwrap();
        let req = t.last_request();
        assert_eq!(req.method, "DELETE");
        assert_eq!(req.url, "http://auth.test/tokens/t1");
    }

    #[test]
    fn test_wake_retry_on_504_then_success() {
        let t = ScriptedTransport::new(vec![status(504, "Gateway Timeout"), ok(r#"{"sub":"u1"}"#)]);
        let c = AuthClient::with_transport("http://auth.test", t.clone())
            .with_wake_retry(3, Duration::ZERO)
            .with_sleep(|_| {});
        let user = c.userinfo("token").unwrap();
        assert_eq!(user.subject, "u1");
        assert_eq!(t.call_count(), 2);
    }

    #[test]
    fn test_wake_retry_exhausted_returns_http_error() {
        let t = ScriptedTransport::new(vec![
            status(504, ""),
            status(504, ""),
            status(504, ""),
            ok("unused"),
        ]);
        let c = AuthClient::with_transport("http://auth.test", t.clone())
            .with_wake_retry(3, Duration::ZERO)
            .with_sleep(|_| {});
        let err = c.userinfo("token").unwrap_err();
        assert!(
            matches!(err, AuthError::Remote { status: 504, .. }),
            "得到 {err:?}"
        );
        assert_eq!(t.call_count(), 3);
    }

    #[test]
    fn test_auth_base_url_env_override() {
        // 不依赖全局 env：仅验证默认常量与去尾斜杠逻辑由 with_transport 处理。
        let c = AuthClient::with_transport("http://a.test///", ScriptedTransport::new(vec![]));
        assert_eq!(c.base_url(), "http://a.test");
    }
}
