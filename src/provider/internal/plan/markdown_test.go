package plan

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/auth"
	"github.com/quanttide/qtcloud-devops/provider/internal/llm"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/usecase"
)

type fakeLLM struct {
	configured   bool
	reply        string
	err          error
	calls        int
	lastMessages []llm.Message
	lastOpts     llm.Options
}

func (f *fakeLLM) Configured() bool { return f.configured }

func (f *fakeLLM) Complete(_ context.Context, messages []llm.Message, opts llm.Options) (string, error) {
	f.calls++
	f.lastMessages = messages
	f.lastOpts = opts
	if f.err != nil {
		return "", f.err
	}
	return f.reply, nil
}

type fakeVerifier struct {
	identity auth.Identity
	err      error
	calls    int
	last     string
}

func (f *fakeVerifier) Verify(_ context.Context, token string) (auth.Identity, error) {
	f.calls++
	f.last = token
	if f.err != nil {
		return auth.Identity{}, f.err
	}
	return f.identity, nil
}

func newTestMuxWithOptions(t *testing.T, opts Options) (*http.ServeMux, *Service) {
	t.Helper()
	st, err := storage.New(storage.Config{Driver: "file", Path: t.TempDir()})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := NewService(st, opts)
	mux := http.NewServeMux()
	registry.NewService(st).Register(mux)
	usecase.NewService(st).Register(mux)
	svc.Register(mux)
	return mux, svc
}

func seedPlan(t *testing.T, mux *http.ServeMux, version string, items ...string) {
	t.Helper()
	body := `{"items":[`
	for i, title := range items {
		if i > 0 {
			body += ","
		}
		body += `{"title":"` + title + `"}`
	}
	body += `]}`
	rec := doRequest(t, mux, http.MethodPost, planPath("qtcloud-devops", "cli", version), body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST plan %s = %d, 期望 201（body: %s）", version, rec.Code, rec.Body.String())
	}
}

func lastUserPrompt(f *fakeLLM) string {
	for _, m := range f.lastMessages {
		if m.Role == "user" {
			return m.Content
		}
	}
	return ""
}

