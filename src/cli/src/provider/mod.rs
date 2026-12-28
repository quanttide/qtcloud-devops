//! Provider HTTP 客户端底座。
//!
//! - 基址来自 `QTCLOUD_DEVOPS_API_BASE_URL`，未配置时用线上网关；
//! - 统一超时、4xx/5xx 错误映射与 JSON 编解码；
//! - 仅对 `GET`（幂等读）在 502/503/504 与网络错误时自动重试（指数退避）；
//!   写请求不自动重试：网关 504 超时但 FC 可能已处理完成，重试会造成重复写入（实测 504 重试会重复创建条目）；
//! - 传输层通过 [`Transport`] 注入，单元测试用假传输离线覆盖重试与错误路径。

use serde::de::DeserializeOwned;
use serde::Serialize;
use std::fmt;
use std::sync::Arc;
use std::time::Duration;

/// provider 基址环境变量。
pub const BASE_URL_ENV: &str = "QTCLOUD_DEVOPS_API_BASE_URL";
/// 线上网关基址（未配置环境变量时的默认值）。
pub const DEFAULT_BASE_URL: &str = "https://api.quanttide.com/qtcloud-devops";
/// 单次请求超时。
pub const DEFAULT_TIMEOUT: Duration = Duration::from_secs(30);
/// 最大尝试次数（含首次）。
///
/// 网关 / FC 冷启动的 504 会持续到实例就绪（实测约 9–12 秒窗口内反复 504），
/// 因此用较密集的 12 次尝试覆盖该窗口。
pub const DEFAULT_MAX_ATTEMPTS: usize = 12;
/// 首次重试等待（之后指数退避）。
pub const DEFAULT_RETRY_DELAY: Duration = Duration::from_millis(250);
/// 重试等待上限（封顶后保持固定间隔，以便在冷启动窗口内多试几次）。
pub const MAX_RETRY_DELAY: Duration = Duration::from_millis(500);

/// 一次 HTTP 请求。
#[derive(Debug, Clone)]
pub struct HttpRequest {
    pub method: &'static str,
    pub url: String,
    pub body: Option<String>,
    pub timeout: Duration,
    /// 附加请求头（如 `Authorization` / `Content-Type`）。
    pub headers: Vec<(String, String)>,
}

/// 一次 HTTP 响应（任意状态码）。
#[derive(Debug, Clone)]
pub struct HttpResponse {
    pub status: u16,
    pub body: String,
}

/// 传输层抽象：默认真实实现是 [`UreqTransport`]，测试可注入假实现。
pub trait Transport: Send + Sync {
    fn send(&self, req: &HttpRequest) -> Result<HttpResponse, String>;
}

/// 基于 ureq 的默认传输。
pub struct UreqTransport;

impl Transport for UreqTransport {
    fn send(&self, req: &HttpRequest) -> Result<HttpResponse, String> {
        let agent = ureq::AgentBuilder::new().timeout(req.timeout).build();
        let mut call = agent.request(req.method, &req.url);
        let mut has_content_type = false;
        for (name, value) in &req.headers {
            if name.eq_ignore_ascii_case("content-type") {
                has_content_type = true;
            }
            call = call.set(name, value);
        }
        if req.body.is_some() && !has_content_type {
            call = call.set("Content-Type", "application/json");
        }
        let result = match &req.body {
            Some(body) => call.send_string(body),
            None => call.call(),
        };
        match result {
            Ok(resp) => {
                let status = resp.status();
                let body = resp.into_string().map_err(|e| e.to_string())?;
                Ok(HttpResponse { status, body })
            }
            Err(ureq::Error::Status(status, resp)) => {
                let body = resp.into_string().unwrap_or_default();
                Ok(HttpResponse { status, body })
            }
            Err(e) => Err(e.to_string()),
        }
    }
}

/// 重试策略：`max_attempts` 含首次尝试；`delay` 为首轮等待，之后按 2 的幂退避。
#[derive(Debug, Clone, Copy)]
pub struct RetryPolicy {
    pub max_attempts: usize,
    pub delay: Duration,
}

impl Default for RetryPolicy {
    fn default() -> Self {
        Self {
            max_attempts: DEFAULT_MAX_ATTEMPTS,
            delay: DEFAULT_RETRY_DELAY,
        }
    }
}

/// provider 调用错误。
#[derive(Debug, Clone)]
pub enum ProviderError {
    /// 无法连接 / 超时（已耗尽重试）。
    Unreachable { base_url: String, message: String },
    /// provider 返回了非 2xx 状态码。
    Http { status: u16, body: String },
    /// 响应体不是合法 JSON 或无法解码。
    Decode(String),
    /// 请求体无法序列化。
    Encode(String),
}

