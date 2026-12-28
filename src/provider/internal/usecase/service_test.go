package usecase

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
)

func newTestMuxWithService(t *testing.T) (*http.ServeMux, *Service) {
	t.Helper()
	st, err := storage.New(storage.Config{Driver: "file", Path: t.TempDir()})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := NewService(st)
	mux := http.NewServeMux()
	registry.NewService(st).Register(mux)
	svc.Register(mux)
	return mux, svc
}

func newTestMux(t *testing.T) *http.ServeMux {
	t.Helper()
	mux, _ := newTestMuxWithService(t)
	return mux
}

func doRequest(t *testing.T, mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func seedRepoScope(t *testing.T, mux *http.ServeMux) {
	t.Helper()
	for _, step := range []struct{ method, path, body string }{
		{http.MethodPost, "/repos", `{"name":"qtcloud-devops"}`},
		{http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"cli","dir":"src/cli","language":"rust"}`},
	} {
		rec := doRequest(t, mux, step.method, step.path, step.body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s %s = %d, 期望 201（body: %s）", step.method, step.path, rec.Code, rec.Body.String())
		}
	}
}

func seedVersion(t *testing.T, mux *http.ServeMux, repoName, scopeName, version string) {
	t.Helper()
	rec := doRequest(t, mux, http.MethodPost,
		"/repos/"+repoName+"/scopes/"+scopeName+"/versions",
		`{"version":"`+version+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST version %s = %d, 期望 201（body: %s）", version, rec.Code, rec.Body.String())
	}
}

func useCasePath(repoName, scopeName, version string) string {
	return "/repos/" + repoName + "/scopes/" + scopeName + "/versions/" + version + "/use-case"
}

func decodeUseCase(t *testing.T, rec *httptest.ResponseRecorder) UseCaseResponse {
	t.Helper()
	var out UseCaseResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v（body: %s）", err, rec.Body.String())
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

func TestUpsertUseCaseFlow(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := useCasePath("qtcloud-devops", "cli", "v0.15.0")

	// 未上报 404。
	rec := doRequest(t, mux, http.MethodGet, path, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET 未上报 use case = %d, 期望 404（body: %s）", rec.Code, rec.Body.String())
	}

	// PUT 首次创建 201。
	body := `{"cases":[{"key":" login-success ","title":" 登录成功返回令牌 ","status":" passed ","evidence":" audit/1 "},{"key":"login-wrong","title":"错误密码被拒绝"}],"reported_by":" ci "}`
	rec = doRequest(t, mux, http.MethodPut, path, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT 首次 = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	created := decodeUseCase(t, rec)
	if created.ID == "" || created.Repo != "qtcloud-devops" || created.Scope != "cli" ||
		created.Version != "v0.15.0" || created.Prerelease {
		t.Errorf("UseCase 标准字段 = %+v", created)
	}
	if created.ReportedBy != "ci" {
		t.Errorf("reported_by = %q, 期望 ci", created.ReportedBy)
	}
	if len(created.Cases) != 2 {
		t.Fatalf("cases 数量 = %d, 期望 2", len(created.Cases))
	}
	first := created.Cases[0]
	if first.Key != "login-success" || first.Title != "登录成功返回令牌" ||
		first.Status != StatusPassed || first.Evidence != "audit/1" {
		t.Errorf("第 1 个用例 = %+v", first)
	}
	second := created.Cases[1]
	if second.Key != "login-wrong" || second.Status != StatusPlanned || second.Evidence != "" {
		t.Errorf("第 2 个用例 = %+v", second)
	}
	wantSummary := Summary{Total: 2, Planned: 1, Passed: 1}
	if created.Summary != wantSummary {
		t.Errorf("summary = %+v, 期望 %+v", created.Summary, wantSummary)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() || created.ReportedAt.IsZero() {
		t.Error("应填充时间戳")
	}

	// GET 读取。
	rec = doRequest(t, mux, http.MethodGet, path, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET use case = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if got := decodeUseCase(t, rec); got.ID != created.ID || len(got.Cases) != 2 || got.Summary != wantSummary {
		t.Errorf("读取结果 = %+v", got)
	}

	// 列表包含。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/use-cases", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET use-cases = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var list []UseCaseResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("列表不是合法 JSON: %v", err)
	}
	if len(list) != 1 || list[0].ID != created.ID || list[0].Summary != wantSummary {
		t.Errorf("列表 = %+v", list)
	}

	// 再次 PUT 为覆盖：200，同 id、created_at 不变，key 对应同一用例。
	rec = doRequest(t, mux, http.MethodPut, path,
		`{"cases":[{"key":"login-wrong","title":"错误密码被拒绝","status":"failed"}],"reported_by":"agent"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT 覆盖 = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	updated := decodeUseCase(t, rec)
	if updated.ID != created.ID || !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("覆盖应保留 id / created_at：%+v", updated)
	}
	if len(updated.Cases) != 1 || updated.Cases[0].Key != "login-wrong" ||
		updated.Cases[0].Status != StatusFailed || updated.ReportedBy != "agent" {
		t.Errorf("覆盖后 = %+v", updated)
	}
	if updated.Summary != (Summary{Total: 1, Failed: 1}) {
		t.Errorf("覆盖后 summary = %+v", updated.Summary)
	}
}

func TestEmptyUseCaseAndPrerelease(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0-rc.1")
	path := useCasePath("qtcloud-devops", "cli", "v0.15.0-rc.1")

	rec := doRequest(t, mux, http.MethodPut, path, `{}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT 空体 = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"cases":[]`) {
		t.Errorf("空 cases 应为 []：%s", rec.Body.String())
	}
	got := decodeUseCase(t, rec)
	if !got.Prerelease {
		t.Error("v0.15.0-rc.1 应标记 prerelease=true")
	}
	if got.ReportedBy != "" || len(got.Cases) != 0 {
		t.Errorf("空 use case = %+v", got)
	}
	if got.Summary != (Summary{}) {
		t.Errorf("空 use case summary = %+v, 期望全 0", got.Summary)
	}
	if got.ReportedAt.IsZero() {
		t.Error("空 use case 也应写 reported_at")
	}
}

func TestPutReplacesClearsFields(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := useCasePath("qtcloud-devops", "cli", "v0.15.0")

	rec := doRequest(t, mux, http.MethodPut, path,
		`{"cases":[{"key":"a","title":"t","status":"passed"}],"reported_by":"ci"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d（body: %s）", rec.Code, rec.Body.String())
	}
	created := decodeUseCase(t, rec)

	// 整份替换：未提供字段按清空处理。
	rec = doRequest(t, mux, http.MethodPut, path, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT 空体覆盖 = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	cleared := decodeUseCase(t, rec)
	if cleared.ReportedBy != "" || len(cleared.Cases) != 0 || cleared.Summary != (Summary{}) {
		t.Errorf("整份替换应清空未提供字段：%+v", cleared)
	}
	if cleared.ID != created.ID || !cleared.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("应保留 id / created_at：%+v", cleared)
	}
}

func TestSummaryCounts(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := useCasePath("qtcloud-devops", "cli", "v0.15.0")

	body := `{"cases":[
		{"key":"a","title":"t1","status":"planned"},
		{"key":"b","title":"t2","status":"passed"},
		{"key":"c","title":"t3","status":"failed"},
		{"key":"d","title":"t4","status":"skipped"},
		{"key":"e","title":"t5"}
	]}`
	rec := doRequest(t, mux, http.MethodPut, path, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d（body: %s）", rec.Code, rec.Body.String())
	}
	got := decodeUseCase(t, rec)
	want := Summary{Total: 5, Planned: 2, Passed: 1, Failed: 1, Skipped: 1}
	if got.Summary != want {
		t.Errorf("summary = %+v, 期望 %+v", got.Summary, want)
	}
}

func TestPutValidation(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := useCasePath("qtcloud-devops", "cli", "v0.15.0")

	bodies := []string{
		`not-json`,
		// 版本控制概念一律按未知字段拒绝。
		`{"commits":[{"sha":"abc"}]}`,
		`{"branch":"main"}`,
		`{"ref":"refs/heads/main"}`,
		`{"head":"abc"}`,
		`{"base":"v0.14.0"}`,
		`{"sha":"abc"}`,
		`{"url":"https://example.com/x"}`,
		`{"author":"bot"}`,
		// 服务端字段。
		`{"summary":{"total":1}}`,
		`{"id":"x"}`,
		`{"progress":{"done":1,"total":1}}`,
		// cases 校验。
		`{"cases":[{"key":" ","title":"t"}]}`,
		`{"cases":[{"key":"a","title":" "}]}`,
		`{"cases":[{"key":"a","title":"t"},{"key":" a ","title":"t2"}]}`,
		`{"cases":[{"key":"a","title":"t","status":"ok"}]}`,
		`{"cases":[{"key":"a","title":"t","sha":"abc"}]}`,
		`{"cases":[{"key":"a","title":"t","id":"x"}]}`,
	}
	for _, body := range bodies {
		rec := doRequest(t, mux, http.MethodPut, path, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("PUT %s = %d, 期望 400", body, rec.Code)
			continue
		}
		if code, _ := decodeError(t, rec); code != "invalid_request" {
			t.Errorf("错误码 = %q, 期望 invalid_request", code)
		}
	}
}

func TestRegistryPrerequisite(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")

	// 仓库不存在。
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/repos/missing/scopes/cli/use-cases", ""},
		{http.MethodGet, useCasePath("missing", "cli", "v0.15.0"), ""},
		{http.MethodPut, useCasePath("missing", "cli", "v0.15.0"), `{}`},
	} {
		rec := doRequest(t, mux, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, 期望 404", tc.method, tc.path, rec.Code)
		}
	}

	// scope 不存在。
	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/missing/use-cases", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET missing scope use-cases = %d, 期望 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodPut, useCasePath("qtcloud-devops", "missing", "v0.15.0"), `{}`)
	if rec.Code != http.StatusNotFound {
		t.Errorf("PUT missing scope use case = %d, 期望 404", rec.Code)
	}

	// 版本不存在：use case 不隐式创建版本。
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPut, useCasePath("qtcloud-devops", "cli", "v9.9.9"), `{}`},
		{http.MethodGet, useCasePath("qtcloud-devops", "cli", "v9.9.9"), ""},
		{http.MethodDelete, useCasePath("qtcloud-devops", "cli", "v9.9.9"), ""},
	} {
		rec := doRequest(t, mux, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, 期望 404", tc.method, tc.path, rec.Code)
		}
		if code, _ := decodeError(t, rec); code != "not_found" {
			t.Errorf("错误码 = %q, 期望 not_found", code)
		}
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions", "")
	var versions []registry.Version
	if err := json.Unmarshal(rec.Body.Bytes(), &versions); err != nil {
		t.Fatalf("versions 不是合法 JSON: %v", err)
	}
	if len(versions) != 1 || versions[0].Version != "v0.15.0" {
		t.Errorf("versions = %+v，use case 不应创建版本", versions)
	}
}

func TestUseCaseNotFoundForExistingVersion(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := useCasePath("qtcloud-devops", "cli", "v0.15.0")

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, path},
		{http.MethodDelete, path},
	} {
		rec := doRequest(t, mux, tc.method, tc.path, "")
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, 期望 404", tc.method, tc.path, rec.Code)
		}
		if code, _ := decodeError(t, rec); code != "not_found" {
			t.Errorf("错误码 = %q, 期望 not_found", code)
		}
	}
}

