package deployment

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
		{http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"provider","dir":"src/provider","language":"go"}`},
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

func deploymentPath(repoName, scopeName, version string) string {
	return "/repos/" + repoName + "/scopes/" + scopeName + "/versions/" + version + "/deployment"
}

func decodeDeployment(t *testing.T, rec *httptest.ResponseRecorder) DeploymentResponse {
	t.Helper()
	var out DeploymentResponse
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

func TestUpsertDeploymentFlow(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "provider", "v0.1.0-alpha.5")
	path := deploymentPath("qtcloud-devops", "provider", "v0.1.0-alpha.5")

	body := `{"targets":[
		{"name":" provider-prod ","environment":"production","kind":"container","status":"deployed","endpoint":"https://qtcloudprovider.example.run","artifact":"sha256:abc","evidence":"run-1","deployed_at":"2026-12-26T13:15:00Z"},
		{"name":"provider-staging","environment":"staging","status":"failed","evidence":"run-0"}
	],"updated_by":"agent"}`
	rec := doRequest(t, mux, http.MethodPut, path, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT deployment = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	created := decodeDeployment(t, rec)
	if created.ID == "" || created.Repo != "qtcloud-devops" || created.Scope != "provider" || created.Version != "v0.1.0-alpha.5" {
		t.Errorf("基本字段 = %+v", created)
	}
	if len(created.Targets) != 2 {
		t.Fatalf("targets 数 = %d, 期望 2", len(created.Targets))
	}
	prod := created.Targets[0]
	if prod.Name != "provider-prod" || prod.Environment != "production" || prod.Kind != "container" ||
		prod.Status != StatusDeployed || prod.Endpoint != "https://qtcloudprovider.example.run" ||
		prod.Artifact != "sha256:abc" || prod.Evidence != "run-1" || prod.DeployedAt == nil {
		t.Errorf("prod target = %+v", prod)
	}
	if staging := created.Targets[1]; staging.Name != "provider-staging" || staging.Status != StatusFailed || staging.DeployedAt != nil {
		t.Errorf("staging target = %+v", staging)
	}
	wantSummary := Summary{Total: 2, Deployed: 1, Failed: 1}
	if created.Summary != wantSummary {
		t.Errorf("summary = %+v, 期望 %+v", created.Summary, wantSummary)
	}
	if created.CreatedBy != "agent" || created.UpdatedBy != "agent" {
		t.Errorf("by 字段 = %q / %q, 期望 agent / agent", created.CreatedBy, created.UpdatedBy)
	}

	// GET 读取。
	rec = doRequest(t, mux, http.MethodGet, path, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET deployment = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if got := decodeDeployment(t, rec); got.ID != created.ID || got.Summary != wantSummary {
		t.Errorf("读取结果 = %+v", got)
	}

	// 列表包含。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/provider/deployments", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET deployments = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var list []DeploymentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("列表不是合法 JSON: %v", err)
	}
	if len(list) != 1 || list[0].ID != created.ID || list[0].Summary != wantSummary {
		t.Errorf("列表 = %+v", list)
	}

	// 再次 PUT 为覆盖：200，同 id、created_at / created_by 不变，updated_by 更新。
	rec = doRequest(t, mux, http.MethodPut, path,
		`{"targets":[{"name":"provider-prod","status":"retired"}],"updated_by":"ci"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT 覆盖 = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	updated := decodeDeployment(t, rec)
	if updated.ID != created.ID || !updated.CreatedAt.Equal(created.CreatedAt) || updated.CreatedBy != "agent" {
		t.Errorf("覆盖应保留 id / created_at / created_by：%+v", updated)
	}
	if updated.UpdatedBy != "ci" || len(updated.Targets) != 1 || updated.Targets[0].Status != StatusRetired {
		t.Errorf("覆盖后 = %+v", updated)
	}
	if updated.Summary != (Summary{Total: 1, Retired: 1}) {
		t.Errorf("覆盖后 summary = %+v", updated.Summary)
	}
}

