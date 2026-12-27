package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeVerifier struct {
	identity Identity
	err      error
	calls    int
	last     string
}

func (f *fakeVerifier) Verify(_ context.Context, token string) (Identity, error) {
	f.calls++
	f.last = token
	return f.identity, f.err
}

func serveWithAuth(v Verifier, method, header string, nextCalled *bool) *httptest.ResponseRecorder {
	h := RequireWriteAuth(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*nextCalled = true
		id, ok := IdentityFrom(r)
		if !ok {
			http.Error(w, "missing identity", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(id.ReportedBy()))
	}))
	req := httptest.NewRequest(method, "/repos/r/scopes/s/versions/v1/plan", nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeAuthError(t *testing.T, rec *httptest.ResponseRecorder) (code, message string) {
	t.Helper()
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("错误响应不是合法 JSON: %v（body: %s）", err, rec.Body.String())
	}
	return body.Error.Code, body.Error.Message
}

func TestRequireWriteAuthAllowsSafeMethods(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		var called bool
		v := &fakeVerifier{}
		rec := serveWithAuth(v, method, "", &called)
		if !called || rec.Code != http.StatusInternalServerError {
			// next 被调用（无身份时 handler 自己回 500），鉴权未拦截即可。
			if !called {
				t.Errorf("%s 不应被鉴权拦截", method)
			}
		}
		if v.calls != 0 {
			t.Errorf("%s 不应调用校验器", method)
		}
	}
}

func TestRequireWriteAuthRejectsMissingToken(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		var called bool
		v := &fakeVerifier{}
		rec := serveWithAuth(v, method, "", &called)
		if called {
			t.Fatalf("%s 无令牌不应进入处理函数", method)
		}
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s 状态码 = %d, 期望 401", method, rec.Code)
		}
		if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
			t.Errorf("%s WWW-Authenticate = %q, 期望 Bearer", method, got)
		}
		code, message := decodeAuthError(t, rec)
		if code != "unauthorized" || message != "缺少访问令牌" {
			t.Errorf("%s 错误体 = %s / %s", method, code, message)
		}
		if v.calls != 0 {
			t.Errorf("%s 不应调用校验器", method)
		}
	}
}

func TestRequireWriteAuthTreatsWrongSchemeAsMissing(t *testing.T) {
	var called bool
	rec := serveWithAuth(&fakeVerifier{}, http.MethodPost, "Basic abc", &called)
	if called || rec.Code != http.StatusUnauthorized {
		t.Fatalf("Basic 认证头应被当作缺少令牌，code=%d called=%v", rec.Code, called)
	}
	code, _ := decodeAuthError(t, rec)
	if code != "unauthorized" {
		t.Errorf("code = %q, 期望 unauthorized", code)
	}
}

func TestRequireWriteAuthAcceptsLowercaseBearer(t *testing.T) {
	var called bool
	v := &fakeVerifier{identity: Identity{Subject: "u1", PreferredUsername: "alice"}}
	rec := serveWithAuth(v, http.MethodPost, "bearer good-token", &called)
	if !called || rec.Code != http.StatusOK {
		t.Fatalf("小写 bearer 应生效，code=%d called=%v body=%s", rec.Code, called, rec.Body.String())
	}
	if v.last != "good-token" {
		t.Errorf("传给校验器的令牌 = %q", v.last)
	}
}

func TestRequireWriteAuthInvalidToken(t *testing.T) {
	var called bool
	v := &fakeVerifier{err: &VerifyError{Kind: KindInvalidToken, Message: "令牌已过期，请重新登录"}}
	rec := serveWithAuth(v, http.MethodPost, "Bearer bad", &called)
	if called || rec.Code != http.StatusUnauthorized {
		t.Fatalf("无效令牌不应进入处理函数，code=%d called=%v", rec.Code, called)
	}
	if got := rec.Header().Get("WWW-Authenticate"); got != `Bearer error="invalid_token"` {
		t.Errorf("WWW-Authenticate = %q", got)
	}
	code, message := decodeAuthError(t, rec)
	if code != "invalid_token" || message != "令牌已过期，请重新登录" {
		t.Errorf("错误体 = %s / %s", code, message)
	}
}

func TestRequireWriteAuthForbidden(t *testing.T) {
	var called bool
	v := &fakeVerifier{err: &VerifyError{Kind: KindForbidden, Message: "缺少写入权限"}}
	rec := serveWithAuth(v, http.MethodPost, "Bearer good", &called)
	if called || rec.Code != http.StatusForbidden {
		t.Fatalf("无权限不应进入处理函数，code=%d called=%v", rec.Code, called)
	}
	code, message := decodeAuthError(t, rec)
	if code != "forbidden" || message != "缺少写入权限" {
		t.Errorf("错误体 = %s / %s", code, message)
	}
}

func TestRequireWriteAuthUnavailable(t *testing.T) {
	var called bool
	v := &fakeVerifier{err: &VerifyError{Kind: KindUnavailable, Message: "认证服务不可用，请稍后重试"}}
	rec := serveWithAuth(v, http.MethodPost, "Bearer good", &called)
	if called || rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("认证服务不可用时不应放行，code=%d called=%v", rec.Code, called)
	}
	code, _ := decodeAuthError(t, rec)
	if code != "auth_unavailable" {
		t.Errorf("code = %q, 期望 auth_unavailable", code)
	}
}

func TestRequireWriteAuthInjectsIdentity(t *testing.T) {
	var called bool
	v := &fakeVerifier{identity: Identity{Subject: "u1", PreferredUsername: "alice"}}
	rec := serveWithAuth(v, http.MethodPost, "Bearer good", &called)
	if !called || rec.Code != http.StatusOK {
		t.Fatalf("有效令牌应放行，code=%d called=%v", rec.Code, called)
	}
	if got := rec.Body.String(); got != "alice" {
		t.Errorf("处理函数拿到的身份 = %q, 期望 alice", got)
	}
}

func TestRequireWriteAuthNilVerifierPassesThrough(t *testing.T) {
	var called bool
	h := RequireWriteAuth(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/x", nil))
	if !called || rec.Code != http.StatusOK {
		t.Fatalf("nil 校验器应直接放行，code=%d called=%v", rec.Code, called)
	}
}
