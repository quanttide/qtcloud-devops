package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/httpx"
)

// RequireWriteAuth 只拦截写方法（POST / PUT / PATCH / DELETE）；GET / HEAD / OPTIONS 公开。
//
// 错误体统一用 provider 的嵌套形状（httpx.Nested）：
//
//	缺少令牌 → 401 {"error":{"code":"unauthorized","message":"缺少访问令牌"}}
//	令牌无效 → 401 {"error":{"code":"invalid_token","message":"..."}}（附 WWW-Authenticate）
//	无权限   → 403 {"error":{"code":"forbidden","message":"..."}}
//	认证服务不可用 → 503 {"error":{"code":"auth_unavailable","message":"..."}}
func RequireWriteAuth(verifier Verifier) func(http.Handler) http.Handler {
	return wrapAuth(verifier, false)
}

// RequireAuth 拦截所有方法（含 GET / HEAD / OPTIONS）的请求，其余语义同 RequireWriteAuth。
// 用于按次计费的读端点（如 LLM 生成的 ROADMAP/TODO Markdown）。
func RequireAuth(verifier Verifier) func(http.Handler) http.Handler {
	return wrapAuth(verifier, true)
}

func wrapAuth(verifier Verifier, allMethods bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if verifier == nil || (!allMethods && isSafeMethod(r.Method)) {
				next.ServeHTTP(w, r)
				return
			}
			authenticated, ok := EnsureAuth(verifier, w, r)
			if !ok {
				return
			}
			next.ServeHTTP(w, authenticated)
		})
	}
}

// EnsureAuth 校验请求的 Bearer 令牌并把身份注入请求上下文；失败时已写响应。
// verifier 为 nil 表示鉴权未启用，直接放行。
func EnsureAuth(verifier Verifier, w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	if verifier == nil {
		return r, true
	}
	token := bearerToken(r.Header.Get("Authorization"))
	if token == "" {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "缺少访问令牌")
		return nil, false
	}
	identity, err := verifier.Verify(r.Context(), token)
	if err != nil {
		var verifyErr *VerifyError
		if errors.As(err, &verifyErr) {
			switch verifyErr.Kind {
			case KindForbidden:
				writeAuthError(w, http.StatusForbidden, "forbidden", verifyErr.Message)
			case KindUnavailable:
				writeAuthError(w, http.StatusServiceUnavailable, "auth_unavailable", verifyErr.Message)
			default:
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
				writeAuthError(w, http.StatusUnauthorized, "invalid_token", verifyErr.Message)
			}
			return nil, false
		}
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		writeAuthError(w, http.StatusUnauthorized, "invalid_token", "令牌无效或已过期")
		return nil, false
	}
	return r.WithContext(WithIdentity(r.Context(), identity)), true
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	return false
}

func bearerToken(header string) string {
	header = strings.TrimSpace(header)
	if len(header) < 7 || !strings.EqualFold(header[:6], "bearer") || header[6] != ' ' {
		return ""
	}
	return strings.TrimSpace(header[7:])
}

func writeAuthError(w http.ResponseWriter, status int, code, message string) {
	httpx.WriteError(w, httpx.Nested, status, code, message)
}
