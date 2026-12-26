package dependency

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
)

func newTestMux(t *testing.T) *http.ServeMux {
	t.Helper()
	st, err := storage.New(storage.Config{Driver: "file", Path: t.TempDir()})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	mux := http.NewServeMux()
	registry.NewService(st).Register(mux)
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

// seedFixture 建两仓四 scope 三版本：qtcloud-auth/{lite,provider} 与
// quanttide-auth-toolkit/{typescript,react}。
func seedFixture(t *testing.T, mux *http.ServeMux) {
	t.Helper()
	steps := []struct{ method, path, body string }{
		{http.MethodPost, "/repos", `{"name":"qtcloud-auth"}`},
		{http.MethodPost, "/repos", `{"name":"quanttide-auth-toolkit"}`},
		{http.MethodPost, "/repos/qtcloud-auth/scopes", `{"name":"lite","dir":"src/lite","language":"typescript"}`},
		{http.MethodPost, "/repos/qtcloud-auth/scopes", `{"name":"provider","dir":"src/provider","language":"go"}`},
		{http.MethodPost, "/repos/qtcloud-auth/scopes/lite/versions", `{"version":"v0.1.3"}`},
		{http.MethodPost, "/repos/qtcloud-auth/scopes/provider/versions", `{"version":"v0.1.5-alpha.2"}`},
		{http.MethodPost, "/repos/quanttide-auth-toolkit/scopes",
			`{"name":"typescript","dir":"packages/typescript","language":"typescript","package":"quanttide-auth"}`},
		{http.MethodPost, "/repos/quanttide-auth-toolkit/scopes",
			`{"name":"react","dir":"packages/react","language":"typescript","package":"react-quanttide-auth"}`},
		{http.MethodPost, "/repos/quanttide-auth-toolkit/scopes/typescript/versions", `{"version":"v0.1.2"}`},
		{http.MethodPost, "/repos/quanttide-auth-toolkit/scopes/react/versions", `{"version":"v0.1.2"}`},
	}
	for _, step := range steps {
		rec := doRequest(t, mux, step.method, step.path, step.body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s %s = %d, 期望 201（body: %s）", step.method, step.path, rec.Code, rec.Body.String())
		}
	}
}

func depsPath(repoName, scopeName, version string) string {
	return "/repos/" + repoName + "/scopes/" + scopeName + "/versions/" + version + "/dependencies"
}

func decodeDependency(t *testing.T, rec *httptest.ResponseRecorder) Dependency {
	t.Helper()
	var out Dependency
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v（body: %s）", err, rec.Body.String())
	}
	return out
}

