package audit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/artifact"
	"github.com/quanttide/qtcloud-devops/provider/internal/plan"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/release"
	"github.com/quanttide/qtcloud-devops/provider/internal/revision"
	"github.com/quanttide/qtcloud-devops/provider/internal/usecase"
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
	plan.NewService(st).Register(mux)
	revision.NewService(st).Register(mux)
	artifact.NewService(st).Register(mux)
	usecase.NewService(st).Register(mux)
	release.NewService(st).Register(mux)
	NewService(st).Register(mux)
	return mux
}

func doRequest(t *testing.T, mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func mustStatus(t *testing.T, label string, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s = %d, 期望 %d（body: %s）", label, rec.Code, want, rec.Body.String())
	}
}

func seedRepoScopeVersion(t *testing.T, mux *http.ServeMux, repo, scope, version string) {
	t.Helper()
	mustStatus(t, "POST /repos", doRequest(t, mux, http.MethodPost, "/repos", `{"name":"`+repo+`"}`), http.StatusCreated)
	mustStatus(t, "POST scope", doRequest(t, mux, http.MethodPost, "/repos/"+repo+"/scopes", `{"name":"`+scope+`"}`), http.StatusCreated)
	mustStatus(t, "POST version", doRequest(t, mux, http.MethodPost, "/repos/"+repo+"/scopes/"+scope+"/versions", `{"version":"`+version+`"}`), http.StatusCreated)
}

func seedLedger(t *testing.T, mux *http.ServeMux, repo, scope, version string) {
	t.Helper()
	base := "/repos/" + repo + "/scopes/" + scope + "/versions/" + version
	mustStatus(t, "seed plan", doRequest(t, mux, http.MethodPost, base+"/plan", `{"items":[{"title":"seed","done":true}]}`), http.StatusCreated)
	mustStatus(t, "seed revision", doRequest(t, mux, http.MethodPut, base+"/revision", `{"notes":"seed"}`), http.StatusCreated)
	mustStatus(t, "seed artifact", doRequest(t, mux, http.MethodPut, base+"/artifact", `{"artifacts":[{"name":"seed","digest":"sha256:seed"}]}`), http.StatusCreated)
	mustStatus(t, "seed use-case", doRequest(t, mux, http.MethodPut, base+"/use-case", `{"cases":[{"key":"seed","title":"seed","status":"passed"}]}`), http.StatusCreated)
}

func TestCreateAuditAndList(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScopeVersion(t, mux, DefaultRepo, "cli", "v0.1.0")

	rec := doRequest(t, mux, http.MethodPost, "/audits",
		`{"scope":"cli","version":"v0.1.0","kind":"test","reported_by":" ci ","items":[{"name":" coverage ","passed":true,"detail":" ok "}]}`)
	mustStatus(t, "POST /audits test", rec, http.StatusCreated)
	var created Report
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if !created.Passed {
		t.Error("items 全通过时应推导 passed=true")
	}
	if created.Repo != DefaultRepo || created.Scope != "cli" || created.Version != "v0.1.0" || created.Kind != KindTest {
		t.Errorf("record = %+v", created)
	}
	if len(created.Items) != 1 || created.Items[0].Name != "coverage" || created.Items[0].Detail != "ok" {
		t.Errorf("items = %+v", created.Items)
	}
	if created.ReportedBy != "ci" {
		t.Errorf("reported_by = %q, 期望 ci", created.ReportedBy)
	}

	// 省略 passed 时按 items 聚合：有失败项 → false。
	rec = doRequest(t, mux, http.MethodPost, "/audits",
		`{"scope":"cli","version":"v0.1.0","kind":"build","items":[{"name":"compiler","passed":true},{"name":"deps","passed":false}]}`)
	mustStatus(t, "POST /audits build", rec, http.StatusCreated)
	var second Report
	if err := json.Unmarshal(rec.Body.Bytes(), &second); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if second.Passed {
		t.Error("有失败项时应推导 passed=false")
	}

	rec = doRequest(t, mux, http.MethodGet, "/audits?scope=cli", "")
	mustStatus(t, "GET /audits", rec, http.StatusOK)
	var list ListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if list.Total != 2 || list.Passed != 1 || list.Failed != 1 || len(list.Reports) != 2 {
		t.Errorf("聚合 = %+v", list)
	}
	if list.Reports[0].Kind != KindBuild {
		t.Errorf("应新的在前: %+v", list.Reports)
	}

	rec = doRequest(t, mux, http.MethodGet, "/audits?kind=test", "")
	mustStatus(t, "GET /audits?kind=test", rec, http.StatusOK)
	var onlyTest ListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &onlyTest); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if onlyTest.Total != 1 || onlyTest.Reports[0].Kind != KindTest {
		t.Errorf("kind 过滤 = %+v", onlyTest)
	}

	rec = doRequest(t, mux, http.MethodGet, "/audits?kind=bogus", "")
	mustStatus(t, "GET /audits?kind=bogus", rec, http.StatusBadRequest)
}

