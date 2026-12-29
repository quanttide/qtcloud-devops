package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/config"
)

func newTestApp(t *testing.T) http.Handler {
	t.Helper()
	return newTestAppWithConfig(t, nil)
}

func newTestAppWithConfig(t *testing.T, configure func(*config.Config)) http.Handler {
	t.Helper()
	dir := t.TempDir()
	contractYAML := "stages:\n  test:\n    threshold: 80\nscopes:\n  cli:\n    dir: src/cli\n"
	if err := os.WriteFile(filepath.Join(dir, "contract.yaml"), []byte(contractYAML), 0o644); err != nil {
		t.Fatalf("写契约文件失败: %v", err)
	}
	st, err := storage.New(storage.Config{Driver: "file", Path: dir})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	cfg := &config.Config{
		ContractKey:    "contract.yaml",
		AllowedOrigins: []string{"https://studio.example.com"},
	}
	if configure != nil {
		configure(cfg)
	}
	return NewApp(cfg, st).Handler()
}

func TestHealthz(t *testing.T) {
	h := newTestApp(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d, 期望 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("健康检查响应不是合法 JSON: %v", err)
	}
	if body["status"] != "ok" {
		t.Errorf("status = %v, 期望 ok", body["status"])
	}
	if body["version"] == nil || body["version"] == "" {
		t.Errorf("应返回 version，得到 %v", body["version"])
	}
}

func TestCORSAllowedOrigin(t *testing.T) {
	h := newTestApp(t)
	req := httptest.NewRequest(http.MethodGet, "/releases", nil)
	req.Header.Set("Origin", "https://studio.example.com")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://studio.example.com" {
		t.Errorf("Allow-Origin = %q, 期望白名单 origin", got)
	}
}

func TestCORSPreflight(t *testing.T) {
	h := newTestApp(t)
	req := httptest.NewRequest(http.MethodOptions, "/releases", nil)
	req.Header.Set("Origin", "https://studio.example.com")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS 预检 = %d, 期望 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, "POST") {
		t.Errorf("Allow-Methods = %q, 应含 POST", got)
	}
}

func TestRoutesNoApiPrefix(t *testing.T) {
	h := newTestApp(t)
	for _, path := range []string{"/api/repos", "/api/releases", "/api/contract"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, 期望 404（API 禁止 api/ 前缀）", path, rec.Code)
		}
	}
}

func TestReposRouteWired(t *testing.T) {
	h := newTestApp(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/repos", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /repos = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("GET /repos body = %q, 期望空数组 []", rec.Body.String())
	}
}

func TestPlansRouteWired(t *testing.T) {
	h := newTestApp(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/repos/missing/scopes/cli/plans", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET plans（仓库不存在）= %d, 期望 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"not_found"`) {
		t.Errorf("应由 plan 处理器返回 JSON 错误，body = %s", rec.Body.String())
	}
}

func TestRevisionsRouteWired(t *testing.T) {
	h := newTestApp(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/repos/missing/scopes/cli/revisions", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET revisions（仓库不存在）= %d, 期望 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"not_found"`) {
		t.Errorf("应由 revision 处理器返回 JSON 错误，body = %s", rec.Body.String())
	}
}

func TestArtifactsRouteWired(t *testing.T) {
	h := newTestApp(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/repos/missing/scopes/cli/artifacts", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET artifacts（仓库不存在）= %d, 期望 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"not_found"`) {
		t.Errorf("应由 artifact 处理器返回 JSON 错误，body = %s", rec.Body.String())
	}
}

func TestUseCasesRouteWired(t *testing.T) {
	h := newTestApp(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/repos/missing/scopes/cli/use-cases", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET use-cases（仓库不存在）= %d, 期望 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"not_found"`) {
		t.Errorf("应由 use case 处理器返回 JSON 错误，body = %s", rec.Body.String())
	}
}

func TestUseCaseCatalogRouteWired(t *testing.T) {
	h := newTestApp(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/repos/missing/scopes/cli/use-cases/catalog", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET use-cases/catalog（仓库不存在）= %d, 期望 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"not_found"`) {
		t.Errorf("应由 catalog 处理器返回 JSON 错误，body = %s", rec.Body.String())
	}
}

func TestDeploymentsRouteWired(t *testing.T) {
	h := newTestApp(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/repos/missing/scopes/cli/deployments", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET deployments（仓库不存在）= %d, 期望 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"not_found"`) {
		t.Errorf("应由 deployment 处理器返回 JSON 错误，body = %s", rec.Body.String())
	}
}

