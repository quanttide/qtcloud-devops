package registry

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"
)

// ═══════════════════════════════════════════════════════════════════════
// 纯函数：名称与版本校验
// ═══════════════════════════════════════════════════════════════════════

func TestValidName(t *testing.T) {
	cases := map[string]bool{
		"qtcloud-devops": true,
		"cli":            true,
		"provider":       true,
		"root":           true,
		"scope_v1.2":     true,
		"":               false,
		"bad name":       false,
		"a/b":            false,
		"a:b":            false,
	}
	for name, want := range cases {
		if got := ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, 期望 %v", name, got, want)
		}
	}
}

func TestValidateVersion(t *testing.T) {
	cases := map[string]bool{
		"v0.12.0":        true,
		"v0.1.0-alpha.1": true,
		"v1.2.3-rc.1":    true,
		"":               false,
		"0.12.0":         false, // 缺 v 前缀
		"v0.12":          false, // 非三段
		"cli/v0.12.0":    false, // 不带 scope 前缀（scope 在路径上）
		"v0.12.0-":       false, // 预发布为空
		"v0.12.0-.1":     false, // 预发布点开头
	}
	for v, want := range cases {
		if got := ValidateVersion(v); got != want {
			t.Errorf("ValidateVersion(%q) = %v, 期望 %v", v, got, want)
		}
	}
}