func TestCreateAuditValidation(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScopeVersion(t, mux, DefaultRepo, "cli", "v0.1.0")

	cases := []struct {
		name string
		body string
		want int
	}{
		{"缺 scope", `{"kind":"test"}`, http.StatusBadRequest},
		{"scope 非法", `{"scope":"bad name","kind":"test"}`, http.StatusBadRequest},
		{"kind 非法", `{"scope":"cli","kind":"code"}`, http.StatusBadRequest},
		{"版本格式错误", `{"scope":"cli","version":"1.0.0","kind":"test"}`, http.StatusBadRequest},
		{"版本未登记", `{"scope":"cli","version":"v9.9.9","kind":"test"}`, http.StatusNotFound},
		{"检查项重复", `{"scope":"cli","kind":"test","items":[{"name":"a","passed":true},{"name":"a","passed":true}]}`, http.StatusBadRequest},
		{"检查项名空", `{"scope":"cli","kind":"test","items":[{"name":" ","passed":true}]}`, http.StatusBadRequest},
		{"未知字段", `{"scope":"cli","kind":"test","extra":1}`, http.StatusBadRequest},
		{"仓库未登记", `{"repo":"nope","scope":"cli","kind":"test"}`, http.StatusNotFound},
		{"scope 未登记", `{"scope":"nope","kind":"test"}`, http.StatusNotFound},
	}
	for _, c := range cases {
		rec := doRequest(t, mux, http.MethodPost, "/audits", c.body)
		if rec.Code != c.want {
			t.Errorf("%s: 状态 = %d, 期望 %d（body: %s）", c.name, rec.Code, c.want, rec.Body.String())
		}
	}
}

func TestReleaseAudits(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScopeVersion(t, mux, DefaultRepo, "cli", "v1.0.0")

	// release 记录（staged），随后补齐账本四件套与 test / build 审计并通过 publish。
	rec := doRequest(t, mux, http.MethodPost, "/releases", `{"version":"cli/v1.0.0"}`)
	mustStatus(t, "POST release v1.0.0", rec, http.StatusCreated)
	var rel release.Release
	if err := json.Unmarshal(rec.Body.Bytes(), &rel); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	seedLedger(t, mux, DefaultRepo, "cli", "v1.0.0")
	mustStatus(t, "POST audit test", doRequest(t, mux, http.MethodPost, "/audits",
		`{"scope":"cli","version":"v1.0.0","kind":"test","passed":true}`), http.StatusCreated)
	mustStatus(t, "POST audit build", doRequest(t, mux, http.MethodPost, "/audits",
		`{"scope":"cli","version":"v1.0.0","kind":"build","passed":true}`), http.StatusCreated)
	mustStatus(t, "publish", doRequest(t, mux, http.MethodPost, "/releases/"+rel.ID+"/publish", ""), http.StatusOK)

	// 第二条：staged 且账本 / 审计缺失。
	mustStatus(t, "POST release v1.1.0", doRequest(t, mux, http.MethodPost, "/releases", `{"version":"cli/v1.1.0"}`), http.StatusCreated)

	rec = doRequest(t, mux, http.MethodGet, "/release-audits?repo="+DefaultRepo+"&scope=cli", "")
	mustStatus(t, "GET /release-audits", rec, http.StatusOK)
	var audits []ReleaseAudit
	if err := json.Unmarshal(rec.Body.Bytes(), &audits); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(audits) != 2 {
		t.Fatalf("release-audits = %d, 期望 2", len(audits))
	}
	if audits[0].Version != "cli/v1.0.0" || !audits[0].Passed || audits[0].ReleaseStatus != "published" {
		t.Errorf("v1.0.0 合规视图 = %+v", audits[0])
	}
	if len(audits[0].Checks) != 7 {
		t.Errorf("checks = %d, 期望 7", len(audits[0].Checks))
	}
	for _, c := range audits[0].Checks {
		if !c.Passed {
			t.Errorf("v1.0.0 检查项 %s 应通过: %+v", c.Name, c)
		}
	}
	if audits[1].Version != "cli/v1.1.0" || audits[1].Passed || audits[1].ReleaseStatus != "staged" {
		t.Errorf("v1.1.0 合规视图 = %+v", audits[1])
	}
	if len(audits[1].Checks) != 7 {
		t.Errorf("checks = %d, 期望 7", len(audits[1].Checks))
	}
	for _, c := range audits[1].Checks {
		if c.Passed {
			t.Errorf("v1.1.0 检查项 %s 不应通过: %+v", c.Name, c)
		}
	}

	// 过滤：repo 不匹配返回空数组。
	rec = doRequest(t, mux, http.MethodGet, "/release-audits?repo=none", "")
	mustStatus(t, "GET /release-audits?repo=none", rec, http.StatusOK)
	var empty []ReleaseAudit
	if err := json.Unmarshal(rec.Body.Bytes(), &empty); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("repo 不匹配应返回空: %+v", empty)
	}
}