func TestEmptyDeploymentAndPrerelease(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "provider", "v0.1.0-rc.1")
	path := deploymentPath("qtcloud-devops", "provider", "v0.1.0-rc.1")

	rec := doRequest(t, mux, http.MethodPut, path, `{}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT 空体 = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"targets":[]`) {
		t.Errorf("空 targets 应为 []：%s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "deployed_at") {
		t.Errorf("无 deployed_at 时不应出现该字段：%s", rec.Body.String())
	}
	got := decodeDeployment(t, rec)
	if !got.Prerelease {
		t.Error("v0.1.0-rc.1 应标记 prerelease=true")
	}
	if got.CreatedBy != "" || got.UpdatedBy != "" || len(got.Targets) != 0 {
		t.Errorf("空 deployment = %+v", got)
	}
	if got.Summary != (Summary{}) {
		t.Errorf("空 deployment summary = %+v, 期望全 0", got.Summary)
	}
	if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Error("空 deployment 也应写 created_at / updated_at")
	}
}

func TestPutReplacesClearsFields(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "provider", "v0.1.0")
	path := deploymentPath("qtcloud-devops", "provider", "v0.1.0")

	rec := doRequest(t, mux, http.MethodPut, path,
		`{"targets":[{"name":"provider-prod","environment":"production","kind":"container","status":"deployed","endpoint":"https://x","artifact":"sha256:abc","evidence":"run-1","deployed_at":"2026-12-26T13:15:00Z"}],"updated_by":"ci"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d（body: %s）", rec.Code, rec.Body.String())
	}
	created := decodeDeployment(t, rec)

	// 整份替换：未提供字段按清空处理；created_by / created_at 保留。
	rec = doRequest(t, mux, http.MethodPut, path, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT 空体覆盖 = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	cleared := decodeDeployment(t, rec)
	if cleared.UpdatedBy != "" || len(cleared.Targets) != 0 || cleared.Summary != (Summary{}) {
		t.Errorf("整份替换应清空未提供字段：%+v", cleared)
	}
	if cleared.ID != created.ID || !cleared.CreatedAt.Equal(created.CreatedAt) || cleared.CreatedBy != "ci" {
		t.Errorf("应保留 id / created_at / created_by：%+v", cleared)
	}
}

func TestSummaryCounts(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "provider", "v0.1.0")
	path := deploymentPath("qtcloud-devops", "provider", "v0.1.0")

	body := `{"targets":[
		{"name":"a","status":"pending"},
		{"name":"b","status":"deployed"},
		{"name":"c","status":"failed"},
		{"name":"d","status":"retired"},
		{"name":"e"}
	]}`
	rec := doRequest(t, mux, http.MethodPut, path, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d（body: %s）", rec.Code, rec.Body.String())
	}
	got := decodeDeployment(t, rec)
	want := Summary{Total: 5, Pending: 2, Deployed: 1, Failed: 1, Retired: 1}
	if got.Summary != want {
		t.Errorf("summary = %+v, 期望 %+v", got.Summary, want)
	}
}

func TestPutValidation(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "provider", "v0.1.0")
	path := deploymentPath("qtcloud-devops", "provider", "v0.1.0")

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
		// 服务端字段 / 旧字段名。
		`{"summary":{"total":1}}`,
		`{"id":"x"}`,
		`{"created_by":"x"}`,
		`{"created_at":"2026-01-01T00:00:00Z"}`,
		`{"updated_at":"2026-01-01T00:00:00Z"}`,
		`{"prerelease":true}`,
		`{"reported_by":"ci"}`,
		`{"reported_at":"2026-01-01T00:00:00Z"}`,
		// targets 校验。
		`{"targets":[{"name":" "}]}`,
		`{"targets":[{"name":"a"},{"name":" a "}]}`,
		`{"targets":[{"name":"a","status":"ok"}]}`,
		`{"targets":[{"name":"a","deployed_at":"2026-12-26"}]}`,
		`{"targets":[{"name":"a","deployed_at":"not-a-time"}]}`,
		`{"targets":[{"name":"a","sha":"abc"}]}`,
		`{"targets":[{"name":"a","id":"x"}]}`,
		`{"targets":[{"name":"a","url":"https://example.com/x"}]}`,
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
	seedVersion(t, mux, "qtcloud-devops", "provider", "v0.1.0")

	// 仓库不存在。
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/repos/missing/scopes/provider/deployments", ""},
		{http.MethodGet, deploymentPath("missing", "provider", "v0.1.0"), ""},
		{http.MethodPut, deploymentPath("missing", "provider", "v0.1.0"), `{}`},
	} {
		rec := doRequest(t, mux, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, 期望 404", tc.method, tc.path, rec.Code)
		}
	}

	// scope 不存在。
	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/missing/deployments", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET missing scope deployments = %d, 期望 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodPut, deploymentPath("qtcloud-devops", "missing", "v0.1.0"), `{}`)
	if rec.Code != http.StatusNotFound {
		t.Errorf("PUT missing scope deployment = %d, 期望 404", rec.Code)
	}

	// 版本不存在：deployment 不隐式创建版本。
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPut, deploymentPath("qtcloud-devops", "provider", "v9.9.9"), `{}`},
		{http.MethodGet, deploymentPath("qtcloud-devops", "provider", "v9.9.9"), ""},
		{http.MethodDelete, deploymentPath("qtcloud-devops", "provider", "v9.9.9"), ""},
	} {
		rec := doRequest(t, mux, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, 期望 404", tc.method, tc.path, rec.Code)
		}
		if code, _ := decodeError(t, rec); code != "not_found" {
			t.Errorf("错误码 = %q, 期望 not_found", code)
		}
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/provider/versions", "")
	var versions []registry.Version
	if err := json.Unmarshal(rec.Body.Bytes(), &versions); err != nil {
		t.Fatalf("versions 不是合法 JSON: %v", err)
	}
	if len(versions) != 1 || versions[0].Version != "v0.1.0" {
		t.Errorf("versions = %+v，deployment 不应创建版本", versions)
	}
}

func TestDeploymentNotFoundForExistingVersion(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "provider", "v0.1.0")
	path := deploymentPath("qtcloud-devops", "provider", "v0.1.0")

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
		seedVersion(t, mux, "qtcloud-devops", "provider", v)
	}
	rec := doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"cli"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST cli scope = %d", rec.Code)
	}
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.1.0")

	for _, v := range []string{"v0.13.0", "v0.12.0", "v0.15.0-rc.1"} {
		rec = doRequest(t, mux, http.MethodPut, deploymentPath("qtcloud-devops", "provider", v), `{}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("PUT %s = %d（body: %s）", v, rec.Code, rec.Body.String())
		}
	}
	if rec := doRequest(t, mux, http.MethodPut, deploymentPath("qtcloud-devops", "cli", "v0.1.0"), `{}`); rec.Code != http.StatusCreated {
		t.Fatalf("PUT cli deployment = %d", rec.Code)
	}

	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/provider/deployments", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET deployments = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var list []DeploymentResponse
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
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/empty/deployments", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("空 scope 列表 = %s, 期望 []", rec.Body.String())
	}
}

