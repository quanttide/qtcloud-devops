package release

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"
)

// ═══════════════════════════════════════════════════════════════════════
// 纯函数：版本标签与状态（对齐 CLI 规则）
// ═══════════════════════════════════════════════════════════════════════════

func TestValidateVersion(t *testing.T) {
	cases := map[string]bool{
		"v1.0.0":               true,
		"cli/v0.12.0-alpha.4":  true,
		"provider/v0.1.0-rc.1": true,
		"v10.20.30":            true,
		"":                     false,
		"1.0.0":                false, // 缺 v 前缀
		"v1.0":                 false, // 非三段
		"v1.0.0-":              false, // 预发布为空
		"v1.0.0-.1":            false, // 预发布点开头
		"v1.x.0":               false, // 非数字
		"cli/sub/v1.0.0":       false, // scope 不含 /
		"/v1.0.0":              false, // scope 为空
		"bad scope/v1.0.0":     false, // scope 含空格
	}
	for v, want := range cases {
		if got := ValidateVersion(v); got != want {
			t.Errorf("ValidateVersion(%q) = %v, 期望 %v", v, got, want)
		}
	}
}

func TestScopeOf(t *testing.T) {
	cases := map[string]string{
		"cli/v0.12.0-alpha.4": "cli",
		"v1.0.0":              RootScope,
		"studio/v0.1.0":       "studio",
	}
	for v, want := range cases {
		if got := ScopeOf(v); got != want {
			t.Errorf("ScopeOf(%q) = %q, 期望 %q", v, got, want)
		}
	}
}

func TestIsPrerelease(t *testing.T) {
	cases := map[string]bool{
		"v1.0.0-alpha.1":       true,
		"cli/v0.12.0-rc.2":     true,
		"provider/v0.1.0-beta": true,
		"v1.0.0":               false,
		"provider/v0.1.1":      false,
	}
	for v, want := range cases {
		if got := IsPrerelease(v); got != want {
			t.Errorf("IsPrerelease(%q) = %v, 期望 %v", v, got, want)
		}
	}
}

func TestStatusValid(t *testing.T) {
	for _, s := range []Status{StatusStaged, StatusPublished, StatusRetired} {
		if !s.Valid() {
			t.Errorf("Status %q 应合法", s)
		}
	}
	if Status("cancelled").Valid() {
		t.Error("未知状态不应合法")
	}
}

// ═══════════════════════════════════════════════════════════════════════
// HTTP 处理器
// ═══════════════════════════════════════════════════════════════════════

func newTestMux(t *testing.T) *http.ServeMux {
	t.Helper()
	st, err := storage.New(storage.Config{Driver: "file", Path: t.TempDir()})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	mux := http.NewServeMux()
	NewService(st).Register(mux)
	return mux
}