func TestRoadmapExportUsesLLM(t *testing.T) {
	fake := &fakeLLM{configured: true, reply: "# ROADMAP\n\n## [v0.13.0]\n\n- [ ] b"}
	mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.12.0")
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.13.0")
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0-rc.1")
	seedPlan(t, mux, "v0.12.0", "a")
	seedPlan(t, mux, "v0.13.0", "b")
	seedPlan(t, mux, "v0.14.0-rc.1", "c")

	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/roadmap", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET roadmap = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/markdown; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	if got, want := rec.Body.String(), "# ROADMAP\n\n## [v0.13.0]\n\n- [ ] b\n"; got != want {
		t.Errorf("body = %q, 期望 %q", got, want)
	}
	if fake.calls != 1 {
		t.Fatalf("LLM 调用次数 = %d, 期望 1", fake.calls)
	}
	if fake.lastOpts.MaxTokens != 4096 {
		t.Errorf("MaxTokens = %d, 期望 4096", fake.lastOpts.MaxTokens)
	}
	prompt := lastUserPrompt(fake)
	if !strings.Contains(prompt, "# ROADMAP") {
		t.Errorf("提示词缺少格式要求：%s", prompt)
	}
	if !strings.Contains(prompt, `"v0.13.0"`) || !strings.Contains(prompt, `"v0.12.0"`) {
		t.Errorf("提示词应包含两个正式版本：%s", prompt)
	}
	if strings.Contains(prompt, "v0.14.0-rc.1") {
		t.Errorf("ROADMAP 不应包含预发布版本：%s", prompt)
	}
	if strings.Index(prompt, `"v0.13.0"`) > strings.Index(prompt, `"v0.12.0"`) {
		t.Errorf("正式版本应按语义化版本降序：%s", prompt)
	}

	// ?format=json 返回 {"markdown": "..."}。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/roadmap?format=json", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET roadmap?format=json = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("format=json Content-Type = %q", ct)
	}
	var payload struct {
		Markdown string `json:"markdown"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if payload.Markdown != "# ROADMAP\n\n## [v0.13.0]\n\n- [ ] b\n" {
		t.Errorf("markdown = %q", payload.Markdown)
	}
	if fake.calls != 2 {
		t.Errorf("format=json 也应调用 LLM，次数 = %d", fake.calls)
	}

	// 没有正式版本 plan 时返回空文档且不调用 LLM。
	rec = doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"empty"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST scope empty = %d（body: %s）", rec.Code, rec.Body.String())
	}
	seedVersion(t, mux, "qtcloud-devops", "empty", "v0.1.0-rc.1")
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/empty/roadmap", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "# ROADMAP\n" {
		t.Errorf("空 ROADMAP = %d %q", rec.Code, rec.Body.String())
	}
	if fake.calls != 2 {
		t.Errorf("空文档不应调用 LLM，次数 = %d", fake.calls)
	}
}

func TestTodoExport(t *testing.T) {
	fake := &fakeLLM{configured: true, reply: "# TODO\n\n## [v0.14.0-rc.1]\n\n- [ ] c"}
	mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
	seedRepoScope(t, mux)
	for _, v := range []string{"v0.14.0", "v0.14.0-alpha.5", "v0.14.0-beta.1", "v0.14.0-rc.1"} {
		seedVersion(t, mux, "qtcloud-devops", "cli", v)
	}
	seedPlan(t, mux, "v0.14.0", "stable")
	seedPlan(t, mux, "v0.14.0-alpha.5", "a")
	seedPlan(t, mux, "v0.14.0-beta.1", "b")
	seedPlan(t, mux, "v0.14.0-rc.1", "c")

	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/todo", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET todo = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	if got, want := rec.Body.String(), "# TODO\n\n## [v0.14.0-rc.1]\n\n- [ ] c\n"; got != want {
		t.Errorf("body = %q, 期望 %q", got, want)
	}
	if fake.calls != 1 {
		t.Fatalf("LLM 调用次数 = %d, 期望 1", fake.calls)
	}
	prompt := lastUserPrompt(fake)
	for _, v := range []string{"v0.14.0-alpha.5", "v0.14.0-beta.1", "v0.14.0-rc.1"} {
		if !strings.Contains(prompt, `"`+v+`"`) {
			t.Errorf("TODO 提示词缺少预发布版本 %s：%s", v, prompt)
		}
	}
	if strings.Contains(prompt, `"version": "v0.14.0"`) {
		t.Errorf("TODO 不应包含正式版本计划：%s", prompt)
	}
	if strings.Index(prompt, `"v0.14.0-alpha.5"`) > strings.Index(prompt, `"v0.14.0-beta.1"`) ||
		strings.Index(prompt, `"v0.14.0-beta.1"`) > strings.Index(prompt, `"v0.14.0-rc.1"`) {
		t.Errorf("预发布版本应按语义化版本升序：%s", prompt)
	}

	// ?format=json。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/todo?format=json", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET todo?format=json = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var payload struct {
		Markdown string `json:"markdown"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if payload.Markdown != "# TODO\n\n## [v0.14.0-rc.1]\n\n- [ ] c\n" {
		t.Errorf("markdown = %q", payload.Markdown)
	}
	if fake.calls != 2 {
		t.Errorf("format=json 也应调用 LLM，次数 = %d", fake.calls)
	}

	// 无预发布版本 plan：空文档且不调用 LLM。
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	seedPlan(t, mux, "v0.15.0", "stable")
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v0.15.0/todo", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "# TODO\n" {
		t.Errorf("空 TODO = %d %q", rec.Code, rec.Body.String())
	}
	if fake.calls != 2 {
		t.Errorf("空 TODO 不应调用 LLM，次数 = %d", fake.calls)
	}

	// 预发布版本作为基准：400。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v0.14.0-rc.1/todo", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("预发布版本 TODO = %d, 期望 400", rec.Code)
	}
	if code, msg := decodeError(t, rec); code != "invalid_request" || !strings.Contains(msg, "正式版本") {
		t.Errorf("错误 = %q %q", code, msg)
	}
	if fake.calls != 2 {
		t.Errorf("参数错误不应调用 LLM")
	}

	// 版本不存在：404。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v9.9.9/todo", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("不存在版本 TODO = %d, 期望 404", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "not_found" {
		t.Errorf("错误码 = %q, 期望 not_found", code)
	}
}

func TestMarkdownExportLLMUnavailableAndError(t *testing.T) {
	t.Run("未配置 LLM 返回 503", func(t *testing.T) {
		fake := &fakeLLM{}
		mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
		seedRepoScope(t, mux)
		seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
		seedPlan(t, mux, "v0.14.0", "a")
		rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/roadmap", "")
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("GET roadmap = %d, 期望 503（body: %s）", rec.Code, rec.Body.String())
		}
		if code, _ := decodeError(t, rec); code != "llm_unavailable" {
			t.Errorf("错误码 = %q, 期望 llm_unavailable", code)
		}
		seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0-beta.1")
		seedPlan(t, mux, "v0.14.0-beta.1", "b")
		rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/todo", "")
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("GET todo = %d, 期望 503", rec.Code)
		}
		if fake.calls != 0 {
			t.Errorf("未配置不应调用 LLM")
		}
	})

	t.Run("LLM 调用失败返回 502", func(t *testing.T) {
		fake := &fakeLLM{configured: true, err: errors.New("boom")}
		mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
		seedRepoScope(t, mux)
		seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
		seedPlan(t, mux, "v0.14.0", "a")
		rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/roadmap", "")
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("GET roadmap = %d, 期望 502（body: %s）", rec.Code, rec.Body.String())
		}
		code, msg := decodeError(t, rec)
		if code != "llm_error" || !strings.Contains(msg, "boom") {
			t.Errorf("错误 = %q %q", code, msg)
		}
	})

	t.Run("LLM 返回空白返回 502", func(t *testing.T) {
		fake := &fakeLLM{configured: true, reply: "   \n"}
		mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
		seedRepoScope(t, mux)
		seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
		seedPlan(t, mux, "v0.14.0", "a")
		rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/roadmap", "")
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("GET roadmap = %d, 期望 502（body: %s）", rec.Code, rec.Body.String())
		}
		if code, _ := decodeError(t, rec); code != "llm_error" {
			t.Errorf("错误码 = %q, 期望 llm_error", code)
		}
	})

	t.Run("空规划不调用 LLM 不要求配置", func(t *testing.T) {
		fake := &fakeLLM{}
		mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
		seedRepoScope(t, mux)
		rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/roadmap", "")
		if rec.Code != http.StatusOK || rec.Body.String() != "# ROADMAP\n" {
			t.Errorf("空 ROADMAP = %d %q", rec.Code, rec.Body.String())
		}
		if fake.calls != 0 {
			t.Errorf("空规划不应调用 LLM")
		}
	})
}

