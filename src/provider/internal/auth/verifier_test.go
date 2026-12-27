package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func userInfoServer(t *testing.T, status int, body string, calls *int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls != nil {
			atomic.AddInt32(calls, 1)
		}
		if r.URL.Path != "/userinfo" {
			t.Errorf("请求路径 = %s, 期望 /userinfo", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer good-token" {
			t.Errorf("Authorization = %q, 期望 Bearer good-token", r.Header.Get("Authorization"))
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
}

func TestUserInfoVerifierValidToken(t *testing.T) {
	body := `{"sub":"u1","preferred_username":"alice","username":"alice","name":"Alice","email":"alice@example.com","role":"admin","is_active":true}`
	ts := userInfoServer(t, http.StatusOK, body, nil)
	defer ts.Close()

	v := NewUserInfoVerifier(ts.URL, time.Second, 0)
	id, err := v.Verify(context.Background(), "good-token")
	if err != nil {
		t.Fatalf("Verify 失败: %v", err)
	}
	if id.Subject != "u1" || id.PreferredUsername != "alice" || id.Name != "Alice" ||
		id.Email != "alice@example.com" || id.Role != "admin" {
		t.Errorf("身份 = %+v", id)
	}
	if got := id.ReportedBy(); got != "alice" {
		t.Errorf("ReportedBy() = %q, 期望 alice", got)
	}
}

func TestUserInfoVerifierUnauthorizedMessages(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"expired", `{"error":"token_expired","error_description":"令牌已过期"}`, "令牌已过期，请重新登录"},
		{"revoked", `{"error":"token_revoked"}`, "令牌已撤销，请重新登录"},
		{"disabled", `{"error":"account_disabled"}`, "账号已停用"},
		{"invalid", `{"error":"invalid_token"}`, "令牌无效或已过期"},
		{"description", `{"error":"invalid_token","error_description":"custom reason"}`, "custom reason"},
		{"empty", `not-json`, "令牌无效或已过期"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts := userInfoServer(t, http.StatusUnauthorized, tc.body, nil)
			defer ts.Close()
			v := NewUserInfoVerifier(ts.URL, time.Second, 0)
			_, err := v.Verify(context.Background(), "good-token")
			verifyErr, ok := err.(*VerifyError)
			if !ok {
				t.Fatalf("错误类型 = %T, 期望 *VerifyError", err)
			}
			if verifyErr.Kind != KindInvalidToken {
				t.Errorf("Kind = %v, 期望 KindInvalidToken", verifyErr.Kind)
			}
			if verifyErr.Message != tc.want {
				t.Errorf("Message = %q, 期望 %q", verifyErr.Message, tc.want)
			}
		})
	}
}

func TestUserInfoVerifierForbiddenAndUnavailable(t *testing.T) {
	t.Run("forbidden", func(t *testing.T) {
		ts := userInfoServer(t, http.StatusForbidden, `{"error":"forbidden","error_description":"缺少写入权限"}`, nil)
		defer ts.Close()
		v := NewUserInfoVerifier(ts.URL, time.Second, 0)
		_, err := v.Verify(context.Background(), "good-token")
		verifyErr, ok := err.(*VerifyError)
		if !ok || verifyErr.Kind != KindForbidden || verifyErr.Message != "缺少写入权限" {
			t.Fatalf("错误 = %#v", err)
		}
	})
	t.Run("upstream_error", func(t *testing.T) {
		ts := userInfoServer(t, http.StatusInternalServerError, `oops`, nil)
		defer ts.Close()
		v := NewUserInfoVerifier(ts.URL, time.Second, 0)
		_, err := v.Verify(context.Background(), "good-token")
		verifyErr, ok := err.(*VerifyError)
		if !ok || verifyErr.Kind != KindUnavailable {
			t.Fatalf("错误 = %#v", err)
		}
	})
	t.Run("invalid_json", func(t *testing.T) {
		ts := userInfoServer(t, http.StatusOK, `not-json`, nil)
		defer ts.Close()
		v := NewUserInfoVerifier(ts.URL, time.Second, 0)
		_, err := v.Verify(context.Background(), "good-token")
		verifyErr, ok := err.(*VerifyError)
		if !ok || verifyErr.Kind != KindUnavailable {
			t.Fatalf("错误 = %#v", err)
		}
	})
	t.Run("missing_sub", func(t *testing.T) {
		ts := userInfoServer(t, http.StatusOK, `{"username":"u"}`, nil)
		defer ts.Close()
		v := NewUserInfoVerifier(ts.URL, time.Second, 0)
		_, err := v.Verify(context.Background(), "good-token")
		verifyErr, ok := err.(*VerifyError)
		if !ok || verifyErr.Kind != KindInvalidToken {
			t.Fatalf("错误 = %#v", err)
		}
	})
	t.Run("inactive", func(t *testing.T) {
		ts := userInfoServer(t, http.StatusOK, `{"sub":"u1","is_active":false}`, nil)
		defer ts.Close()
		v := NewUserInfoVerifier(ts.URL, time.Second, 0)
		_, err := v.Verify(context.Background(), "good-token")
		verifyErr, ok := err.(*VerifyError)
		if !ok || verifyErr.Kind != KindForbidden {
			t.Fatalf("错误 = %#v", err)
		}
	})
	t.Run("unreachable", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		ts.Close()
		v := NewUserInfoVerifier(ts.URL, time.Second, 0)
		_, err := v.Verify(context.Background(), "good-token")
		verifyErr, ok := err.(*VerifyError)
		if !ok || verifyErr.Kind != KindUnavailable {
			t.Fatalf("错误 = %#v", err)
		}
	})
}