func TestDeleteDeployment(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "provider", "v0.1.0")
	path := deploymentPath("qtcloud-devops", "provider", "v0.1.0")
	if rec := doRequest(t, mux, http.MethodPut, path, `{"targets":[{"name":"a"}]}`); rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d", rec.Code)
	}

	rec := doRequest(t, mux, http.MethodDelete, path, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE deployment = %d, 期望 204（body: %s）", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("204 不应有响应体: %q", rec.Body.String())
	}
	if rec := doRequest(t, mux, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("删除后 GET = %d, 期望 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/provider/deployments", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("删除后列表 = %s, 期望 []", rec.Body.String())
	}
}

func TestTimestampsAndByFields(t *testing.T) {
	mux, svc := newTestMuxWithService(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "provider", "v0.1.0")
	path := deploymentPath("qtcloud-devops", "provider", "v0.1.0")

	t0 := time.Date(2026, 12, 26, 13, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return t0 }
	rec := doRequest(t, mux, http.MethodPut, path, `{"targets":[{"name":"a"}],"updated_by":"agent"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d（body: %s）", rec.Code, rec.Body.String())
	}
	created := decodeDeployment(t, rec)
	if !created.CreatedAt.Equal(t0) || !created.UpdatedAt.Equal(t0) {
		t.Fatalf("首次时间戳 = %v / %v, 期望 %v", created.CreatedAt, created.UpdatedAt, t0)
	}
	if created.CreatedBy != "agent" || created.UpdatedBy != "agent" {
		t.Errorf("首次 by = %q / %q, 期望 agent / agent", created.CreatedBy, created.UpdatedBy)
	}

	t1 := t0.Add(5 * time.Minute)
	svc.now = func() time.Time { return t1 }
	rec = doRequest(t, mux, http.MethodPut, path, `{"targets":[{"name":"a","status":"deployed"}],"updated_by":"ci"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT 覆盖 = %d（body: %s）", rec.Code, rec.Body.String())
	}
	updated := decodeDeployment(t, rec)
	if !updated.CreatedAt.Equal(t0) {
		t.Errorf("created_at 不应变：%v", updated.CreatedAt)
	}
	if !updated.UpdatedAt.Equal(t1) {
		t.Errorf("覆盖应刷新 updated_at：%v, 期望 %v", updated.UpdatedAt, t1)
	}
	if updated.CreatedBy != "agent" || updated.UpdatedBy != "ci" {
		t.Errorf("覆盖后 by = %q / %q, 期望 agent / ci", updated.CreatedBy, updated.UpdatedBy)
	}

	// 空 updated_by 清除；created_by 仍保留首次值。
	rec = doRequest(t, mux, http.MethodPut, path, `{"targets":[{"name":"a","status":"deployed"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT 空 updated_by = %d（body: %s）", rec.Code, rec.Body.String())
	}
	cleared := decodeDeployment(t, rec)
	if cleared.UpdatedBy != "" || cleared.CreatedBy != "agent" {
		t.Errorf("after 空 updated_by: %q / %q, 期望 (空) / agent", cleared.CreatedBy, cleared.UpdatedBy)
	}
}

func TestDeployedAtNormalizedToUTC(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "provider", "v0.1.0")
	path := deploymentPath("qtcloud-devops", "provider", "v0.1.0")

	rec := doRequest(t, mux, http.MethodPut, path,
		`{"targets":[{"name":"a","status":"deployed","deployed_at":"2026-12-26T21:15:00+08:00"}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d（body: %s）", rec.Code, rec.Body.String())
	}
	got := decodeDeployment(t, rec)
	if len(got.Targets) != 1 || got.Targets[0].DeployedAt == nil {
		t.Fatalf("deployed_at = %+v", got.Targets)
	}
	want := time.Date(2026, 12, 26, 13, 15, 0, 0, time.UTC)
	if !got.Targets[0].DeployedAt.Equal(want) || got.Targets[0].DeployedAt.Location() != time.UTC {
		t.Errorf("deployed_at = %v, 期望 UTC %v", got.Targets[0].DeployedAt, want)
	}
	if !strings.Contains(rec.Body.String(), `"deployed_at":"2026-12-26T13:15:00Z"`) {
		t.Errorf("响应应输出 UTC 时间：%s", rec.Body.String())
	}

	// GET 回读一致。
	rec = doRequest(t, mux, http.MethodGet, path, "")
	reloaded := decodeDeployment(t, rec)
	if len(reloaded.Targets) != 1 || reloaded.Targets[0].DeployedAt == nil || !reloaded.Targets[0].DeployedAt.Equal(want) {
		t.Errorf("回读 deployed_at = %+v", reloaded.Targets)
	}
}
