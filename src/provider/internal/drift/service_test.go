package drift

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/contract"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
)

func TestCompare(t *testing.T) {
	contractScopes := []contract.Scope{
		{Name: "cli", Dir: "src/cli", Language: "rust", CIWorkflow: "release-cli"},
		{Name: "provider", Dir: "src/provider", Language: "go", CIWorkflow: "deploy-provider"},
		{Name: "site", Dir: "src/site", Language: "typescript", CIWorkflow: "deploy-site"},
		{Name: "studio", Dir: "src/studio", Language: "dart", CIWorkflow: "release-studio"},
	}
	regScopes := []*registry.Scope{
		{Name: "cli", Dir: "src/cli", Language: "rust", CIWorkflow: "release-cli"},
		{Name: "provider", Dir: "src/prov", Language: "go", CIWorkflow: ""},
		{Name: "legacy", Dir: "src/legacy"},
	}
	want := Report{
		Repo:    "qtcloud-devops",
		InSync:  false,
		Missing: []string{"site", "studio"},
		Extra:   []string{"legacy"},
		Mismatched: []Mismatch{
			{Scope: "provider", Field: "dir", Contract: "src/provider", Registry: "src/prov"},
			{Scope: "provider", Field: "ci_workflow", Contract: "deploy-provider", Registry: ""},
		},
	}
	got := Compare("qtcloud-devops", contractScopes, regScopes)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Compare = %+v\n期望 %+v", got, want)
	}
}

func TestCompareInSync(t *testing.T) {
	contractScopes := []contract.Scope{
		{Name: "cli", Dir: "src/cli", Language: "rust", CIWorkflow: "release-cli"},
	}
	regScopes := []*registry.Scope{
		{Name: "cli", Dir: "src/cli", Language: "rust", CIWorkflow: "release-cli"},
	}
	got := Compare("qtcloud-devops", contractScopes, regScopes)
	if !got.InSync {
		t.Errorf("同值应 in_sync: %+v", got)
	}
	if len(got.Missing) != 0 || len(got.Extra) != 0 || len(got.Mismatched) != 0 {
		t.Errorf("同值应无漂移: %+v", got)
	}
}

func TestCompareSkipsEmptyContractField(t *testing.T) {
	// 契约未声明（空值）的字段不构成期望，不参与比对。
	contractScopes := []contract.Scope{{Name: "cli", Dir: "src/cli"}}
	regScopes := []*registry.Scope{{Name: "cli", Dir: "src/cli", Language: "rust", CIWorkflow: "release-cli"}}
	got := Compare("qtcloud-devops", contractScopes, regScopes)
	if !got.InSync {
		t.Errorf("契约未声明字段不应判漂移: %+v", got)
	}
}

const contractYAML = `scopes:
  cli:
    dir: src/cli
    language: rust
    ci_workflow: release-cli
  provider:
    dir: src/provider
    language: go
`

func driftMux(t *testing.T, withContract bool) *http.ServeMux {
	t.Helper()
	dir := t.TempDir()
	if withContract {
		if err := os.WriteFile(filepath.Join(dir, "contract.yaml"), []byte(contractYAML), 0o644); err != nil {
			t.Fatalf("写入契约失败: %v", err)
		}
	}
	st, err := storage.New(storage.Config{Driver: "file", Path: dir})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	mux := http.NewServeMux()
	registry.NewService(st).Register(mux)
	NewService(st, "").Register(mux)
	return mux
}

func doRequest(t *testing.T, mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestDriftEndpoint(t *testing.T) {
	mux := driftMux(t, true)
	rec := doRequest(t, mux, http.MethodPost, "/repos", `{"name":"qtcloud-devops"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /repos = %d（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes",
		`{"name":"cli","dir":"src/cli","language":"rust","ci_workflow":"other"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST scope = %d（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/drift", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET drift = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	var report Report
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if report.Repo != "qtcloud-devops" || report.InSync {
		t.Errorf("report = %+v", report)
	}
	if !reflect.DeepEqual(report.Missing, []string{"provider"}) {
		t.Errorf("missing = %v", report.Missing)
	}
	if len(report.Mismatched) != 1 || report.Mismatched[0] != (Mismatch{Scope: "cli", Field: "ci_workflow", Contract: "release-cli", Registry: "other"}) {
		t.Errorf("mismatched = %+v", report.Mismatched)
	}

	rec = doRequest(t, mux, http.MethodGet, "/repos/nope/scopes/drift", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("未知仓库 drift = %d, 期望 404（body: %s）", rec.Code, rec.Body.String())
	}
}

func TestDriftContractMissing(t *testing.T) {
	mux := driftMux(t, false)
	rec := doRequest(t, mux, http.MethodPost, "/repos", `{"name":"qtcloud-devops"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /repos = %d", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/drift", "")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("缺契约 drift = %d, 期望 502（body: %s）", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "contract_unavailable") {
		t.Errorf("错误体 = %s", rec.Body.String())
	}
}