func doRequest(t *testing.T, mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func createRelease(t *testing.T, mux *http.ServeMux, body string) Release {
	t.Helper()
	rec := doRequest(t, mux, http.MethodPost, "/releases", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /releases = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	var out Release
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	return out
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) (code, message string) {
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

func TestCreateStaged(t *testing.T) {
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodPost, "/releases",
		`{"version":"cli/v0.12.0-alpha.4","notes":"### Added\n- feature"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /releases = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	var out Release
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if out.ID == "" {
		t.Error("应分配 UUID id")
	}
	if out.Scope != "cli" {
		t.Errorf("Scope = %q, 期望 cli", out.Scope)
	}
	if out.Version != "cli/v0.12.0-alpha.4" {
		t.Errorf("Version = %q", out.Version)
	}
	if !out.Prerelease {
		t.Error("alpha 版本应标记为预发布")
	}
	if out.Status != StatusStaged {
		t.Errorf("Status = %q, 期望 staged", out.Status)
	}
	if out.CreatedAt.IsZero() || !out.CreatedAt.Equal(out.UpdatedAt) {
		t.Errorf("时间戳异常: created=%v updated=%v", out.CreatedAt, out.UpdatedAt)
	}
}

func TestCreatePublishedDirect(t *testing.T) {
	mux := newTestMux(t)
	out := createRelease(t, mux, `{"version":"v1.0.0","status":"published"}`)
	if out.Scope != RootScope {
		t.Errorf("Scope = %q, 期望 %s", out.Scope, RootScope)
	}
	if out.Prerelease {
		t.Error("正式版不应标记为预发布")
	}
	if out.Status != StatusPublished {
		t.Errorf("Status = %q, 期望 published", out.Status)
	}
}

func TestCreateRejectsInvalidVersion(t *testing.T) {
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodPost, "/releases", `{"version":"1.0.0"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法版本 = %d, 期望 400", rec.Code)
	}
	code, msg := decodeError(t, rec)
	if code != "invalid_request" || !strings.Contains(msg, "版本号格式错误") {
		t.Errorf("错误 = %s: %s", code, msg)
	}
}

func TestCreateRejectsRetiredStatus(t *testing.T) {
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodPost, "/releases", `{"version":"v1.0.0","status":"retired"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("创建即 retired = %d, 期望 400", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "invalid_request" {
		t.Errorf("错误码 = %q", code)
	}
}

func TestCreateRejectsInvalidBody(t *testing.T) {
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodPost, "/releases", `not json`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON = %d, 期望 400", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "invalid_request" {
		t.Errorf("错误码 = %q", code)
	}
}

func TestCreateRejectsDuplicateVersion(t *testing.T) {
	mux := newTestMux(t)
	first := createRelease(t, mux, `{"version":"cli/v0.1.0"}`)
	rec := doRequest(t, mux, http.MethodPost, "/releases", `{"version":"cli/v0.1.0"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复版本 = %d, 期望 409", rec.Code)
	}
	code, msg := decodeError(t, rec)
	if code != "conflict" || !strings.Contains(msg, first.ID) {
		t.Errorf("错误 = %s: %s", code, msg)
	}
}

func TestListFilters(t *testing.T) {
	mux := newTestMux(t)
	createRelease(t, mux, `{"version":"cli/v0.1.0"}`)
	createRelease(t, mux, `{"version":"cli/v0.2.0","status":"published"}`)
	createRelease(t, mux, `{"version":"studio/v0.1.0"}`)

	list := func(query string) []Release {
		t.Helper()
		rec := doRequest(t, mux, http.MethodGet, "/releases"+query, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /releases%s = %d（body: %s）", query, rec.Code, rec.Body.String())
		}
		var out []Release
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("响应不是合法 JSON: %v", err)
		}
		return out
	}

	if got := list(""); len(got) != 3 {
		t.Errorf("全量 = %d, 期望 3", len(got))
	}
	if got := list("?scope=cli"); len(got) != 2 {
		t.Errorf("按 scope 过滤 = %d, 期望 2", len(got))
	}
	if got := list("?status=published"); len(got) != 1 || got[0].Version != "cli/v0.2.0" {
		t.Errorf("按 status 过滤 = %+v", got)
	}
	if got := list("?scope=cli&status=staged"); len(got) != 1 || got[0].Version != "cli/v0.1.0" {
		t.Errorf("按 scope+status 过滤 = %+v", got)
	}

	rec := doRequest(t, mux, http.MethodGet, "/releases?status=bogus", "")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("未知 status 过滤 = %d, 期望 400", rec.Code)
	}
}

func TestGet(t *testing.T) {
	mux := newTestMux(t)
	created := createRelease(t, mux, `{"version":"cli/v0.1.0"}`)

	rec := doRequest(t, mux, http.MethodGet, "/releases/"+created.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /releases/{id} = %d, 期望 200", rec.Code)
	}
	var got Release
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if got.ID != created.ID || got.Version != created.Version {
		t.Errorf("记录 = %+v", got)
	}

	rec = doRequest(t, mux, http.MethodGet, "/releases/not-exist", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET 不存在 = %d, 期望 404", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "not_found" {
		t.Errorf("错误码 = %q", code)
	}
}

func TestPublishTransition(t *testing.T) {
	mux := newTestMux(t)
	created := createRelease(t, mux, `{"version":"cli/v1.0.0-alpha.1"}`)
	if created.Status != StatusStaged {
		t.Fatalf("初始状态 = %q, 期望 staged", created.Status)
	}

	rec := doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/publish", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("publish = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	var published Release
	if err := json.Unmarshal(rec.Body.Bytes(), &published); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if published.Status != StatusPublished {
		t.Errorf("Status = %q, 期望 published", published.Status)
	}
	if published.UpdatedAt.Before(published.CreatedAt) {
		t.Errorf("updated_at 不应早于 created_at")
	}

	// 已发布不能再次 publish（只有 staged 才能流转）。
	rec = doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/publish", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复 publish = %d, 期望 409", rec.Code)
	}
}

func TestRetireTransition(t *testing.T) {
	mux := newTestMux(t)
	created := createRelease(t, mux, `{"version":"v1.0.0-alpha.1"}`)

	// staged 不能直接 retire。
	rec := doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/retire", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("staged retire = %d, 期望 409", rec.Code)
	}
	if code, msg := decodeError(t, rec); code != "conflict" || !strings.Contains(msg, "published") {
		t.Errorf("错误 = %s: %s", code, msg)
	}

	if rec := doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/publish", ""); rec.Code != http.StatusOK {
		t.Fatalf("publish = %d, 期望 200", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/retire", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("retire = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	var retired Release
	if err := json.Unmarshal(rec.Body.Bytes(), &retired); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if retired.Status != StatusRetired {
		t.Errorf("Status = %q, 期望 retired", retired.Status)
	}

	// 终态不可逆。
	rec = doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/retire", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复 retire = %d, 期望 409", rec.Code)
	}
}

func TestPublishMissingRecord(t *testing.T) {
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodPost, "/releases/not-exist/publish", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("不存在记录 publish = %d, 期望 404", rec.Code)
	}
}

func TestRoutesDoNotUseApiPrefix(t *testing.T) {
	// 生态约定：路径直挂，不带 /api 前缀。
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodGet, "/api/releases", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /api/releases = %d, 期望 404（API 禁止 api/ 前缀）", rec.Code)
	}
}

func TestListStableOrder(t *testing.T) {
	// 同一时刻创建的记录按版本号升序，输出稳定。
	st, err := storage.New(storage.Config{Driver: "file", Path: t.TempDir()})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := NewService(st)
	fixed := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return fixed }
	mux := http.NewServeMux()
	svc.Register(mux)

	createRelease(t, mux, `{"version":"cli/v0.2.0"}`)
	createRelease(t, mux, `{"version":"cli/v0.1.0"}`)

	rec := doRequest(t, mux, http.MethodGet, "/releases", "")
	var out []Release
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(out) != 2 || out[0].Version != "cli/v0.1.0" || out[1].Version != "cli/v0.2.0" {
		t.Errorf("同刻排序 = %+v", out)
	}
}