impl ProviderError {
    /// HTTP 状态码（仅 [`ProviderError::Http`]）。
    pub fn status(&self) -> Option<u16> {
        match self {
            Self::Http { status, .. } => Some(*status),
            _ => None,
        }
    }

    pub fn is_not_found(&self) -> bool {
        self.status() == Some(404)
    }

    /// 解析 provider 嵌套错误体 `{"error":{"code","message"}}`。
    pub fn nested_error(&self) -> Option<(String, String)> {
        let Self::Http { body, .. } = self else {
            return None;
        };
        let value: serde_json::Value = serde_json::from_str(body).ok()?;
        let error = value.get("error")?;
        let code = error.get("code")?.as_str()?.to_string();
        let message = error.get("message")?.as_str()?.to_string();
        Some((code, message))
    }

    /// provider 原始错误 JSON（`--json` 场景原样写到 stderr）。
    pub fn error_body_json(&self) -> Option<&str> {
        match self {
            Self::Http { body, .. } if body.trim_start().starts_with('{') => Some(body),
            _ => None,
        }
    }
}

impl fmt::Display for ProviderError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::Unreachable { base_url, message } => {
                write!(f, "{} 无法连接（{}）", base_url, message)
            }
            Self::Http { status, body } => {
                let detail = match self.nested_error() {
                    Some((code, message)) => {
                        format!("provider 返回 {}（{}）：{}", status, code, message)
                    }
                    None => {
                        let detail = body.trim();
                        if detail.is_empty() {
                            format!("provider 返回 {}", status)
                        } else {
                            format!("provider 返回 {}：{}", status, detail)
                        }
                    }
                };
                write!(f, "{}", detail)?;
                // 401/403 在文本模式提示先登录；`--json` 由调用方原样输出 provider 错误体。
                if matches!(*status, 401 | 403) {
                    write!(
                        f,
                        "；请先执行 `qtcloud-devops auth login`（或设置 QTCLOUD_DEVOPS_TOKEN）"
                    )?;
                }
                Ok(())
            }
            Self::Decode(message) => write!(f, "provider 响应解析失败：{}", message),
            Self::Encode(message) => write!(f, "请求编码失败：{}", message),
        }
    }
}

impl std::error::Error for ProviderError {}

/// provider 客户端。
#[derive(Clone)]
pub struct ProviderClient {
    base_url: String,
    transport: Arc<dyn Transport>,
    retry: RetryPolicy,
    timeout: Duration,
    /// 访问令牌；由 `from_env` 按 `QTCLOUD_DEVOPS_TOKEN` → 本地凭据自动解析。
    token: Option<String>,
}

impl ProviderClient {
    /// 按给定基址创建默认客户端（ureq 传输 + 默认重试）。
    pub fn new(base_url: impl Into<String>) -> Self {
        Self::with_transport(
            base_url,
            Arc::new(UreqTransport),
            RetryPolicy::default(),
            DEFAULT_TIMEOUT,
        )
    }

    /// 读取 `QTCLOUD_DEVOPS_API_BASE_URL`，未配置时回退为线上网关；
    /// 同时按 `QTCLOUD_DEVOPS_TOKEN` → 本地凭据解析访问令牌。
    pub fn from_env() -> Self {
        let base = env_base_url().unwrap_or_else(|| DEFAULT_BASE_URL.to_string());
        Self::new(base).with_optional_token(crate::auth::resolve_token_silent())
    }

    /// 仅在显式配置了 `QTCLOUD_DEVOPS_API_BASE_URL` 时返回客户端。
    ///
    /// 用于「未配置 provider 时不发起网络请求」的离线场景（如 `contract::load` 的本地降级）。
    pub fn from_env_if_configured() -> Option<Self> {
        env_base_url()
            .map(|base| Self::new(base).with_optional_token(crate::auth::resolve_token_silent()))
    }

    /// 注入传输层与重试策略（测试用）。
    pub fn with_transport(
        base_url: impl Into<String>,
        transport: Arc<dyn Transport>,
        retry: RetryPolicy,
        timeout: Duration,
    ) -> Self {
        Self {
            base_url: normalize_base_url(&base_url.into()),
            transport,
            retry,
            timeout,
            token: None,
        }
    }

    /// 显式注入访问令牌（测试或自定义凭证）。
    pub fn with_token(mut self, token: impl Into<String>) -> Self {
        self.token = Some(token.into());
        self
    }