func TestUserInfoVerifierMissingTokenIsInvalid(t *testing.T) {
	v := NewUserInfoVerifier("http://unused", time.Second, time.Minute)
	if _, err := v.Verify(context.Background(), "  "); err == nil {
		t.Fatal("空令牌应失败")
	}
}

func TestUserInfoVerifierCachesSuccessUntilExpiry(t *testing.T) {
	var calls int32
	ts := userInfoServer(t, http.StatusOK, `{"sub":"u1","preferred_username":"alice"}`, &calls)
	defer ts.Close()

	v := NewUserInfoVerifier(ts.URL, time.Second, time.Minute)
	now := time.Unix(1000, 0)
	v.now = func() time.Time { return now }

	for i := 0; i < 2; i++ {
		if _, err := v.Verify(context.Background(), "good-token"); err != nil {
			t.Fatalf("第 %d 次校验失败: %v", i+1, err)
		}
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("缓存命中应只请求 1 次，实际 %d 次", got)
	}

	now = now.Add(time.Minute + time.Second)
	if _, err := v.Verify(context.Background(), "good-token"); err != nil {
		t.Fatalf("过期后校验失败: %v", err)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("缓存过期后应重新请求，实际 %d 次", got)
	}
}

func TestUserInfoVerifierNoCacheWhenTTLZero(t *testing.T) {
	var calls int32
	ts := userInfoServer(t, http.StatusOK, `{"sub":"u1"}`, &calls)
	defer ts.Close()

	v := NewUserInfoVerifier(ts.URL, time.Second, 0)
	for i := 0; i < 2; i++ {
		if _, err := v.Verify(context.Background(), "good-token"); err != nil {
			t.Fatalf("校验失败: %v", err)
		}
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("关闭缓存应请求 2 次，实际 %d 次", got)
	}
}

func TestReportedByFromRequest(t *testing.T) {
	r := httptest.NewRequest(http.MethodPut, "/", nil)
	if got := ReportedByFromRequest(r, " ci "); got != "ci" {
		t.Errorf("未鉴权时应回退自声明 reported_by，得到 %q", got)
	}
	r = r.WithContext(WithIdentity(r.Context(), Identity{Subject: "u1", PreferredUsername: "alice"}))
	if got := ReportedByFromRequest(r, "ci"); got != "alice" {
		t.Errorf("鉴权后应取令牌身份，得到 %q", got)
	}
	if got := ReportedByFromRequest(nil, "ci"); got != "ci" {
		t.Errorf("nil 请求应回退，得到 %q", got)
	}
	if strings.TrimSpace(ReportedByFromRequest(r, "")) == "" {
		// 仅确认非空身份路径（上面已断言 alice），此处不会走到。
		t.Fatal("不应为空")
	}
}