func TestMarkdownExportRequiresAuth(t *testing.T) {
	fake := &fakeLLM{configured: true, reply: "# ROADMAP\n"}
	verifier := &fakeVerifier{identity: auth.Identity{Subject: "u1", PreferredUsername: "alice"}}
	mux, _ := newTestMuxWithOptions(t, Options{LLM: fake, Verifier: verifier})
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
	seedPlan(t, mux, "v0.14.0", "a")

	// 无令牌：401。
	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/roadmap", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("无令牌 GET roadmap = %d, 期望 401（body: %s）", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
		t.Errorf("WWW-Authenticate = %q, 期望 Bearer", got)
	}
	if code, _ := decodeError(t, rec); code != "unauthorized" {
		t.Errorf("错误码 = %q, 期望 unauthorized", code)
	}
	if verifier.calls != 0 || fake.calls != 0 {
		t.Errorf("无令牌不应校验/调用 LLM：verifier=%d llm=%d", verifier.calls, fake.calls)
	}

	// 有效令牌：通过并注入身份。
	req := httptest.NewRequest(http.MethodGet, "/repos/qtcloud-devops/scopes/cli/roadmap", nil)
	req.Header.Set("Authorization", "Bearer good-token")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("带令牌 GET roadmap = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	if verifier.calls != 1 || verifier.last != "good-token" || fake.calls != 1 {
		t.Errorf("鉴权与 LLM 调用次数 = %d/%d", verifier.calls, fake.calls)
	}

	// TODO 同样需要登录；有效令牌下无预发布 plan 返回空文档。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/todo", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("无令牌 GET todo = %d, 期望 401", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/todo", nil)
	req.Header.Set("Authorization", "Bearer good-token")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "# TODO\n" {
		t.Errorf("带令牌 GET todo = %d %q", rec.Code, rec.Body.String())
	}

	// 其它读端点保持公开：plan 列表无令牌仍 200。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/plans", "")
	if rec.Code != http.StatusOK {
		t.Errorf("GET plans = %d, 期望 200（读端点公开）", rec.Code)
	}

	// 无效令牌：401 invalid_token。
	badVerifier := &fakeVerifier{err: &auth.VerifyError{Kind: auth.KindInvalidToken, Message: "令牌已过期，请重新登录"}}
	badMux, _ := newTestMuxWithOptions(t, Options{LLM: fake, Verifier: badVerifier})
	req = httptest.NewRequest(http.MethodGet, "/repos/qtcloud-devops/scopes/cli/roadmap", nil)
	req.Header.Set("Authorization", "Bearer bad")
	rec = httptest.NewRecorder()
	badMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("无效令牌 GET roadmap = %d, 期望 401", rec.Code)
	}
	if got := rec.Header().Get("WWW-Authenticate"); got != `Bearer error="invalid_token"` {
		t.Errorf("WWW-Authenticate = %q", got)
	}
	if code, msg := decodeError(t, rec); code != "invalid_token" || !strings.Contains(msg, "过期") {
		t.Errorf("错误 = %q %q", code, msg)
	}
}

func TestCleanMarkdownOutput(t *testing.T) {
	if got := cleanMarkdownOutput("  # ROADMAP\n"); got != "# ROADMAP\n" {
		t.Errorf("普通输出 = %q", got)
	}
	if got := cleanMarkdownOutput("```markdown\n# ROADMAP\n\n- [ ] a\n```"); got != "# ROADMAP\n\n- [ ] a\n" {
		t.Errorf("代码块围栏应被剥离，得到 %q", got)
	}
	if got := cleanMarkdownOutput("   \n"); got != "" {
		t.Errorf("空白输出 = %q，期望空串", got)
	}
}