    /// 注入可选访问令牌。
    pub fn with_optional_token(mut self, token: Option<String>) -> Self {
        self.token = token;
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

    fn request(
        &self,
        method: &'static str,
        path: &str,
        body: Option<&str>,
    ) -> Result<String, ProviderError> {
        let url = self.endpoint(path);
        let mut headers = Vec::new();
        if let Some(token) = self.token.as_deref() {
            headers.push(("Authorization".to_string(), format!("Bearer {}", token)));
        }
        let req = HttpRequest {
            method,
            url,
            body: body.map(str::to_string),
            timeout: self.timeout,
            headers,
        };
        let attempts = self.retry.max_attempts.max(1);
        // 只有幂等读（GET）才自动重试：网关 504 超时后 FC 仍可能继续处理并写入，
        // 写请求重试会造成重复提交（如重复创建 plan 条目）。
        let auto_retry = method == "GET";
        let mut last_error: Option<ProviderError> = None;
        for attempt in 0..attempts {
            if attempt > 0 {
                let factor = 1u32 << (attempt - 1).min(6);
                let delay = self.retry.delay.saturating_mul(factor).min(MAX_RETRY_DELAY);
                if !delay.is_zero() {
                    std::thread::sleep(delay);
                }
            }
            match self.transport.send(&req) {
                Ok(resp) => {
                    if (200..300).contains(&resp.status) {
                        return Ok(resp.body);
                    }
                    let retryable = auto_retry && matches!(resp.status, 502..=504);
                    let error = ProviderError::Http {
                        status: resp.status,
                        body: resp.body,
                    };
                    if retryable && attempt + 1 < attempts {
                        last_error = Some(error);
                        continue;
                    }
                    return Err(error);
                }
                Err(message) => {
                    let error = ProviderError::Unreachable {
                        base_url: self.base_url.clone(),
                        message,
                    };
                    if auto_retry && attempt + 1 < attempts {
                        last_error = Some(error);
                        continue;
                    }
                    return Err(error);
                }
            }
        }
        Err(last_error.unwrap_or_else(|| ProviderError::Unreachable {
            base_url: self.base_url.clone(),
            message: "重试耗尽".into(),
        }))
    }

    pub fn get(&self, path: &str) -> Result<String, ProviderError> {
        self.request("GET", path, None)
    }

    pub fn post(&self, path: &str, body: &impl Serialize) -> Result<String, ProviderError> {
        let encoded =
            serde_json::to_string(body).map_err(|e| ProviderError::Encode(e.to_string()))?;
        self.request("POST", path, Some(&encoded))
    }

    pub fn patch(&self, path: &str, body: &impl Serialize) -> Result<String, ProviderError> {
        let encoded =
            serde_json::to_string(body).map_err(|e| ProviderError::Encode(e.to_string()))?;
        self.request("PATCH", path, Some(&encoded))
    }

    pub fn put(&self, path: &str, body: &impl Serialize) -> Result<String, ProviderError> {
        let encoded =
            serde_json::to_string(body).map_err(|e| ProviderError::Encode(e.to_string()))?;
        self.request("PUT", path, Some(&encoded))
    }

    pub fn delete(&self, path: &str) -> Result<String, ProviderError> {
        self.request("DELETE", path, None)
    }

    pub fn get_json<T: DeserializeOwned>(&self, path: &str) -> Result<T, ProviderError> {
        decode_body(&self.get(path)?)
    }

    pub fn post_json<T: DeserializeOwned>(
        &self,
        path: &str,
        body: &impl Serialize,
    ) -> Result<T, ProviderError> {
        decode_body(&self.post(path, body)?)
    }

    pub fn patch_json<T: DeserializeOwned>(
        &self,
        path: &str,
        body: &impl Serialize,
    ) -> Result<T, ProviderError> {
        decode_body(&self.patch(path, body)?)
    }

    pub fn put_json<T: DeserializeOwned>(
        &self,
        path: &str,
        body: &impl Serialize,
    ) -> Result<T, ProviderError> {
        decode_body(&self.put(path, body)?)
    }
}

fn decode_body<T: DeserializeOwned>(body: &str) -> Result<T, ProviderError> {
    serde_json::from_str(body).map_err(|e| ProviderError::Decode(e.to_string()))
}

/// 读取 `QTCLOUD_DEVOPS_API_BASE_URL`（空串视为未配置）。
pub fn env_base_url() -> Option<String> {
    std::env::var(BASE_URL_ENV)
        .ok()
        .map(|s| s.trim().to_string())
        .filter(|s| !s.is_empty())
}

/// 规范化基址：去掉尾部 `/`，缺协议时补 `http://`。
pub fn normalize_base_url(raw: &str) -> String {
    let trimmed = raw.trim().trim_end_matches('/');
    if trimmed.starts_with("http://") || trimmed.starts_with("https://") {
        trimmed.to_string()
    } else {
        format!("http://{}", trimmed)
    }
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

        fn call_count(&self) -> usize {
            self.calls.lock().unwrap().len()
        }

        fn last_request(&self) -> HttpRequest {
            self.calls.lock().unwrap().last().cloned().unwrap()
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

    fn client(transport: Arc<ScriptedTransport>) -> ProviderClient {
        ProviderClient::with_transport(
            "http://provider.test",
            transport,
            RetryPolicy {
                max_attempts: 3,
                delay: Duration::ZERO,
            },
            Duration::from_secs(1),
        )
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
    fn test_normalize_base_url() {
        assert_eq!(
            normalize_base_url("https://api.quanttide.com/qtcloud-devops/"),
            "https://api.quanttide.com/qtcloud-devops"
        );
        assert_eq!(
            normalize_base_url("localhost:8080"),
            "http://localhost:8080"
        );
        assert_eq!(normalize_base_url(" http://a/b/ "), "http://a/b");
    }

    #[test]
    fn test_get_joins_base_url_and_path() {
        let t = ScriptedTransport::new(vec![ok("{\"ok\":true}")]);
        let c = client(t.clone());
        let body = c.get("/repos/qtcloud-devops/scopes/cli/plans").unwrap();
        assert_eq!(body, "{\"ok\":true}");
        let req = t.last_request();
        assert_eq!(req.method, "GET");
        assert_eq!(
            req.url,
            "http://provider.test/repos/qtcloud-devops/scopes/cli/plans"
        );
        assert!(req.body.is_none());
    }

    #[test]
    fn test_retry_on_504_then_success() {
        let t = ScriptedTransport::new(vec![status(504, "Gateway Timeout"), ok("done")]);
        let c = client(t.clone());
        assert_eq!(c.get("/contract").unwrap(), "done");
        assert_eq!(t.call_count(), 2);
    }

    #[test]
    fn test_retry_on_transport_error_then_success() {
        let t = ScriptedTransport::new(vec![Err("connection reset".into()), ok("done")]);
        let c = client(t.clone());
        assert_eq!(c.get("/contract").unwrap(), "done");
        assert_eq!(t.call_count(), 2);
    }

    #[test]
    fn test_504_retries_exhausted_returns_http_error() {
        let t = ScriptedTransport::new(vec![
            status(504, ""),
            status(504, ""),
            status(504, ""),
            ok("never reached"),
        ]);
        let c = client(t.clone());
        let err = c.get("/contract").unwrap_err();
        assert_eq!(err.status(), Some(504));
        assert_eq!(t.call_count(), 3);
    }

    #[test]
    fn test_unreachable_retries_exhausted() {
        let t = ScriptedTransport::new(vec![
            Err("timeout".into()),
            Err("timeout".into()),
            Err("timeout".into()),
        ]);
        let c = client(t.clone());
        let err = c.get("/contract").unwrap_err();
        assert!(matches!(err, ProviderError::Unreachable { .. }));
        assert!(err.to_string().contains("无法连接"));
        assert_eq!(t.call_count(), 3);
    }

    #[test]
    fn test_post_504_is_not_retried() {
        // 网关 504 超时后 FC 可能已处理完成，写请求重试会重复提交，因此不自动重试。
        let t = ScriptedTransport::new(vec![status(504, "Gateway Timeout"), ok("second")]);
        let c = client(t.clone());
        let err = c
            .post(
                "/repos/r/scopes/s/versions/v1/plan/items",
                &serde_json::json!({"title": "x"}),
            )
            .unwrap_err();
        assert_eq!(err.status(), Some(504));
        assert_eq!(t.call_count(), 1);
    }

    #[test]
    fn test_patch_and_delete_are_not_retried_on_504() {
        let t = ScriptedTransport::new(vec![status(504, ""), status(504, ""), ok("unused")]);
        let c = client(t.clone());
        assert!(c
            .patch("/plan/items/1", &serde_json::json!({"done": true}))
            .is_err());
        assert!(c.delete("/plan").is_err());
        assert_eq!(t.call_count(), 2);
    }

    #[test]
    fn test_404_is_not_retried_and_parses_nested_error() {
        let t = ScriptedTransport::new(vec![status(
            404,
            "{\"error\":{\"code\":\"not_found\",\"message\":\"plan 不存在\"}}",
        )]);
        let c = client(t.clone());
        let err = c
            .get("/repos/qtcloud-devops/scopes/cli/versions/v1/plan")
            .unwrap_err();
        assert!(err.is_not_found());
        assert_eq!(t.call_count(), 1);
        assert_eq!(
            err.nested_error(),
            Some(("not_found".to_string(), "plan 不存在".to_string()))
        );
        let msg = err.to_string();
        assert!(msg.contains("404"));
        assert!(msg.contains("plan 不存在"));
        assert!(err.error_body_json().unwrap().contains("\"error\""));
    }

    #[test]
    fn test_post_serializes_json_body() {
        let t = ScriptedTransport::new(vec![ok("{\"created\":true}")]);
        let c = client(t.clone());
        let body = c
            .post(
                "/repos/r/scopes/s/versions/v1/plan/items",
                &serde_json::json!({"title": "x"}),
            )
            .unwrap();
        assert_eq!(body, "{\"created\":true}");
        let req = t.last_request();
        assert_eq!(req.method, "POST");
        assert_eq!(req.body.as_deref(), Some("{\"title\":\"x\"}"));
    }

    #[test]
    fn test_put_serializes_body_and_no_retry_on_504() {
        let t = ScriptedTransport::new(vec![status(504, ""), ok("second")]);
        let c = client(t.clone());
        let err = c
            .put(
                "/repos/r/scopes/s/versions/v1/artifact",
                &serde_json::json!({"artifacts": []}),
            )
            .unwrap_err();
        assert_eq!(err.status(), Some(504));
        assert_eq!(t.call_count(), 1);
        assert_eq!(t.last_request().method, "PUT");
        assert_eq!(t.last_request().body.as_deref(), Some("{\"artifacts\":[]}"));
    }

    #[test]
    fn test_patch_and_delete_methods() {
        let t = ScriptedTransport::new(vec![ok("{}"), ok("")]);
        let c = client(t.clone());
        c.patch("/plan/items/1", &serde_json::json!({"done": true}))
            .unwrap();
        assert_eq!(t.last_request().method, "PATCH");
        let body = c.delete("/plan").unwrap();
        assert_eq!(body, "");
        assert_eq!(t.last_request().method, "DELETE");
    }

    #[test]
    fn test_get_json_decodes_and_reports_parse_errors() {
        let t = ScriptedTransport::new(vec![ok("[{\"version\":\"v0.1.0\"}]"), ok("not-json")]);
        let c = client(t.clone());
        let parsed: Vec<serde_json::Value> = c.get_json("/plans").unwrap();
        assert_eq!(parsed[0]["version"], "v0.1.0");
        let err = c.get_json::<serde_json::Value>("/plan").unwrap_err();
        assert!(matches!(err, ProviderError::Decode(_)));
    }

    #[test]
    fn test_request_includes_bearer_token_when_set() {
        let t = ScriptedTransport::new(vec![ok("{}")]);
        let c = client(t.clone()).with_token("qtpat_test");
        c.get("/contract").unwrap();
        let req = t.last_request();
        assert!(req
            .headers
            .iter()
            .any(|(k, v)| k == "Authorization" && v == "Bearer qtpat_test"));
    }

    #[test]
    fn test_request_has_no_auth_header_without_token() {
        let t = ScriptedTransport::new(vec![ok("{}")]);
        let c = client(t.clone());
        c.get("/contract").unwrap();
        let req = t.last_request();
        assert!(req.headers.iter().all(|(k, _)| k != "Authorization"));
    }

    #[test]
    fn test_401_and_403_display_login_hint() {
        for status in [401, 403] {
            let err = ProviderError::Http {
                status,
                body: "{\"error\":{\"code\":\"invalid_token\",\"message\":\"令牌已过期\"}}".into(),
            };
            let message = err.to_string();
            assert!(message.contains("令牌已过期"), "{message}");
            assert!(message.contains("auth login"), "{message}");
        }
        let other = ProviderError::Http {
            status: 404,
            body: "{\"error\":{\"code\":\"not_found\",\"message\":\"x\"}}".into(),
        };
        assert!(!other.to_string().contains("auth login"));
    }

    #[test]
    fn test_post_401_is_not_retried_and_keeps_json_body() {
        let t = ScriptedTransport::new(vec![
            status(
                401,
                "{\"error\":{\"code\":\"invalid_token\",\"message\":\"令牌已过期\"}}",
            ),
            ok("second"),
        ]);
        let c = client(t.clone());
        let err = c
            .post(
                "/repos/r/scopes/s/versions/v1/plan/items",
                &serde_json::json!({"title": "x"}),
            )
            .unwrap_err();
        assert_eq!(err.status(), Some(401));
        assert_eq!(t.call_count(), 1);
        assert!(err.error_body_json().unwrap().contains("invalid_token"));
        assert!(err.to_string().contains("auth login"));
    }
}