func decodeDependents(t *testing.T, rec *httptest.ResponseRecorder) []Dependent {
	t.Helper()
	var out []Dependent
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

func TestDependencyLifecycle(t *testing.T) {
	mux := newTestMux(t)
	seedFixture(t, mux)
	path := depsPath("qtcloud-auth", "lite", "v0.1.3")

	// 创建：code 依赖两条。
	body := `{"deps":[
		{"repo":" quanttide-auth-toolkit ","scope":" typescript ","version":" v0.1.2 ","type":" code "},
		{"repo":"quanttide-auth-toolkit","scope":"react","version":"v0.1.2","type":"code"}
	],"updated_by":"ci"}`
	rec := doRequest(t, mux, http.MethodPut, path, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT dependencies = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	created := decodeDependency(t, rec)
	if created.ID == "" || created.Repo != "qtcloud-auth" || created.Scope != "lite" || created.Version != "v0.1.3" {
		t.Errorf("基本字段 = %+v", created)
	}
	if created.Prerelease {
		t.Errorf("prerelease = true, 期望 false")
	}
	if len(created.Deps) != 2 {
		t.Fatalf("deps 数 = %d, 期望 2", len(created.Deps))
	}
	first := created.Deps[0]
	if first.Repo != "quanttide-auth-toolkit" || first.Scope != "typescript" || first.Version != "v0.1.2" || first.Type != TypeCode {
		t.Errorf("deps[0] = %+v", first)
	}
	if created.CreatedBy != "ci" || created.UpdatedBy != "ci" {
		t.Errorf("by 字段 = %q / %q, 期望 ci / ci", created.CreatedBy, created.UpdatedBy)
	}

	// GET 单条。
	rec = doRequest(t, mux, http.MethodGet, path, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET dependencies = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if got := decodeDependency(t, rec); got.ID != created.ID || len(got.Deps) != 2 {
		t.Errorf("读取结果 = %+v", got)
	}

	// 列表。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-auth/scopes/lite/dependencies", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET dependencies list = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var list []Dependency
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("列表不是合法 JSON: %v", err)
	}
	if len(list) != 1 || list[0].ID != created.ID {
		t.Errorf("列表 = %+v", list)
	}

	// 再次 PUT 为覆盖：200，同 id、created_at / created_by 不变，updated_by 更新。
	rec = doRequest(t, mux, http.MethodPut, path,
		`{"deps":[{"repo":"qtcloud-auth","scope":"provider","version":"v0.1.5-alpha.2","type":"api"}],"updated_by":"agent"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT 覆盖 = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	updated := decodeDependency(t, rec)
	if updated.ID != created.ID {
		t.Errorf("覆盖后 id = %q, 期望 %q", updated.ID, created.ID)
	}
	if !updated.CreatedAt.Equal(created.CreatedAt) || updated.CreatedBy != "ci" {
		t.Errorf("created 字段被改动: %+v", updated)
	}
	if updated.UpdatedBy != "agent" || len(updated.Deps) != 1 || updated.Deps[0].Type != TypeAPI {
		t.Errorf("覆盖后 = %+v", updated)
	}

	// 空体 PUT 占位 / 清空：deps 为 []，updated_by 清空。
	rec = doRequest(t, mux, http.MethodPut, path, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT 空体 = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	cleared := decodeDependency(t, rec)
	if cleared.UpdatedBy != "" {
		t.Errorf("空体 PUT 后 updated_by = %q, 期望空", cleared.UpdatedBy)
	}
	if !strings.Contains(rec.Body.String(), `"deps":[]`) {
		t.Errorf("deps 应为空数组，body = %s", rec.Body.String())
	}

	// DELETE 后再 GET / DELETE 404。
	rec = doRequest(t, mux, http.MethodDelete, path, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE dependencies = %d, 期望 204", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, path, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("删除后 GET = %d, 期望 404", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "not_found" {
		t.Errorf("删除后 GET code = %q, 期望 not_found", code)
	}
	rec = doRequest(t, mux, http.MethodDelete, path, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("再次 DELETE = %d, 期望 404", rec.Code)
	}

	// 路径不存在（仓库 / scope / 版本）。
	for _, p := range []string{
		"/repos/missing/scopes/lite/versions/v0.1.3/dependencies",
		depsPath("qtcloud-auth", "missing", "v0.1.3"),
		depsPath("qtcloud-auth", "lite", "v9.9.9"),
	} {
		rec = doRequest(t, mux, http.MethodGet, p, "")
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, 期望 404", p, rec.Code)
		}
	}
}

func TestDependencyValidation(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"非法 JSON", `not-json`},
		{"顶层未知字段", `{"deps":[],"reported_by":"x"}`},
		{"旧字段 reported_at", `{"deps":[],"reported_at":"2026-12-27T00:00:00Z"}`},
		{"容器字段 id", `{"deps":[],"id":"x"}`},
		{"条目未知字段", `{"deps":[{"repo":"quanttide-auth-toolkit","scope":"typescript","type":"code","kind":"x"}]}`},
		{"缺 type", `{"deps":[{"repo":"quanttide-auth-toolkit","scope":"typescript","version":"v0.1.2"}]}`},
		{"type 非法", `{"deps":[{"repo":"quanttide-auth-toolkit","scope":"typescript","type":"library"}]}`},
		{"type 拼写", `{"deps":[{"repo":"quanttide-auth-toolkit","scope":"typescript","type":"Code"}]}`},
		{"repo 名非法", `{"deps":[{"repo":"bad name","scope":"typescript","type":"code"}]}`},
		{"scope 名非法", `{"deps":[{"repo":"quanttide-auth-toolkit","scope":"bad/scope","type":"code"}]}`},
		{"目标仓库未登记", `{"deps":[{"repo":"nope","scope":"go","type":"code"}]}`},
		{"目标 scope 未登记", `{"deps":[{"repo":"quanttide-auth-toolkit","scope":"nope","type":"code"}]}`},
		{"目标版本未登记", `{"deps":[{"repo":"quanttide-auth-toolkit","scope":"typescript","version":"v9.9.9","type":"code"}]}`},
		{"目标版本格式错", `{"deps":[{"repo":"quanttide-auth-toolkit","scope":"typescript","version":"0.1.2","type":"code"}]}`},
		{"同目标重复", `{"deps":[
			{"repo":"quanttide-auth-toolkit","scope":"typescript","version":"v0.1.2","type":"code"},
			{"repo":"quanttide-auth-toolkit","scope":"typescript","type":"code"}
		]}`},
		{"自依赖", `{"deps":[{"repo":"qtcloud-auth","scope":"lite","type":"code"}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mux := newTestMux(t)
			seedFixture(t, mux)
			rec := doRequest(t, mux, http.MethodPut, depsPath("qtcloud-auth", "lite", "v0.1.3"), tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("PUT = %d, 期望 400（body: %s）", rec.Code, rec.Body.String())
			}
			if code, _ := decodeError(t, rec); code != "invalid_request" {
				t.Errorf("code = %q, 期望 invalid_request", code)
			}
		})
	}

	// 同一目标允许同时有 code 与 api 两条边。
	t.Run("同目标不同 type 允许", func(t *testing.T) {
		mux := newTestMux(t)
		seedFixture(t, mux)
		body := `{"deps":[
			{"repo":"quanttide-auth-toolkit","scope":"typescript","version":"v0.1.2","type":"code"},
			{"repo":"quanttide-auth-toolkit","scope":"typescript","version":"v0.1.2","type":"api"}
		]}`
		rec := doRequest(t, mux, http.MethodPut, depsPath("qtcloud-auth", "lite", "v0.1.3"), body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("PUT = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
		}
	})
}

func TestDependencyCycle(t *testing.T) {
	mux := newTestMux(t)
	seedFixture(t, mux)

	// lite → provider（code）允许。
	rec := doRequest(t, mux, http.MethodPut, depsPath("qtcloud-auth", "lite", "v0.1.3"),
		`{"deps":[{"repo":"qtcloud-auth","scope":"provider","version":"v0.1.5-alpha.2","type":"code"}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT lite deps = %d（body: %s）", rec.Code, rec.Body.String())
	}

	// provider → lite（code）与现有边成环：400。
	rec = doRequest(t, mux, http.MethodPut, depsPath("qtcloud-auth", "provider", "v0.1.5-alpha.2"),
		`{"deps":[{"repo":"qtcloud-auth","scope":"lite","version":"v0.1.3","type":"code"}]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT 成环 = %d, 期望 400（body: %s）", rec.Code, rec.Body.String())
	}
	code, msg := decodeError(t, rec)
	if code != "invalid_request" || !strings.Contains(msg, "依赖成环") {
		t.Errorf("成环错误 = %q / %q，期望 invalid_request 且含「依赖成环」", code, msg)
	}
	if !strings.Contains(msg, "qtcloud-auth/lite") || !strings.Contains(msg, "qtcloud-auth/provider") {
		t.Errorf("成环消息应含环路径，得到 %q", msg)
	}

	// 同一对 scope 的 api 边允许成环（服务互调）。
	rec = doRequest(t, mux, http.MethodPut, depsPath("qtcloud-auth", "provider", "v0.1.5-alpha.2"),
		`{"deps":[{"repo":"qtcloud-auth","scope":"lite","version":"v0.1.3","type":"api"}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT api 互调 = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}

	// 三节点链式环：cli → lite → provider → cli（code）。
	rec = doRequest(t, mux, http.MethodPost, "/repos/qtcloud-auth/scopes", `{"name":"cli","dir":"src/cli","language":"rust"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST cli scope = %d（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodPost, "/repos/qtcloud-auth/scopes/cli/versions", `{"version":"v0.1.3"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST cli version = %d（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodPut, depsPath("qtcloud-auth", "provider", "v0.1.5-alpha.2"),
		`{"deps":[{"repo":"qtcloud-auth","scope":"cli","version":"v0.1.3","type":"code"},{"repo":"qtcloud-auth","scope":"lite","type":"api"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT provider → cli = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodPut, depsPath("qtcloud-auth", "cli", "v0.1.3"),
		`{"deps":[{"repo":"qtcloud-auth","scope":"lite","version":"v0.1.3","type":"code"}]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT 三节点成环 = %d, 期望 400（body: %s）", rec.Code, rec.Body.String())
	}
	if code, msg := decodeError(t, rec); code != "invalid_request" || !strings.Contains(msg, "依赖成环") {
		t.Errorf("三节点成环错误 = %q / %q", code, msg)
	}
}

func TestDependents(t *testing.T) {
	mux := newTestMux(t)
	seedFixture(t, mux)

	// lite 依赖 typescript + react；react 依赖 typescript；lite 另有一条 api 边到 provider。
	for _, step := range []struct{ path, body string }{
		{depsPath("qtcloud-auth", "lite", "v0.1.3"), `{"deps":[
			{"repo":"quanttide-auth-toolkit","scope":"typescript","version":"v0.1.2","type":"code"},
			{"repo":"quanttide-auth-toolkit","scope":"react","version":"v0.1.2","type":"code"}
		]}`},
		{depsPath("quanttide-auth-toolkit", "react", "v0.1.2"),
			`{"deps":[{"repo":"quanttide-auth-toolkit","scope":"typescript","version":"v0.1.2","type":"code"}]}`},
		{depsPath("qtcloud-auth", "lite", "v0.1.3"), `{"deps":[
			{"repo":"quanttide-auth-toolkit","scope":"typescript","version":"v0.1.2","type":"code"},
			{"repo":"quanttide-auth-toolkit","scope":"typescript","version":"v0.1.2","type":"api"},
			{"repo":"quanttide-auth-toolkit","scope":"react","version":"v0.1.2","type":"code"},
			{"repo":"qtcloud-auth","scope":"provider","version":"v0.1.5-alpha.2","type":"api"}
		]}`},
	} {
		rec := doRequest(t, mux, http.MethodPut, step.path, step.body)
		if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Fatalf("PUT %s = %d（body: %s）", step.path, rec.Code, rec.Body.String())
		}
	}

	// typescript 的依赖者：qtcloud-auth/lite（code 与 api 各一条）+ quanttide-auth-toolkit/react。
	rec := doRequest(t, mux, http.MethodGet, "/repos/quanttide-auth-toolkit/scopes/typescript/dependents", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET dependents = %d（body: %s）", rec.Code, rec.Body.String())
	}
	got := decodeDependents(t, rec)
	if len(got) != 3 {
		t.Fatalf("dependents 数 = %d, 期望 3（%+v）", len(got), got)
	}
	// 排序：repo / scope / version / type 升序；qtcloud-auth < quanttide-auth-toolkit。
	want := []Dependent{
		{Repo: "qtcloud-auth", Scope: "lite", Version: "v0.1.3", Type: TypeAPI, TargetVersion: "v0.1.2"},
		{Repo: "qtcloud-auth", Scope: "lite", Version: "v0.1.3", Type: TypeCode, TargetVersion: "v0.1.2"},
		{Repo: "quanttide-auth-toolkit", Scope: "react", Version: "v0.1.2", Type: TypeCode, TargetVersion: "v0.1.2"},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("dependents[%d] = %+v, 期望 %+v", i, got[i], want[i])
		}
	}

	// api 边：provider 的依赖者只有 lite。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-auth/scopes/provider/dependents", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET provider dependents = %d", rec.Code)
	}
	if got := decodeDependents(t, rec); len(got) != 1 ||
		got[0].Repo != "qtcloud-auth" || got[0].Scope != "lite" || got[0].Type != TypeAPI ||
		got[0].TargetVersion != "v0.1.5-alpha.2" {
		t.Errorf("provider dependents = %+v", got)
	}

	// react 的依赖者：只有 lite。
	rec = doRequest(t, mux, http.MethodGet, "/repos/quanttide-auth-toolkit/scopes/react/dependents", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET react dependents = %d", rec.Code)
	}
	reactDeps := decodeDependents(t, rec)
	if len(reactDeps) != 1 || reactDeps[0].Scope != "lite" {
		t.Errorf("react dependents = %+v, 期望 lite 一条", reactDeps)
	}

	// 无依赖者：空数组。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-auth/scopes/lite/dependents", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET lite dependents = %d", rec.Code)
	}
	if empty := decodeDependents(t, rec); len(empty) != 0 {
		t.Errorf("lite dependents = %+v, 期望空数组", empty)
	}

	// 目标 scope 不存在 404。
	rec = doRequest(t, mux, http.MethodGet, "/repos/quanttide-auth-toolkit/scopes/missing/dependents", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET missing dependents = %d, 期望 404", rec.Code)
	}
}
