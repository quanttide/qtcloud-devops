package ledger

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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

func TestLedgerEmpty(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScopeVersion(t, mux, "qtcloud-devops", "cli", "v1.0.0")

	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v1.0.0/ledger", "")
	mustStatus(t, "GET ledger", rec, http.StatusOK)
	var got Ledger
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if got.Plan != nil || got.Revision != nil || got.Artifact != nil || got.UseCase != nil || got.Release != nil {
		t.Errorf("无记录时各实体应为 null: %+v", got)
	}
	if got.Readiness.Ready {
		t.Error("空账本不应 ready")
	}
	if want := []string{"plan", "revision", "artifact", "use_case"}; !slices.Equal(got.Readiness.Missing, want) {
		t.Errorf("missing = %v, 期望 %v", got.Readiness.Missing, want)
	}
	if got.Prerelease {
		t.Error("v1.0.0 不应为预发布")
	}
}

func TestLedgerReady(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScopeVersion(t, mux, "qtcloud-devops", "cli", "v1.0.0")
	base := "/repos/qtcloud-devops/scopes/cli/versions/v1.0.0"

	mustStatus(t, "POST plan", doRequest(t, mux, http.MethodPost, base+"/plan", `{"items":[{"title":"a","done":true}]}`), http.StatusCreated)
	mustStatus(t, "PUT revision", doRequest(t, mux, http.MethodPut, base+"/revision", `{"notes":"n"}`), http.StatusCreated)
	mustStatus(t, "PUT artifact", doRequest(t, mux, http.MethodPut, base+"/artifact", `{"artifacts":[{"name":"a","digest":"sha256:a"}]}`), http.StatusCreated)
	mustStatus(t, "PUT use-case", doRequest(t, mux, http.MethodPut, base+"/use-case", `{"cases":[{"key":"k","title":"t","status":"passed"}]}`), http.StatusCreated)
	mustStatus(t, "POST release", doRequest(t, mux, http.MethodPost, "/releases", `{"scope":"cli","version":"v1.0.0","notes":"n"}`), http.StatusCreated)

	rec := doRequest(t, mux, http.MethodGet, base+"/ledger", "")
	mustStatus(t, "GET ledger", rec, http.StatusOK)
	var got Ledger
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if !got.Readiness.Ready || len(got.Readiness.Missing) != 0 {
		t.Errorf("readiness = %+v, 期望 ready", got.Readiness)
	}
	if got.Plan == nil || got.Plan.Progress.Done != 1 || got.Plan.Progress.Total != 1 {
		t.Errorf("plan = %+v", got.Plan)
	}
	if got.Revision == nil || got.Artifact == nil || got.UseCase == nil {
		t.Errorf("revision/artifact/use_case 应齐全: %+v", got)
	}
	if got.UseCase != nil && got.UseCase.Summary.Passed != 1 {
		t.Errorf("use_case summary = %+v", got.UseCase.Summary)
	}
	if got.Release == nil || got.Release.Version != "cli/v1.0.0" {
		t.Errorf("release = %+v", got.Release)
	}
}

func TestLedgerDefaultScopeReleaseKey(t *testing.T) {
	// 默认 scope 的 release 版本键不带前缀（v2.0.0）。
	mux := newTestMux(t)
	seedRepoScopeVersion(t, mux, "qtcloud-devops", "root", "v2.0.0")
	mustStatus(t, "POST release", doRequest(t, mux, http.MethodPost, "/releases", `{"version":"v2.0.0"}`), http.StatusCreated)

	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/root/versions/v2.0.0/ledger", "")
	mustStatus(t, "GET ledger", rec, http.StatusOK)
	var got Ledger
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if got.Release == nil || got.Release.Version != "v2.0.0" || got.Release.Scope != "root" {
		t.Errorf("release = %+v", got.Release)
	}
}

func TestLedgerNotFound(t *testing.T) {
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v1.0.0/ledger", "")
	mustStatus(t, "缺失仓库 ledger", rec, http.StatusNotFound)
}