func TestDependenciesRouteWired(t *testing.T) {
	h := newTestApp(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/repos/missing/scopes/cli/dependencies", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET dependencies（仓库不存在）= %d, 期望 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"not_found"`) {
		t.Errorf("应由 dependency 处理器返回 JSON 错误，body = %s", rec.Body.String())
	}
}

func TestReleasesRouteWired(t *testing.T) {
	h := newTestApp(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/releases", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /releases = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("GET /releases body = %q, 期望空数组 []", rec.Body.String())
	}
}

func TestContractRouteWired(t *testing.T) {
	h := newTestApp(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/contract", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /contract = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	var body struct {
		Stages struct {
			Test struct {
				Threshold float64 `json:"threshold"`
			} `json:"test"`
		} `json:"stages"`
		Scopes []struct {
			Name string `json:"name"`
		} `json:"scopes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("契约响应不是合法 JSON: %v", err)
	}
	if body.Stages.Test.Threshold != 80 || len(body.Scopes) != 1 || body.Scopes[0].Name != "cli" {
		t.Errorf("契约响应 = %+v", body)
	}
}

// startUserInfo 启动一个极简的身份云 /userinfo 测试服务，按 Bearer 令牌决定响应。
func startUserInfo(t *testing.T, handler func(w http.ResponseWriter, token string)) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/userinfo" {
			t.Errorf("身份云测试服务收到路径 %s，期望 /userinfo", r.URL.Path)
		}
		token := strings.TrimSpace(r.Header.Get("Authorization"))
		token = strings.TrimSpace(strings.TrimPrefix(token, "Bearer"))
		handler(w, token)
	}))
	t.Cleanup(ts.Close)
	return ts
}

func newAuthTestApp(t *testing.T, userinfo func(w http.ResponseWriter, token string)) http.Handler {
	t.Helper()
	ts := startUserInfo(t, userinfo)
	return newTestAppWithConfig(t, func(cfg *config.Config) {
		cfg.AuthEnabled = true
		cfg.AuthIssuer = ts.URL
		cfg.AuthTimeout = 2 * time.Second
		cfg.AuthCacheTTL = time.Minute
	})
}

func doAuthRequest(h http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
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

func TestAuthWriteRequiresTokenAndReadsPublic(t *testing.T) {
	h := newAuthTestApp(t, func(w http.ResponseWriter, token string) {
		switch token {
		case "good-token":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"sub":"u1","preferred_username":"alice"}`))
		case "expired-token":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"token_expired"}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_token"}`))
		}
	})

	// 读端点与健康检查、契约保持公开（不带令牌）。
	for _, path := range []string{"/healthz", "/repos", "/contract"} {
		rec := doAuthRequest(h, http.MethodGet, path, "", "")
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, 期望 200（body: %s）", path, rec.Code, rec.Body.String())
		}
	}

	// 写端点无令牌 401。
	rec := doAuthRequest(h, http.MethodPost, "/releases", `{"version":"cli/v0.1.0"}`, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("无令牌 POST /releases = %d, 期望 401", rec.Code)
	}
	if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
		t.Errorf("WWW-Authenticate = %q, 期望 Bearer", got)
	}
	if code, _ := decodeAuthError(t, rec); code != "unauthorized" {
		t.Errorf("无令牌错误码 = %q, 期望 unauthorized", code)
	}
	// registry 的删除与改名写端点同样需要令牌。
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPatch, "/repos/missing", `{"name":"x"}`},
		{http.MethodDelete, "/repos/missing", ""},
		{http.MethodDelete, "/repos/missing/scopes/cli", ""},
		{http.MethodDelete, "/repos/missing/scopes/cli/versions/v1.0.0", ""},
	} {
		rec := doAuthRequest(h, tc.method, tc.path, tc.body, "")
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("无令牌 %s %s = %d, 期望 401", tc.method, tc.path, rec.Code)
		}
	}

	// 无效 / 过期令牌 401。
	rec = doAuthRequest(h, http.MethodPost, "/releases", `{"version":"cli/v0.1.0"}`, "expired-token")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("过期令牌 POST /releases = %d, 期望 401", rec.Code)
	}
	if got := rec.Header().Get("WWW-Authenticate"); got != `Bearer error="invalid_token"` {
		t.Errorf("WWW-Authenticate = %q", got)
	}
	code, message := decodeAuthError(t, rec)
	if code != "invalid_token" || !strings.Contains(message, "过期") {
		t.Errorf("过期令牌错误体 = %s / %s", code, message)
	}

	// 有效令牌通过（发布记录需要仓库已登记）。
	rec = doAuthRequest(h, http.MethodPost, "/repos", `{"name":"qtcloud-devops"}`, "good-token")
	if rec.Code != http.StatusCreated {
		t.Fatalf("有效令牌 POST /repos = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doAuthRequest(h, http.MethodPost, "/releases", `{"version":"cli/v0.1.0"}`, "good-token")
	if rec.Code != http.StatusCreated {
		t.Fatalf("有效令牌 POST /releases = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
}

func TestAuthLLMEndpointsRequireToken(t *testing.T) {
	h := newAuthTestApp(t, func(w http.ResponseWriter, token string) {
		if token == "good-token" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"sub":"u1","preferred_username":"alice"}`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_token"}`))
	})

	// 其它读端点保持公开：无令牌命中 404（而非 401）。
	rec := doAuthRequest(h, http.MethodGet, "/repos/missing/scopes/cli/plans", "", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("无令牌 GET plans = %d, 期望 404（读端点公开）", rec.Code)
	}

	// LLM 导出端点（含 GET）无令牌 401；有效令牌放行。
	for _, path := range []string{
		"/repos/qtcloud-devops/scopes/cli/roadmap",
		"/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/todo",
	} {
		rec := doAuthRequest(h, http.MethodGet, path, "", "")
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("无令牌 GET %s = %d, 期望 401（body: %s）", path, rec.Code, rec.Body.String())
		}
		if code, _ := decodeAuthError(t, rec); code != "unauthorized" {
			t.Errorf("错误码 = %q, 期望 unauthorized", code)
		}
		rec = doAuthRequest(h, http.MethodGet, path, "", "good-token")
		if rec.Code != http.StatusNotFound {
			t.Errorf("带令牌 GET %s = %d, 期望 404（仓库不存在；body: %s）", path, rec.Code, rec.Body.String())
		}
	}
}

