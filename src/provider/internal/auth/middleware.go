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
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isSafeMethod(r.Method) || verifier == nil {
				next.ServeHTTP(w, r)
				return
			}
			token := bearerToken(r.Header.Get("Authorization"))
			if token == "" {
				w.Header().Set("WWW-Authenticate", "Bearer")
				writeAuthError(w, http.StatusUnauthorized, "unauthorized", "缺少访问令牌")
				return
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
					return
				}
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
				writeAuthError(w, http.StatusUnauthorized, "invalid_token", "令牌无效或已过期")
				return
			}
			ctx := WithIdentity(r.Context(), identity)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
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