func TestIsPrerelease(t *testing.T) {
	cases := map[string]bool{
		"v0.12.0-alpha.1": true,
		"v0.1.0-rc.1":     true,
		"v0.12.0":         false,
	}
	for v, want := range cases {
		if got := IsPrerelease(v); got != want {
			t.Errorf("IsPrerelease(%q) = %v, 期望 %v", v, got, want)
		}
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
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func createRepo(t *testing.T, mux *http.ServeMux, name string) Repo {
	t.Helper()
	rec := doRequest(t, mux, http.MethodPost, "/repos", `{"name":"`+name+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /repos = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	var out Repo
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	return out
}

func createScope(t *testing.T, mux *http.ServeMux, repoName, name string) Scope {
	t.Helper()
	rec := doRequest(t, mux, http.MethodPost, "/repos/"+repoName+"/scopes", `{"name":"`+name+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /repos/%s/scopes = %d, 期望 201（body: %s）", repoName, rec.Code, rec.Body.String())
	}
	var out Scope
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	return out
}

func createVersion(t *testing.T, mux *http.ServeMux, repoName, scopeName, version string) Version {
	t.Helper()
	rec := doRequest(t, mux, http.MethodPost,
		"/repos/"+repoName+"/scopes/"+scopeName+"/versions",
		`{"version":"`+version+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST versions = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	var out Version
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

func TestRepoLifecycle(t *testing.T) {
	mux := newTestMux(t)

	// 初始为空数组。
	rec := doRequest(t, mux, http.MethodGet, "/repos", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("GET /repos = %d %s, 期望 200 []", rec.Code, rec.Body.String())
	}

	rec = doRequest(t, mux, http.MethodPost, "/repos",
		`{"name":"qtcloud-devops","description":"DevOps 基础设施","url":"https://github.com/quanttide/qtcloud-devops"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /repos = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	var created Repo
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if created.ID == "" || created.Name != "qtcloud-devops" || created.Description == "" || created.URL == "" {
		t.Errorf("创建结果 = %+v", created)
	}
	if created.DefaultScope != DefaultScopeName {
		t.Errorf("default_scope = %q, 期望 %q（缺省为仓库默认 scope）", created.DefaultScope, DefaultScopeName)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Error("应填充 created_at / updated_at")
	}

	// 查看仓库。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /repos/qtcloud-devops = %d（body: %s）", rec.Code, rec.Body.String())
	}

	// 列表按名称排序。
	createRepo(t, mux, "alpha")
	rec = doRequest(t, mux, http.MethodGet, "/repos", "")
	var list []Repo
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("列表不是合法 JSON: %v", err)
	}
	if len(list) != 2 || list[0].Name != "alpha" || list[1].Name != "qtcloud-devops" {
		t.Errorf("列表 = %+v，期望按名称排序", list)
	}
}

func TestCreateRepoValidationAndConflict(t *testing.T) {
	mux := newTestMux(t)

	for _, body := range []string{`{"name":""}`, `{"name":"bad name"}`, `{"name":"a/b"}`, `not-json`, `{"name":"x","extra":1}`, `{"name":"x","default_scope":"bad name"}`} {
		rec := doRequest(t, mux, http.MethodPost, "/repos", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("POST /repos %s = %d, 期望 400", body, rec.Code)
		}
		if code, _ := decodeError(t, rec); code != "invalid_request" {
			t.Errorf("错误码 = %q, 期望 invalid_request", code)
		}
	}

	createRepo(t, mux, "qtcloud-devops")
	rec := doRequest(t, mux, http.MethodPost, "/repos", `{"name":"qtcloud-devops"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复创建 = %d, 期望 409", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "conflict" {
		t.Errorf("错误码 = %q, 期望 conflict", code)
	}
}

func TestGetRepoNotFound(t *testing.T) {
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodGet, "/repos/missing", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /repos/missing = %d, 期望 404", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "not_found" {
		t.Errorf("错误码 = %q, 期望 not_found", code)
	}
}

func TestScopeLifecycle(t *testing.T) {
	mux := newTestMux(t)
	createRepo(t, mux, "qtcloud-devops")

	// 仓库不存在。
	rec := doRequest(t, mux, http.MethodPost, "/repos/missing/scopes", `{"name":"cli"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST missing repo scope = %d, 期望 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/missing/scopes", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET missing repo scopes = %d, 期望 404", rec.Code)
	}

	rec = doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes",
		`{"name":"cli","dir":"src/cli","language":"rust"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST scope = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	var created Scope
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if created.ID == "" || created.Repo != "qtcloud-devops" || created.Name != "cli" || created.Dir != "src/cli" || created.Language != "rust" {
		t.Errorf("scope = %+v", created)
	}

	// 重复 scope。
	rec = doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"cli"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复 scope = %d, 期望 409", rec.Code)
	}

	// 查看与列表。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET scope = %d（body: %s）", rec.Code, rec.Body.String())
	}
	createScope(t, mux, "qtcloud-devops", "provider")
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes", "")
	var scopes []Scope
	if err := json.Unmarshal(rec.Body.Bytes(), &scopes); err != nil {
		t.Fatalf("scope 列表不是合法 JSON: %v", err)
	}
	if len(scopes) != 2 || scopes[0].Name != "cli" || scopes[1].Name != "provider" {
		t.Errorf("scope 列表 = %+v，期望按名称排序", scopes)
	}
}

func TestPatchScope(t *testing.T) {
	st, err := storage.New(storage.Config{Driver: "file", Path: t.TempDir()})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := NewService(st)
	t0 := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return t0 }
	mux := http.NewServeMux()
	svc.Register(mux)
	createRepo(t, mux, "qtcloud-infra")
	created := createScope(t, mux, "qtcloud-infra", "cli")

	// 仓库 / scope 不存在。
	rec := doRequest(t, mux, http.MethodPatch, "/repos/missing/scopes/cli", `{"language":"rust"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("PATCH missing repo = %d, 期望 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-infra/scopes/missing", `{"language":"rust"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("PATCH missing scope = %d, 期望 404", rec.Code)
	}

	t1 := t0.Add(time.Minute)
	svc.now = func() time.Time { return t1 }

	// 按需更新：只给 language，dir 保持原值。
	rec = doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-infra/scopes/cli", `{"language":" rust "}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH scope = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var updated Scope
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if updated.ID != created.ID || updated.Repo != "qtcloud-infra" || updated.Name != "cli" || updated.Language != "rust" {
		t.Errorf("PATCH 后 scope = %+v", updated)
	}
	if !updated.CreatedAt.Equal(t0) || !updated.UpdatedAt.Equal(t1) {
		t.Errorf("时间戳 = %v / %v, 期望 %v / %v", updated.CreatedAt, updated.UpdatedAt, t0, t1)
	}

	// 补 dir，language 保持。
	rec = doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-infra/scopes/cli", `{"dir":"src/cli"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH dir = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if updated.Dir != "src/cli" || updated.Language != "rust" {
		t.Errorf("PATCH dir 后 scope = %+v, 期望 dir=src/cli language=rust", updated)
	}

	// 空串清空。
	rec = doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-infra/scopes/cli", `{"language":""}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH clear = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var cleared Scope
	if err := json.Unmarshal(rec.Body.Bytes(), &cleared); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if cleared.Language != "" || cleared.Dir != "src/cli" {
		t.Errorf("清空 language 后 scope = %+v", cleared)
	}

	// 非法请求：未知字段 / 非法 JSON。
	for _, body := range []string{`{"name":"new-name"}`, `{"repo":"x"}`, `not-json`} {
		rec = doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-infra/scopes/cli", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("PATCH scope %s = %d, 期望 400", body, rec.Code)
		}
	}
}

func TestCreateScopeValidation(t *testing.T) {
	mux := newTestMux(t)
	createRepo(t, mux, "qtcloud-devops")
	for _, body := range []string{`{"name":""}`, `{"name":"bad name"}`, `not-json`} {
		rec := doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("POST scope %s = %d, 期望 400", body, rec.Code)
		}
	}
}

func TestScopePackage(t *testing.T) {
	mux := newTestMux(t)
	createRepo(t, mux, "quanttide-auth-toolkit")
	createRepo(t, mux, "qtcloud-auth")

	rec := doRequest(t, mux, http.MethodPost, "/repos/quanttide-auth-toolkit/scopes",
		`{"name":"typescript","dir":"packages/typescript","language":"typescript","package":" quanttide-auth "}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST scope = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	var ts Scope
	if err := json.Unmarshal(rec.Body.Bytes(), &ts); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if ts.Package != "quanttide-auth" {
		t.Errorf("package = %q, 期望 quanttide-auth（trim）", ts.Package)
	}

	// 同一 language 下 package 唯一：别的仓库同语言 scope 不能占用同名包。
	rec = doRequest(t, mux, http.MethodPost, "/repos/qtcloud-auth/scopes",
		`{"name":"lite","language":"typescript","package":"quanttide-auth"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("同语言重复 package = %d, 期望 409（body: %s）", rec.Code, rec.Body.String())
	}

	// 不同语言允许同名包（如 npm / crates / PyPI 的 quanttide-core）。
	rec = doRequest(t, mux, http.MethodPost, "/repos/qtcloud-auth/scopes",
		`{"name":"cli","language":"rust","package":"quanttide-auth"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("跨语言同名 package = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}

	// PATCH 设置 / 同语言冲突 / 自身保留 / 清空。
	rec = doRequest(t, mux, http.MethodPost, "/repos/quanttide-auth-toolkit/scopes",
		`{"name":"react","language":"typescript"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST react scope = %d（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodPatch, "/repos/quanttide-auth-toolkit/scopes/react",
		`{"package":"react-quanttide-auth"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH package = %d（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodPatch, "/repos/quanttide-auth-toolkit/scopes/react",
		`{"package":"quanttide-auth"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("PATCH 冲突 package = %d, 期望 409", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodPatch, "/repos/quanttide-auth-toolkit/scopes/react",
		`{"package":"react-quanttide-auth"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH 自身 package = %d, 期望 200", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodPatch, "/repos/quanttide-auth-toolkit/scopes/react", `{"package":""}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH 清空 package = %d, 期望 200", rec.Code)
	}
	var cleared Scope
	if err := json.Unmarshal(rec.Body.Bytes(), &cleared); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if cleared.Package != "" {
		t.Errorf("清空后 package = %q, 期望空", cleared.Package)
	}
}

func TestVersionLifecycle(t *testing.T) {
	mux := newTestMux(t)
	createRepo(t, mux, "qtcloud-devops")
	createScope(t, mux, "qtcloud-devops", "cli")

	// 初始为空数组。
	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("GET versions = %d %s, 期望 200 []", rec.Code, rec.Body.String())
	}

	rec = doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes/cli/versions",
		`{"version":"v0.12.0"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST version = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	var created Version
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if created.ID == "" || created.Repo != "qtcloud-devops" || created.Scope != "cli" ||
		created.Version != "v0.12.0" || created.Prerelease {
		t.Errorf("version = %+v", created)
	}
	if created.Lifecycle != LifecyclePlanned {
		t.Errorf("lifecycle = %q, 期望 %q（缺省）", created.Lifecycle, LifecyclePlanned)
	}

	// 预发布版。
	createVersion(t, mux, "qtcloud-devops", "cli", "v0.13.0-alpha.1")
	// 查看。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v0.12.0", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET version = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var got Version
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if got.Version != "v0.12.0" {
		t.Errorf("version = %+v", got)
	}

	// 列表排序 + 预发布标记。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions", "")
	var versions []Version
	if err := json.Unmarshal(rec.Body.Bytes(), &versions); err != nil {
		t.Fatalf("version 列表不是合法 JSON: %v", err)
	}
	if len(versions) != 2 || versions[0].Version != "v0.12.0" || versions[0].Prerelease ||
		versions[1].Version != "v0.13.0-alpha.1" || !versions[1].Prerelease {
		t.Errorf("versions = %+v", versions)
	}

	// 重复版本。
	rec = doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes/cli/versions",
		`{"version":"v0.12.0"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复 version = %d, 期望 409", rec.Code)
	}

	// 同一版本号可在另一个 scope 下存在。
	createScope(t, mux, "qtcloud-devops", "provider")
	createVersion(t, mux, "qtcloud-devops", "provider", "v0.12.0")

	// 版本号校验。
	for _, v := range []string{"", "0.12.0", "v0.12", "cli/v0.12.0"} {
		rec = doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes/cli/versions",
			`{"version":"`+v+`"}`)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("POST version %q = %d, 期望 400", v, rec.Code)
		}
	}
}

func TestVersionNotFound(t *testing.T) {
	mux := newTestMux(t)
	createRepo(t, mux, "qtcloud-devops")

	// scope 不存在。
	rec := doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes/missing/versions",
		`{"version":"v0.12.0"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST missing scope version = %d, 期望 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/missing/versions", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET missing scope versions = %d, 期望 404", rec.Code)
	}

	// 版本不存在。
	createScope(t, mux, "qtcloud-devops", "cli")
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v9.9.9", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET missing version = %d, 期望 404", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "not_found" {
		t.Errorf("错误码 = %q, 期望 not_found", code)
	}
}

func TestRepoDefaultScope(t *testing.T) {
	mux := newTestMux(t)
	createRepo(t, mux, "qtcloud-devops")

	// 缺省 default_scope 为 root。
	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET repo = %d", rec.Code)
	}
	var repo Repo
	if err := json.Unmarshal(rec.Body.Bytes(), &repo); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if repo.DefaultScope != DefaultScopeName {
		t.Errorf("default_scope = %q, 期望 %q", repo.DefaultScope, DefaultScopeName)
	}

	// 显式 default_scope。
	rec = doRequest(t, mux, http.MethodPost, "/repos", `{"name":"other","default_scope":"trunk"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST 自定义 default_scope = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var other Repo
	if err := json.Unmarshal(rec.Body.Bytes(), &other); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if other.DefaultScope != "trunk" {
		t.Errorf("default_scope = %q, 期望 trunk", other.DefaultScope)
	}

	// 列表里每个仓库都带显式 default_scope。
	rec = doRequest(t, mux, http.MethodGet, "/repos", "")
	var list []Repo
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(list) != 2 || list[0].DefaultScope == "" || list[1].DefaultScope == "" {
		t.Errorf("list = %+v", list)
	}
}

func TestNormalizeRepo(t *testing.T) {
	legacy := &Repo{Name: "qtcloud-devops"}
	normalizeRepo(legacy)
	if legacy.DefaultScope != DefaultScopeName {
		t.Errorf("存量仓库应归一化为 %q，得到 %q", DefaultScopeName, legacy.DefaultScope)
	}
	custom := &Repo{Name: "other", DefaultScope: "trunk"}
	normalizeRepo(custom)
	if custom.DefaultScope != "trunk" {
		t.Errorf("显式 default_scope 不应被覆盖: %q", custom.DefaultScope)
	}
}

func TestNormalizeLifecycle(t *testing.T) {
	if got := normalizeLifecycle(""); got != LifecyclePlanned {
		t.Errorf("空 lifecycle 应归一化为 %q，得到 %q", LifecyclePlanned, got)
	}
	if got := normalizeLifecycle(LifecycleYanked); got != LifecycleYanked {
		t.Errorf("显式 lifecycle 不应被覆盖: %q", got)
	}
}

func TestVersionLifecycleFilter(t *testing.T) {
	mux := newTestMux(t)
	createRepo(t, mux, "qtcloud-devops")
	createScope(t, mux, "qtcloud-devops", "cli")

	created := createVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
	if created.Lifecycle != LifecyclePlanned {
		t.Errorf("缺省 lifecycle = %q, 期望 %q", created.Lifecycle, LifecyclePlanned)
	}
	for _, step := range []struct {
		version   string
		lifecycle Lifecycle
	}{
		{"v0.15.0", LifecycleReleased},
		{"v0.16.0", LifecycleYanked},
	} {
		rec := doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes/cli/versions",
			`{"version":"`+step.version+`","lifecycle":"`+string(step.lifecycle)+`"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST version %s = %d（body: %s）", step.version, rec.Code, rec.Body.String())
		}
		var v Version
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
			t.Fatalf("响应不是合法 JSON: %v", err)
		}
		if v.Lifecycle != step.lifecycle {
			t.Errorf("lifecycle = %q, 期望 %q", v.Lifecycle, step.lifecycle)
		}
	}

	// 非法 lifecycle 400。
	rec := doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes/cli/versions",
		`{"version":"v0.17.0","lifecycle":"draft"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 lifecycle = %d, 期望 400", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "invalid_request" {
		t.Errorf("错误码 = %q", code)
	}

	list := func(query string) (int, []Version) {
		t.Helper()
		rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions"+query, "")
		if rec.Code != http.StatusOK {
			return rec.Code, nil
		}
		var out []Version
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("响应不是合法 JSON: %v", err)
		}
		return rec.Code, out
	}

	if _, all := list(""); len(all) != 3 {
		t.Errorf("全量 versions = %d, 期望 3", len(all))
	}
	if _, got := list("?lifecycle=released"); len(got) != 1 || got[0].Version != "v0.15.0" {
		t.Errorf("lifecycle=released 过滤 = %+v", got)
	}
	if _, got := list("?lifecycle=yanked"); len(got) != 1 || got[0].Version != "v0.16.0" {
		t.Errorf("lifecycle=yanked 过滤 = %+v", got)
	}
	if _, got := list("?lifecycle=planned"); len(got) != 1 || got[0].Version != "v0.14.0" {
		t.Errorf("lifecycle=planned 过滤 = %+v", got)
	}
	if code, _ := list("?lifecycle=bogus"); code != http.StatusBadRequest {
		t.Errorf("非法 lifecycle 过滤 = %d, 期望 400", code)
	}
}

func TestScopeCIWorkflow(t *testing.T) {
	mux := newTestMux(t)
	createRepo(t, mux, "qtcloud-devops")
	rec := doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes",
		`{"name":"cli","dir":"src/cli","language":"rust","ci_workflow":" release-cli "}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST scope = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	var out Scope
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if out.CIWorkflow != "release-cli" {
		t.Errorf("CIWorkflow = %q, 期望 release-cli", out.CIWorkflow)
	}

	rec = doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-devops/scopes/cli", `{"ci_workflow":" deploy-cli "}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH ci_workflow = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if out.CIWorkflow != "deploy-cli" {
		t.Errorf("PATCH 后 CIWorkflow = %q, 期望 deploy-cli", out.CIWorkflow)
	}

	rec = doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-devops/scopes/cli", `{"ci_workflow":""}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH 清空 ci_workflow = %d", rec.Code)
	}
	out = Scope{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if out.CIWorkflow != "" {
		t.Errorf("清空后 CIWorkflow = %q, 期望空", out.CIWorkflow)
	}
}

func TestCreateScopeRejectsReservedName(t *testing.T) {
	mux := newTestMux(t)
	createRepo(t, mux, "qtcloud-devops")
	rec := doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"drift"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("保留 scope 名 = %d, 期望 400（body: %s）", rec.Code, rec.Body.String())
	}
	if code, msg := decodeError(t, rec); code != "invalid_request" || !strings.Contains(msg, "保留名") {
		t.Errorf("错误 = %s: %s", code, msg)
	}
}

func TestSetLifecycleAndLists(t *testing.T) {
	st, err := storage.New(storage.Config{Driver: "file", Path: t.TempDir()})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	mux := http.NewServeMux()
	svc := NewService(st)
	svc.Register(mux)
	createRepo(t, mux, "qtcloud-devops")
	createScope(t, mux, "qtcloud-devops", "cli")
	createVersion(t, mux, "qtcloud-devops", "cli", "v1.0.0")

	updated, err := svc.SetLifecycle("qtcloud-devops", "cli", "v1.0.0", LifecycleYanked)
	if err != nil {
		t.Fatalf("SetLifecycle: %v", err)
	}
	if updated.Lifecycle != LifecycleYanked {
		t.Errorf("lifecycle = %q, 期望 yanked", updated.Lifecycle)
	}
	if _, err := svc.SetLifecycle("qtcloud-devops", "cli", "v9.9.9", LifecycleReleased); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("未登记版本 SetLifecycle err = %v, 期望 ErrNotFound", err)
	}

	versions, err := svc.ListVersions("qtcloud-devops", "cli")
	if err != nil || len(versions) != 1 || versions[0].Lifecycle != LifecycleYanked {
		t.Errorf("ListVersions = %+v, err = %v", versions, err)
	}
	scopes, err := svc.ListScopes("qtcloud-devops")
	if err != nil || len(scopes) != 1 || scopes[0].Name != "cli" {
		t.Errorf("ListScopes = %+v, err = %v", scopes, err)
	}
	repos, err := svc.ListRepos()
	if err != nil || len(repos) != 1 || repos[0].DefaultScope != DefaultScopeName {
		t.Errorf("ListRepos = %+v, err = %v", repos, err)
	}
}
