package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// VerifyErrorKind 区分令牌校验失败的语义。
type VerifyErrorKind int

const (
	// KindInvalidToken 令牌缺失 / 无效 / 过期 / 已撤销（映射 401）。
	KindInvalidToken VerifyErrorKind = iota + 1
	// KindForbidden 令牌有效但无权限（映射 403）。
	KindForbidden
	// KindUnavailable 认证服务不可用（映射 503）。
	KindUnavailable
)

// VerifyError 是令牌校验失败的错误。
type VerifyError struct {
	Kind    VerifyErrorKind
	Message string
}

func (e *VerifyError) Error() string { return e.Message }

// Verifier 校验访问令牌并返回调用者身份。
type Verifier interface {
	Verify(ctx context.Context, token string) (Identity, error)
}

// UserInfoVerifier 通过 qtcloud-auth 的 GET /userinfo 校验令牌。
//
// 过渡实现：qtcloud-auth provider v0.2.0 Phase 6/7 的 /oauth/introspect 与
// RFC 9068 / JWKS 尚未发布，当前唯一可用的服务端令牌校验入口是 /userinfo
// （登录态 JWT 与长期令牌 PAT 都走同一鉴权中间件）。
// 校验成功的身份按令牌哈希缓存，避免每次写请求都打身份云。
type UserInfoVerifier struct {
	url      string
	client   *http.Client
	cacheTTL time.Duration
	now      func() time.Time

	mu    sync.Mutex
	cache map[string]cachedIdentity
}

type cachedIdentity struct {
	identity Identity
	expires  time.Time
}

// NewUserInfoVerifier 按身份云基址构造校验器；timeout 为单次请求超时，
// cacheTTL 为成功校验结果缓存时长（<=0 关闭缓存）。
func NewUserInfoVerifier(issuer string, timeout, cacheTTL time.Duration) *UserInfoVerifier {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if cacheTTL < 0 {
		cacheTTL = 0
	}
	return &UserInfoVerifier{
		url:      strings.TrimRight(issuer, "/") + "/userinfo",
		client:   &http.Client{Timeout: timeout},
		cacheTTL: cacheTTL,
		now:      func() time.Time { return time.Now() },
		cache:    make(map[string]cachedIdentity),
	}
}

// Verify 调用 /userinfo 校验令牌，返回调用者身份。
func (v *UserInfoVerifier) Verify(ctx context.Context, token string) (Identity, error) {
	if strings.TrimSpace(token) == "" {
		return Identity{}, &VerifyError{Kind: KindInvalidToken, Message: "缺少访问令牌"}
	}
	key := cacheKey(token)
	if id, ok := v.cached(key); ok {
		return id, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.url, nil)
	if err != nil {
		return Identity{}, &VerifyError{Kind: KindUnavailable, Message: "认证服务不可用，请稍后重试"}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := v.client.Do(req)
	if err != nil {
		return Identity{}, &VerifyError{Kind: KindUnavailable, Message: "认证服务不可用，请稍后重试"}
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	switch resp.StatusCode {
	case http.StatusOK:
		id, err := decodeIdentity(body)
		if err != nil {
			return Identity{}, err
		}
		v.store(key, id)
		return id, nil
	case http.StatusUnauthorized:
		return Identity{}, &VerifyError{Kind: KindInvalidToken, Message: unauthorizedMessage(body)}
	case http.StatusForbidden:
		return Identity{}, &VerifyError{Kind: KindForbidden, Message: forbiddenMessage(body)}
	default:
		return Identity{}, &VerifyError{Kind: KindUnavailable, Message: "认证服务暂不可用，请稍后重试"}
	}
}

type userInfoResponse struct {
	Subject           string `json:"sub"`
	Username          string `json:"username"`
	PreferredUsername string `json:"preferred_username"`
	Name              string `json:"name"`
	Nickname          string `json:"nickname"`
	Email             string `json:"email"`
	Role              string `json:"role"`
	IsActive          *bool  `json:"is_active"`
}

func decodeIdentity(body []byte) (Identity, error) {
	var u userInfoResponse
	if err := json.Unmarshal(body, &u); err != nil {
		return Identity{}, &VerifyError{Kind: KindUnavailable, Message: "认证服务返回了无法解析的响应"}
	}
	if strings.TrimSpace(u.Subject) == "" {
		return Identity{}, &VerifyError{Kind: KindInvalidToken, Message: "令牌无效或已过期"}
	}
	if u.IsActive != nil && !*u.IsActive {
		return Identity{}, &VerifyError{Kind: KindForbidden, Message: "账号已停用"}
	}
	name := u.Name
	if name == "" {
		name = u.Nickname
	}
	return Identity{
		Subject:           u.Subject,
		Username:          u.Username,
		PreferredUsername: u.PreferredUsername,
		Name:              name,
		Email:             u.Email,
		Role:              u.Role,
	}, nil
}

type oauthErrorBody struct {
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
	Message          string `json:"message"`
}

func unauthorizedMessage(body []byte) string {
	var payload oauthErrorBody
	_ = json.Unmarshal(body, &payload)
	switch payload.Error {
	case "token_expired":
		return "令牌已过期，请重新登录"
	case "token_revoked":
		return "令牌已撤销，请重新登录"
	case "account_disabled":
		return "账号已停用"
	}
	if desc := strings.TrimSpace(payload.ErrorDescription); desc != "" {
		return desc
	}
	if msg := strings.TrimSpace(payload.Message); msg != "" {
		return msg
	}
	return "令牌无效或已过期"
}

func forbiddenMessage(body []byte) string {
	var payload oauthErrorBody
	_ = json.Unmarshal(body, &payload)
	if desc := strings.TrimSpace(payload.ErrorDescription); desc != "" {
		return desc
	}
	if msg := strings.TrimSpace(payload.Message); msg != "" {
		return msg
	}
	return "无权执行该操作"
}

func cacheKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (v *UserInfoVerifier) cached(key string) (Identity, bool) {
	if v.cacheTTL <= 0 {
		return Identity{}, false
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	entry, ok := v.cache[key]
	if !ok {
		return Identity{}, false
	}
	if v.now().After(entry.expires) {
		delete(v.cache, key)
		return Identity{}, false
	}
	return entry.identity, true
}

func (v *UserInfoVerifier) store(key string, id Identity) {
	if v.cacheTTL <= 0 {
		return
	}
	now := v.now()
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.cache) > 1024 {
		for k, e := range v.cache {
			if now.After(e.expires) {
				delete(v.cache, k)
			}
		}
	}
	v.cache[key] = cachedIdentity{identity: id, expires: now.Add(v.cacheTTL)}
}
