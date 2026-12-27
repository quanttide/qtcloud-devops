package view

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/artifact"
	"github.com/quanttide/qtcloud-devops/provider/internal/deployment"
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
	deployment.NewService(st).Register(mux)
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

func seedLedger(t *testing.T, mux *http.ServeMux, repo, scope, version string) {
	t.Helper()
	base := "/repos/" + repo + "/scopes/" + scope + "/versions/" + version
	mustStatus(t, "seed plan", doRequest(t, mux, http.MethodPost, base+"/plan", `{"items":[{"title":"seed","done":true}]}`), http.StatusCreated)
	mustStatus(t, "seed revision", doRequest(t, mux, http.MethodPut, base+"/revision", `{"notes":"seed"}`), http.StatusCreated)
	mustStatus(t, "seed artifact", doRequest(t, mux, http.MethodPut, base+"/artifact", `{"artifacts":[{"name":"seed","digest":"sha256:seed"}]}`), http.StatusCreated)
	mustStatus(t, "seed use-case", doRequest(t, mux, http.MethodPut, base+"/use-case", `{"cases":[{"key":"seed","title":"seed","status":"passed"}]}`), http.StatusCreated)
}

func TestScopesView(t *testing.T) {
	mux := newTestMux(t)
	mustStatus(t, "POST repo", doRequest(t, mux, http.MethodPost, "/repos", `{"name":"qtcloud-devops"}`), http.StatusCreated)
	mustStatus(t, "POST scope", doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes",
		`{"name":"cli","dir":"src/cli","language":"rust","package":"qtcloud-devops-cli","ci_workflow":"release-cli"}`), http.StatusCreated)
	mustStatus(t, "POST version planned", doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes/cli/versions",
		`{"version":"v0.1.0"}`), http.StatusCreated)
	mustStatus(t, "POST version released", doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes/cli/versions",
		`{"version":"v0.2.0","lifecycle":"released"}`), http.StatusCreated)
	mustStatus(t, "POST release", doRequest(t, mux, http.MethodPost, "/releases", `{"version":"cli/v1.0.0"}`), http.StatusCreated)

	rec := doRequest(t, mux, http.MethodGet, "/scopes?repo=qtcloud-devops", "")
	mustStatus(t, "GET /scopes", rec, http.StatusOK)
	var items []ScopeStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("/scopes = %d, 期望 1", len(items))
	}
	got := items[0]
	if got.Repo != "qtcloud-devops" || got.Name != "cli" || got.Dir != "src/cli" || got.Language != "rust" ||
		got.Package != "qtcloud-devops-cli" || got.CIWorkflow != "release-cli" {
		t.Errorf("scope 元数据 = %+v", got)
	}
	wantCounts := VersionCounts{Total: 2, Planned: 1, Released: 1}
	if got.Versions != wantCounts {
		t.Errorf("versions = %+v, 期望 %+v", got.Versions, wantCounts)
	}
	if got.LatestVersion != "v0.2.0" {
		t.Errorf("latest_version = %q, 期望 v0.2.0", got.LatestVersion)
	}
	if got.LatestRelease == nil || got.LatestRelease.Version != "cli/v1.0.0" || got.LatestRelease.Status != release.StatusStaged {
		t.Errorf("latest_release = %+v", got.LatestRelease)
	}

	rec = doRequest(t, mux, http.MethodGet, "/scopes?repo=nope", "")
	mustStatus(t, "GET /scopes?repo=nope", rec, http.StatusOK)
	var empty []ScopeStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &empty); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("repo 不匹配应返回空: %+v", empty)
	}
}

func TestDeploymentsView(t *testing.T) {
	mux := newTestMux(t)
	mustStatus(t, "POST repo", doRequest(t, mux, http.MethodPost, "/repos", `{"name":"qtcloud-devops"}`), http.StatusCreated)
	mustStatus(t, "POST scope", doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"cli"}`), http.StatusCreated)
	mustStatus(t, "POST v1.0.0", doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes/cli/versions", `{"version":"v1.0.0"}`), http.StatusCreated)
	mustStatus(t, "POST v0.9.0", doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes/cli/versions", `{"version":"v0.9.0"}`), http.StatusCreated)

	// 最新已发布 release = v1.0.0。
	rec := doRequest(t, mux, http.MethodPost, "/releases", `{"version":"cli/v1.0.0"}`)
	mustStatus(t, "POST release", rec, http.StatusCreated)
	var rel release.Release
	if err := json.Unmarshal(rec.Body.Bytes(), &rel); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	seedLedger(t, mux, "qtcloud-devops", "cli", "v1.0.0")
	mustStatus(t, "publish", doRequest(t, mux, http.MethodPost, "/releases/"+rel.ID+"/publish", ""), http.StatusOK)

	base := "/repos/qtcloud-devops/scopes/cli/versions/"
	mustStatus(t, "PUT v1.0.0 deployment", doRequest(t, mux, http.MethodPut, base+"v1.0.0/deployment",
		`{"targets":[{"name":"prod","status":"deployed"},{"name":"staging","status":"pending"}],"updated_by":"ci"}`), http.StatusCreated)
	mustStatus(t, "PUT v0.9.0 deployment", doRequest(t, mux, http.MethodPut, base+"v0.9.0/deployment",
		`{"targets":[{"name":"prod","status":"deployed"}],"updated_by":"ci"}`), http.StatusCreated)

	rec = doRequest(t, mux, http.MethodGet, "/deployments?repo=qtcloud-devops&scope=cli", "")
	mustStatus(t, "GET /deployments", rec, http.StatusOK)
	var items []DeploymentView
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("/deployments = %d, 期望 2", len(items))
	}
	if items[0].Version != "v0.9.0" || items[1].Version != "v1.0.0" {
		t.Fatalf("应按版本升序: %+v", []string{items[0].Version, items[1].Version})
	}
	old := items[0]
	if !old.Ready || !old.Drift.Drifted || old.Drift.ExpectedVersion != "v1.0.0" {
		t.Errorf("v0.9.0 = ready %v drift %+v", old.Ready, old.Drift)
	}
	if old.DeploymentResponse.Summary.Total != 1 || old.DeploymentResponse.Summary.Deployed != 1 {
		t.Errorf("v0.9.0 summary = %+v", old.DeploymentResponse.Summary)
	}
	cur := items[1]
	if cur.Ready {
		t.Error("v1.0.0 有 pending 目标不应 ready")
	}
	if cur.Drift.Drifted || cur.Drift.ExpectedVersion != "" {
		t.Errorf("v1.0.0 不应 drift: %+v", cur.Drift)
	}

	rec = doRequest(t, mux, http.MethodGet, "/deployments?scope=studio", "")
	mustStatus(t, "GET /deployments?scope=studio", rec, http.StatusOK)
	var empty []DeploymentView
	if err := json.Unmarshal(rec.Body.Bytes(), &empty); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("scope 不匹配应返回空: %+v", empty)
	}
}
