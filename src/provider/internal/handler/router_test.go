package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/config"
)

func newTestApp(t *testing.T) http.Handler {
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