func TestLLMRoadmapImportAuthAndIdempotency(t *testing.T) {
	userinfo := startUserInfo(t, func(w http.ResponseWriter, token string) {
		if token == "good-token" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"sub":"u1","preferred_username":"alice"}`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_token"}`))
	})
	llmCalls := 0
	deepseek := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llmCalls++
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Errorf("DeepSeek 请求不符: path=%q auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"versions\":[{\"version\":\"v0.14.0\",\"items\":[{\"title\":\"导入条目\",\"category\":\"added\",\"done\":false}]}]}"}}]}`))
	}))
	defer deepseek.Close()

	h := newTestAppWithConfig(t, func(cfg *config.Config) {
		cfg.AuthEnabled = true
		cfg.AuthIssuer = userinfo.URL
		cfg.AuthTimeout = 2 * time.Second
		cfg.AuthCacheTTL = time.Minute
		cfg.IdempotencyTTL = time.Hour
		cfg.LLMAPIKey = "sk-test"
		cfg.LLMBaseURL = deepseek.URL
		cfg.LLMModel = "deepseek-v4-flash"
		cfg.LLMTimeout = 2 * time.Second
	})
	for _, step := range []struct{ method, path, body string }{
		{http.MethodPost, "/repos", `{"name":"qtcloud-devops"}`},
		{http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"cli","dir":"src/cli","language":"rust"}`},
		{http.MethodPost, "/repos/qtcloud-devops/scopes/cli/versions", `{"version":"v0.14.0"}`},
	} {
		rec := doAuthRequest(h, step.method, step.path, step.body, "good-token")
		if rec.Code != http.StatusCreated {
			t.Fatalf("准备数据 %s %s = %d（body: %s）", step.method, step.path, rec.Code, rec.Body.String())
		}
	}

	put := func(token, idem, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/repos/qtcloud-devops/scopes/cli/roadmap", strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if idem != "" {
			req.Header.Set("Idempotency-Key", idem)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 无令牌：401，不调用 LLM。
	rec := put("", "", `{"markdown":"# ROADMAP"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("无令牌 PUT roadmap = %d, 期望 401（body: %s）", rec.Code, rec.Body.String())
	}
	if llmCalls != 0 {
		t.Errorf("无令牌不应调用 LLM，次数 = %d", llmCalls)
	}

	// 带令牌 + Idempotency-Key：首次执行，重放同键同请求不重复调用 LLM。
	rec = put("good-token", "roadmap-1", `{"markdown":"# ROADMAP"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT roadmap = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	firstBody := rec.Body.String()
	if !strings.Contains(firstBody, `"reported_by":"alice"`) {
		t.Errorf("导入结果应带 reported_by=alice：%s", firstBody)
	}
	if llmCalls != 1 {
		t.Fatalf("LLM 调用次数 = %d, 期望 1", llmCalls)
	}
	replay := put("good-token", "roadmap-1", `{"markdown":"# ROADMAP"}`)
	if replay.Code != http.StatusOK {
		t.Fatalf("重放 PUT roadmap = %d, 期望 200", replay.Code)
	}
	if replay.Header().Get("Idempotent-Replayed") != "true" {
		t.Errorf("重放应带 Idempotent-Replayed: true，得到 %q", replay.Header().Get("Idempotent-Replayed"))
	}
	if replay.Body.String() != firstBody {
		t.Errorf("重放应返回首次响应体")
	}
	if llmCalls != 1 {
		t.Errorf("幂等重放不应再次调用 LLM，次数 = %d", llmCalls)
	}

	// 同键不同请求体：409 conflict。
	conflict := put("good-token", "roadmap-1", `{"markdown":"# ROADMAP\n\n## [v0.14.0]"}`)
	if conflict.Code != http.StatusConflict {
		t.Errorf("同键不同请求 = %d, 期望 409（body: %s）", conflict.Code, conflict.Body.String())
	}
	if llmCalls != 1 {
		t.Errorf("conflict 不应调用 LLM，次数 = %d", llmCalls)
	}
}

func TestAuthForbiddenAndUnavailable(t *testing.T) {
	t.Run("forbidden", func(t *testing.T) {
		h := newAuthTestApp(t, func(w http.ResponseWriter, _ string) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"forbidden","error_description":"缺少写入权限"}`))
		})
		rec := doAuthRequest(h, http.MethodPost, "/releases", `{"version":"cli/v0.1.0"}`, "good-token")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("状态码 = %d, 期望 403", rec.Code)
		}
		code, message := decodeAuthError(t, rec)
		if code != "forbidden" || message != "缺少写入权限" {
			t.Errorf("错误体 = %s / %s", code, message)
		}
	})
	t.Run("unavailable", func(t *testing.T) {
		h := newAuthTestApp(t, func(w http.ResponseWriter, _ string) {
			w.WriteHeader(http.StatusInternalServerError)
		})
		rec := doAuthRequest(h, http.MethodPost, "/releases", `{"version":"cli/v0.1.0"}`, "good-token")
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("状态码 = %d, 期望 503", rec.Code)
		}
		if code, _ := decodeAuthError(t, rec); code != "auth_unavailable" {
			t.Errorf("错误码 = %q, 期望 auth_unavailable", code)
		}
	})
}

func TestAuthIdentityDerivesReportedBy(t *testing.T) {
	h := newAuthTestApp(t, func(w http.ResponseWriter, _ string) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"sub":"u1","preferred_username":"alice"}`))
	})

	for _, step := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, "/repos", `{"name":"qtcloud-devops"}`, http.StatusCreated},
		{http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"cli","dir":"src/cli","language":"rust"}`, http.StatusCreated},
		{http.MethodPost, "/repos/qtcloud-devops/scopes/cli/versions", `{"version":"v0.14.0"}`, http.StatusCreated},
	} {
		rec := doAuthRequest(h, step.method, step.path, step.body, "good-token")
		if rec.Code != step.want {
			t.Fatalf("%s %s = %d, 期望 %d（body: %s）", step.method, step.path, rec.Code, step.want, rec.Body.String())
		}
	}

	planPath := "/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan"
	rec := doAuthRequest(h, http.MethodPost, planPath, `{"items":[{"title":"接入鉴权"}]}`, "good-token")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST plan = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	var plan struct {
		ReportedBy string `json:"reported_by"`
		Items      []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil {
		t.Fatalf("plan 响应不是合法 JSON: %v", err)
	}
	if plan.ReportedBy != "alice" {
		t.Errorf("创建 plan 的 reported_by = %q, 期望 alice", plan.ReportedBy)
	}
	if len(plan.Items) != 1 {
		t.Fatalf("items 数量 = %d", len(plan.Items))
	}

	rec = doAuthRequest(h, http.MethodPatch, planPath+"/items/"+plan.Items[0].ID, `{"done":true}`, "good-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH item = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil {
		t.Fatalf("plan 响应不是合法 JSON: %v", err)
	}
	if plan.ReportedBy != "alice" {
		t.Errorf("修改条目的 reported_by = %q, 期望 alice", plan.ReportedBy)
	}
}

// doIdempotentRequest 发一个带 Idempotency-Key 的写请求（key 为空时不带）。
func doIdempotentRequest(h http.Handler, method, path, body, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestIdempotencyKeyReplaysPlanItemCreate 验证写端点幂等：同键同请求重放原响应，
// 同键不同请求 409，未带幂等键不参与去重。
func TestIdempotencyKeyReplaysPlanItemCreate(t *testing.T) {
	h := newTestAppWithConfig(t, func(cfg *config.Config) {
		cfg.IdempotencyTTL = time.Hour
	})

	for _, step := range []struct{ method, path, body string }{
		{http.MethodPost, "/repos", `{"name":"qtcloud-devops"}`},
		{http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"cli","dir":"src/cli","language":"rust"}`},
		{http.MethodPost, "/repos/qtcloud-devops/scopes/cli/versions", `{"version":"v0.14.0"}`},
	} {
		if rec := doIdempotentRequest(h, step.method, step.path, step.body, ""); rec.Code != http.StatusCreated {
			t.Fatalf("%s %s = %d, 期望 201（body: %s）", step.method, step.path, rec.Code, rec.Body.String())
		}
	}

	planPath := "/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan"
	if rec := doIdempotentRequest(h, http.MethodPost, planPath, `{}`, ""); rec.Code != http.StatusCreated {
		t.Fatalf("POST plan = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}

	itemsPath := planPath + "/items"
	first := doIdempotentRequest(h, http.MethodPost, itemsPath, `{"title":"接入幂等"}`, "item-1")
	second := doIdempotentRequest(h, http.MethodPost, itemsPath, `{"title":"接入幂等"}`, "item-1")
	if first.Code != http.StatusCreated || second.Code != http.StatusCreated {
		t.Fatalf("POST items 状态码 = %d / %d, 期望 201 / 201", first.Code, second.Code)
	}
	if first.Body.String() != second.Body.String() {
		t.Errorf("重放响应体不一致：%q vs %q", first.Body.String(), second.Body.String())
	}
	if got := second.Header().Get("Idempotent-Replayed"); got != "true" {
		t.Errorf("重放响应 Idempotent-Replayed = %q, 期望 true", got)
	}

	// 同键不同请求：409 conflict，不再写入第二条。
	reuse := doIdempotentRequest(h, http.MethodPost, itemsPath, `{"title":"另一个条目"}`, "item-1")
	if reuse.Code != http.StatusConflict {
		t.Fatalf("同键不同请求 = %d, 期望 409（body: %s）", reuse.Code, reuse.Body.String())
	}
	if code, _ := decodeAuthError(t, reuse); code != "conflict" {
		t.Errorf("错误码 = %q, 期望 conflict", code)
	}

	// 回读 plan：只有 1 条（重放与冲突都没有重复写入）。
	list := doIdempotentRequest(h, http.MethodGet, planPath, "", "")
	var plan struct {
		Items []struct {
			Title string `json:"title"`
		} `json:"items"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &plan); err != nil {
		t.Fatalf("plan 响应不是合法 JSON: %v", err)
	}
	if len(plan.Items) != 1 {
		t.Fatalf("plan 条目数 = %d, 期望 1", len(plan.Items))
	}

	// 换用新幂等键可正常新增。
	third := doIdempotentRequest(h, http.MethodPost, itemsPath, `{"title":"另一个条目"}`, "item-2")
	if third.Code != http.StatusCreated {
		t.Fatalf("新幂等键 POST items = %d, 期望 201（body: %s）", third.Code, third.Body.String())
	}

	// 浏览器跨源预检需放行 Idempotency-Key 请求头。
	preflight := httptest.NewRequest(http.MethodOptions, planPath, nil)
	preflight.Header.Set("Origin", "https://studio.example.com")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, preflight)
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Idempotency-Key") {
		t.Errorf("Access-Control-Allow-Headers = %q, 应包含 Idempotency-Key", got)
	}
}