func TestListSortedAndScoped(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	for _, v := range []string{"v0.13.0", "v0.12.0", "v0.15.0-rc.1"} {
		seedVersion(t, mux, "qtcloud-devops", "cli", v)
	}
	rec := doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"provider"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST provider scope = %d", rec.Code)
	}
	seedVersion(t, mux, "qtcloud-devops", "provider", "v0.1.0")

	for _, v := range []string{"v0.13.0", "v0.12.0", "v0.15.0-rc.1"} {
		rec = doRequest(t, mux, http.MethodPut, useCasePath("qtcloud-devops", "cli", v), `{}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("PUT %s = %d（body: %s）", v, rec.Code, rec.Body.String())
		}
	}
	if rec := doRequest(t, mux, http.MethodPut, useCasePath("qtcloud-devops", "provider", "v0.1.0"), `{}`); rec.Code != http.StatusCreated {
		t.Fatalf("PUT provider use case = %d", rec.Code)
	}

	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/use-cases", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET use-cases = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var list []UseCaseResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("列表不是合法 JSON: %v", err)
	}
	want := []string{"v0.12.0", "v0.13.0", "v0.15.0-rc.1"}
	if len(list) != len(want) {
		t.Fatalf("列表长度 = %d, 期望 %d（%+v）", len(list), len(want), list)
	}
	for i, w := range want {
		if list[i].Version != w {
			t.Errorf("第 %d 个版本 = %s, 期望 %s", i, list[i].Version, w)
		}
	}
	if !list[2].Prerelease || list[0].Prerelease {
		t.Errorf("prerelease 标记 = %+v", list)
	}

	// 空 scope 返回 []。
	rec = doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"empty"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST empty scope = %d", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/empty/use-cases", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("空 scope 列表 = %s, 期望 []", rec.Body.String())
	}
}

func TestDeleteUseCase(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := useCasePath("qtcloud-devops", "cli", "v0.15.0")
	if rec := doRequest(t, mux, http.MethodPut, path, `{"cases":[{"key":"a","title":"t"}]}`); rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d", rec.Code)
	}

	rec := doRequest(t, mux, http.MethodDelete, path, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE use case = %d, 期望 204（body: %s）", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("204 不应有响应体: %q", rec.Body.String())
	}
	if rec := doRequest(t, mux, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("删除后 GET = %d, 期望 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/use-cases", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("删除后列表 = %s, 期望 []", rec.Body.String())
	}
}

func TestTimestampsOnUpsert(t *testing.T) {
	mux, svc := newTestMuxWithService(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := useCasePath("qtcloud-devops", "cli", "v0.15.0")

	t0 := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return t0 }
	rec := doRequest(t, mux, http.MethodPut, path, `{"cases":[{"key":"a","title":"t"}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d（body: %s）", rec.Code, rec.Body.String())
	}
	created := decodeUseCase(t, rec)
	if !created.CreatedAt.Equal(t0) || !created.UpdatedAt.Equal(t0) || !created.ReportedAt.Equal(t0) {
		t.Fatalf("首次时间戳 = %v / %v / %v, 期望 %v", created.CreatedAt, created.UpdatedAt, created.ReportedAt, t0)
	}

	t1 := t0.Add(5 * time.Minute)
	svc.now = func() time.Time { return t1 }
	rec = doRequest(t, mux, http.MethodPut, path, `{"cases":[{"key":"b","title":"t2"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT 覆盖 = %d（body: %s）", rec.Code, rec.Body.String())
	}
	updated := decodeUseCase(t, rec)
	if !updated.CreatedAt.Equal(t0) {
		t.Errorf("created_at 不应变：%v", updated.CreatedAt)
	}
	if !updated.UpdatedAt.Equal(t1) || !updated.ReportedAt.Equal(t1) {
		t.Errorf("覆盖应刷新 updated_at / reported_at：%v / %v", updated.UpdatedAt, updated.ReportedAt)
	}
}

func TestKeyFormatValidation(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := useCasePath("qtcloud-devops", "cli", "v0.15.0")

	for _, key := range []string{"a", "auth.login", "plan.item.create", "auth.login-v2", "x1.y2-z"} {
		body := `{"cases":[{"key":"` + key + `","title":"t"}]}`
		rec := doRequest(t, mux, http.MethodPut, path, body)
		if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Errorf("key %q 应合法，PUT = %d（body: %s）", key, rec.Code, rec.Body.String())
		}
	}
	for _, key := range []string{
		"Auth.login",    // 大写
		"auth..login",   // 空段
		"auth.",         // 尾点
		".auth",         // 首点
		"auth.login_v2", // 下划线
		"auth.login!",   // 非法字符
		"auth.-login",   // 段首连字符
		"auth.login-",   // 尾连字符
		"1auth.login",   // 数字开头
		strings.Repeat("a", 65),
	} {
		body := `{"cases":[{"key":"` + key + `","title":"t"}]}`
		rec := doRequest(t, mux, http.MethodPut, path, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("key %q 应非法，PUT = %d（body: %s）", key, rec.Code, rec.Body.String())
		}
	}
}

func TestGroupCriteriaAndOrder(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := useCasePath("qtcloud-devops", "cli", "v0.15.0")

	body := `{"cases":[
		{"key":"auth.login","title":"登录","group":" auth ","status":"passed","criteria":{"given":[" 已注册用户 "],"when":[" 提交正确凭证 "],"then":[" 返回令牌 "]}},
		{"key":"plan.item.create","title":"新增条目","group":"plan","criteria":{"then":["progress.total 加 1"]}},
		{"key":"plan.item.patch","title":"修改条目"}
	]}`
	rec := doRequest(t, mux, http.MethodPut, path, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d（body: %s）", rec.Code, rec.Body.String())
	}
	got := decodeUseCase(t, rec)
	if len(got.Cases) != 3 {
		t.Fatalf("cases 长度 = %d, 期望 3", len(got.Cases))
	}
	wantKeys := []string{"auth.login", "plan.item.create", "plan.item.patch"}
	for i, want := range wantKeys {
		if got.Cases[i].Key != want {
			t.Errorf("cases[%d].key = %q, 期望 %q（顺序即优先级，应保留）", i, got.Cases[i].Key, want)
		}
	}
	if got.Cases[0].Group != "auth" {
		t.Errorf("group 应 trim: %q", got.Cases[0].Group)
	}
	if c := got.Cases[0].Criteria; c == nil || !slices.Equal(c.Given, []string{"已注册用户"}) ||
		!slices.Equal(c.When, []string{"提交正确凭证"}) || !slices.Equal(c.Then, []string{"返回令牌"}) {
		t.Errorf("criteria 应 trim 后落库: %+v", c)
	}
	if c := got.Cases[1].Criteria; c == nil || len(c.Given) != 0 || len(c.When) != 0 || len(c.Then) != 1 {
		t.Errorf("criteria 可只给 then: %+v", c)
	}
	if got.Cases[2].Criteria != nil || got.Cases[2].Group != "" {
		t.Errorf("未提供 group / criteria 时应为空: %+v", got.Cases[2])
	}

	for _, body := range []string{
		`{"cases":[{"key":"auth.login","title":"t","criteria":{"given":["g"]}}]}`,
		`{"cases":[{"key":"auth.login","title":"t","criteria":{}}]}`,
		`{"cases":[{"key":"auth.login","title":"t","criteria":{"then":[""]}}]}`,
		`{"cases":[{"key":"auth.login","title":"t","criteria":{"when":[" "],"then":["ok"]}}]}`,
	} {
		rec := doRequest(t, mux, http.MethodPut, path, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("criteria 非法应 400: %s → %d（body: %s）", body, rec.Code, rec.Body.String())
		}
	}
}

func decodeCatalog(t *testing.T, rec *httptest.ResponseRecorder) CatalogResponse {
	t.Helper()
	var out CatalogResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("catalog 响应不是合法 JSON: %v（body: %s）", err, rec.Body.String())
	}
	return out
}

func TestCatalogAggregation(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	for _, v := range []string{"v0.1.0-beta.3", "v0.1.0-beta.4", "v0.1.0-beta.5"} {
		seedVersion(t, mux, "qtcloud-devops", "cli", v)
	}
	put := func(v, body string) {
		rec := doRequest(t, mux, http.MethodPut, useCasePath("qtcloud-devops", "cli", v), body)
		if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Fatalf("PUT %s = %d（body: %s）", v, rec.Code, rec.Body.String())
		}
	}
	put("v0.1.0-beta.3", `{"cases":[
		{"key":"auth.login","title":"登录","group":"auth","status":"passed","criteria":{"then":["返回令牌"]}},
		{"key":"plan.create","title":"创建规划","group":"plan","status":"failed","criteria":{"then":["返回 plan"]}}
	]}`)
	put("v0.1.0-beta.4", `{"cases":[
		{"key":"plan.create","title":"创建规划","group":"plan","status":"passed","criteria":{"then":["返回 plan"]}},
		{"key":"auth.login","title":"用户登录","group":"auth","status":"passed","criteria":{"then":["返回令牌"]}},
		{"key":"release.publish","title":"发布","group":"release","status":"planned"}
	]}`)

	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/use-cases/catalog", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET catalog = %d（body: %s）", rec.Code, rec.Body.String())
	}
	got := decodeCatalog(t, rec)
	if got.Repo != "qtcloud-devops" || got.Scope != "cli" {
		t.Errorf("repo/scope = %q/%q", got.Repo, got.Scope)
	}
	if want := []string{"v0.1.0-beta.3", "v0.1.0-beta.4"}; !slices.Equal(got.Versions, want) {
		t.Errorf("versions = %v, 期望 %v（beta.5 无 use case 不参与）", got.Versions, want)
	}
	gotKeys := make([]string, 0, len(got.Capabilities))
	for _, c := range got.Capabilities {
		gotKeys = append(gotKeys, c.Key)
	}
	if want := []string{"plan.create", "auth.login", "release.publish"}; !slices.Equal(gotKeys, want) {
		t.Errorf("capabilities 顺序 = %v, 期望 %v（最新快照优先）", gotKeys, want)
	}
	byKey := make(map[string]CatalogCapability, len(got.Capabilities))
	for _, c := range got.Capabilities {
		byKey[c.Key] = c
	}
	if c := byKey["plan.create"]; c.Status != "passed" || c.LatestVersion != "v0.1.0-beta.4" || c.Order != 0 ||
		!slices.Equal(c.Versions, []string{"v0.1.0-beta.3", "v0.1.0-beta.4"}) || len(c.MissingVersions) != 0 {
		t.Errorf("plan.create = %+v", c)
	}
	if c := byKey["auth.login"]; c.Order != 1 || c.Title != "用户登录" || c.Criteria == nil {
		t.Errorf("auth.login = %+v", c)
	}
	if c := byKey["release.publish"]; c.Status != "planned" || c.LatestVersion != "v0.1.0-beta.4" || c.Order != 2 ||
		!slices.Equal(c.Versions, []string{"v0.1.0-beta.4"}) || !slices.Equal(c.MissingVersions, []string{"v0.1.0-beta.3"}) {
		t.Errorf("release.publish = %+v", c)
	}
	if got.Summary.Total != 3 || got.Summary.Passed != 2 || got.Summary.Planned != 1 || got.Summary.Failed != 0 || got.Summary.Versions != 2 {
		t.Errorf("summary = %+v", got.Summary)
	}
	if len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], "auth.login") || !strings.Contains(got.Warnings[0], "title") {
		t.Errorf("warnings = %v", got.Warnings)
	}
}

func TestCatalogEmptyAndNotFound(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)

	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/use-cases/catalog", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET catalog = %d（body: %s）", rec.Code, rec.Body.String())
	}
	got := decodeCatalog(t, rec)
	if len(got.Versions) != 0 || len(got.Capabilities) != 0 || len(got.Warnings) != 0 || got.Summary.Total != 0 {
		t.Errorf("空 catalog = %+v", got)
	}
	body := rec.Body.String()
	for _, want := range []string{`"versions":[]`, `"capabilities":[]`, `"warnings":[]`} {
		if !strings.Contains(body, want) {
			t.Errorf("空数组应序列化为 %s，body = %s", want, body)
		}
	}
	if rec := doRequest(t, mux, http.MethodGet, "/repos/missing/scopes/cli/use-cases/catalog", ""); rec.Code != http.StatusNotFound {
		t.Errorf("仓库不存在 = %d, 期望 404", rec.Code)
	}
}

func TestLegacyRecordFieldsCompatible(t *testing.T) {
	mux, svc := newTestMuxWithService(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")

	// 旧记录（无 group / criteria 字段）直接落库，验证读取与 catalog 兼容。
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	if _, err := svc.useCases.Create(&UseCase{
		Repo: "qtcloud-devops", Scope: "cli", Version: "v0.15.0", Prerelease: true,
		Cases:      []UseCaseItem{{Key: "a", Title: "旧用例", Status: StatusPassed}},
		ReportedAt: now, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("写入旧记录失败: %v", err)
	}
	rec := doRequest(t, mux, http.MethodGet, useCasePath("qtcloud-devops", "cli", "v0.15.0"), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("读取旧记录 = %d（body: %s）", rec.Code, rec.Body.String())
	}
	got := decodeUseCase(t, rec)
	if len(got.Cases) != 1 || got.Cases[0].Key != "a" || got.Cases[0].Group != "" || got.Cases[0].Criteria != nil {
		t.Errorf("旧记录兼容读取 = %+v", got.Cases)
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/use-cases/catalog", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog 含旧记录 = %d（body: %s）", rec.Code, rec.Body.String())
	}
	catalog := decodeCatalog(t, rec)
	if len(catalog.Capabilities) != 1 || catalog.Capabilities[0].Key != "a" || len(catalog.Warnings) != 0 {
		t.Errorf("catalog = %+v", catalog)
	}
}
