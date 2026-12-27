package artifact

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/auth"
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

func artifactPath(repoName, scopeName, version string) string {
	return "/repos/" + repoName + "/scopes/" + scopeName + "/versions/" + version + "/artifact"
}

func decodeArtifact(t *testing.T, rec *httptest.ResponseRecorder) Artifact {
	t.Helper()
	var out Artifact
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

func TestUpsertArtifactFlow(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := artifactPath("qtcloud-devops", "cli", "v0.15.0")

	// 未上报 404。
	rec := doRequest(t, mux, http.MethodGet, path, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET 未上报 artifact = %d, 期望 404（body: %s）", rec.Code, rec.Body.String())
	}

	// PUT 首次创建 201。
	body := `{"artifacts":[{"name":" cli-linux ","kind":" binary ","digest":" sha256:abc ","location":" oss://x ","size":10},{"name":"cli-pkg","digest":"sha256:def"}],"reported_by":" ci "}`
	rec = doRequest(t, mux, http.MethodPut, path, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT 首次 = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	created := decodeArtifact(t, rec)
	if created.ID == "" || created.Repo != "qtcloud-devops" || created.Scope != "cli" ||
		created.Version != "v0.15.0" || created.Prerelease {
		t.Errorf("Artifact 标准字段 = %+v", created)
	}
	if created.ReportedBy != "ci" {
		t.Errorf("reported_by = %q, 期望 ci", created.ReportedBy)
	}
	if len(created.Artifacts) != 2 {
		t.Fatalf("artifacts 数量 = %d, 期望 2", len(created.Artifacts))
	}
	first := created.Artifacts[0]
	if first.Name != "cli-linux" || first.Kind != "binary" || first.Digest != "sha256:abc" || first.Location != "oss://x" {
		t.Errorf("第 1 个制品 = %+v", first)
	}
	if first.Size == nil || *first.Size != 10 {
		t.Errorf("第 1 个制品 size = %v, 期望 10", first.Size)
	}
	second := created.Artifacts[1]
	if second.Name != "cli-pkg" || second.Digest != "sha256:def" || second.Size != nil {
		t.Errorf("第 2 个制品 = %+v", second)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() || created.ReportedAt.IsZero() {
		t.Error("应填充时间戳")
	}

	// GET 读取。
	rec = doRequest(t, mux, http.MethodGet, path, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET artifact = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if got := decodeArtifact(t, rec); got.ID != created.ID || len(got.Artifacts) != 2 {
		t.Errorf("读取结果 = %+v", got)
	}

	// 列表包含。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/artifacts", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET artifacts = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var list []Artifact
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("列表不是合法 JSON: %v", err)
	}
	if len(list) != 1 || list[0].ID != created.ID {
		t.Errorf("列表 = %+v", list)
	}

	// 再次 PUT 为覆盖：200，同 id、created_at 不变。
	rec = doRequest(t, mux, http.MethodPut, path,
		`{"artifacts":[{"name":"cli-linux","digest":"sha256:new"}],"reported_by":"agent"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT 覆盖 = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	updated := decodeArtifact(t, rec)
	if updated.ID != created.ID || !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("覆盖应保留 id / created_at：%+v", updated)
	}
	if len(updated.Artifacts) != 1 || updated.Artifacts[0].Digest != "sha256:new" ||
		updated.ReportedBy != "agent" || updated.Artifacts[0].Size != nil {
		t.Errorf("覆盖后 = %+v", updated)
	}
}

func TestEmptyArtifactAndPrerelease(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0-rc.1")
	path := artifactPath("qtcloud-devops", "cli", "v0.15.0-rc.1")

	rec := doRequest(t, mux, http.MethodPut, path, `{}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT 空体 = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"artifacts":[]`) {
		t.Errorf("空 artifacts 应为 []：%s", rec.Body.String())
	}
	got := decodeArtifact(t, rec)
	if !got.Prerelease {
		t.Error("v0.15.0-rc.1 应标记 prerelease=true")
	}
	if got.ReportedBy != "" || len(got.Artifacts) != 0 {
		t.Errorf("空 artifact = %+v", got)
	}
	if got.ReportedAt.IsZero() {
		t.Error("空 artifact 也应写 reported_at")
	}
}

func TestPutReplacesClearsFields(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := artifactPath("qtcloud-devops", "cli", "v0.15.0")

	rec := doRequest(t, mux, http.MethodPut, path,
		`{"artifacts":[{"name":"cli-linux","digest":"sha256:abc"}],"reported_by":"ci"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d（body: %s）", rec.Code, rec.Body.String())
	}
	created := decodeArtifact(t, rec)

	// 整份替换：未提供字段按清空处理。
	rec = doRequest(t, mux, http.MethodPut, path, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT 空体覆盖 = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	cleared := decodeArtifact(t, rec)
	if cleared.ReportedBy != "" || len(cleared.Artifacts) != 0 {
		t.Errorf("整份替换应清空未提供字段：%+v", cleared)
	}
	if cleared.ID != created.ID || !cleared.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("应保留 id / created_at：%+v", cleared)
	}
}

func TestPutValidation(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := artifactPath("qtcloud-devops", "cli", "v0.15.0")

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
		`{"progress":{"done":1,"total":1}}`,
		// artifacts 校验。
		`{"artifacts":[{"name":"a"}]}`,
		`{"artifacts":[{"name":" ","digest":"sha256:abc"}]}`,
		`{"artifacts":[{"name":"a","digest":" "}]}`,
		`{"artifacts":[{"name":"a","digest":"sha256:abc","size":-1}]}`,
		`{"artifacts":[{"name":"a","digest":"sha256:abc"},{"name":" a ","digest":"sha256:def"}]}`,
		`{"artifacts":[{"name":"a","digest":"sha256:abc","sha":"abc"}]}`,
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
		{http.MethodGet, "/repos/missing/scopes/cli/artifacts", ""},
		{http.MethodGet, artifactPath("missing", "cli", "v0.15.0"), ""},
		{http.MethodPut, artifactPath("missing", "cli", "v0.15.0"), `{}`},
	} {
		rec := doRequest(t, mux, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, 期望 404", tc.method, tc.path, rec.Code)
		}
	}

	// scope 不存在。
	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/missing/artifacts", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET missing scope artifacts = %d, 期望 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodPut, artifactPath("qtcloud-devops", "missing", "v0.15.0"), `{}`)
	if rec.Code != http.StatusNotFound {
		t.Errorf("PUT missing scope artifact = %d, 期望 404", rec.Code)
	}

	// 版本不存在：artifact 不隐式创建版本。
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPut, artifactPath("qtcloud-devops", "cli", "v9.9.9"), `{}`},
		{http.MethodGet, artifactPath("qtcloud-devops", "cli", "v9.9.9"), ""},
		{http.MethodDelete, artifactPath("qtcloud-devops", "cli", "v9.9.9"), ""},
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
		t.Errorf("versions = %+v，artifact 不应创建版本", versions)
	}
}

func TestArtifactNotFoundForExistingVersion(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := artifactPath("qtcloud-devops", "cli", "v0.15.0")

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

func TestListArtifactsSortedAndScoped(t *testing.T) {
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
		rec = doRequest(t, mux, http.MethodPut, artifactPath("qtcloud-devops", "cli", v), `{}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("PUT %s = %d（body: %s）", v, rec.Code, rec.Body.String())
		}
	}
	if rec := doRequest(t, mux, http.MethodPut, artifactPath("qtcloud-devops", "provider", "v0.1.0"), `{}`); rec.Code != http.StatusCreated {
		t.Fatalf("PUT provider artifact = %d", rec.Code)
	}

	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/artifacts", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET artifacts = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var list []Artifact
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
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/empty/artifacts", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("空 scope 列表 = %s, 期望 []", rec.Body.String())
	}
}

func TestDeleteArtifact(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := artifactPath("qtcloud-devops", "cli", "v0.15.0")
	if rec := doRequest(t, mux, http.MethodPut, path, `{"artifacts":[{"name":"a","digest":"sha256:abc"}]}`); rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d", rec.Code)
	}

	rec := doRequest(t, mux, http.MethodDelete, path, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE artifact = %d, 期望 204（body: %s）", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("204 不应有响应体: %q", rec.Body.String())
	}
	if rec := doRequest(t, mux, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("删除后 GET = %d, 期望 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/artifacts", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("删除后列表 = %s, 期望 []", rec.Body.String())
	}
}

func TestTimestampsOnUpsert(t *testing.T) {
	mux, svc := newTestMuxWithService(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := artifactPath("qtcloud-devops", "cli", "v0.15.0")

	t0 := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return t0 }
	rec := doRequest(t, mux, http.MethodPut, path, `{"artifacts":[{"name":"a","digest":"sha256:abc"}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d（body: %s）", rec.Code, rec.Body.String())
	}
	created := decodeArtifact(t, rec)
	if !created.CreatedAt.Equal(t0) || !created.UpdatedAt.Equal(t0) || !created.ReportedAt.Equal(t0) {
		t.Fatalf("首次时间戳 = %v / %v / %v, 期望 %v", created.CreatedAt, created.UpdatedAt, created.ReportedAt, t0)
	}

	t1 := t0.Add(5 * time.Minute)
	svc.now = func() time.Time { return t1 }
	rec = doRequest(t, mux, http.MethodPut, path, `{"artifacts":[{"name":"b","digest":"sha256:def"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT 覆盖 = %d（body: %s）", rec.Code, rec.Body.String())
	}
	updated := decodeArtifact(t, rec)
	if !updated.CreatedAt.Equal(t0) {
		t.Errorf("created_at 不应变：%v", updated.CreatedAt)
	}
	if !updated.UpdatedAt.Equal(t1) || !updated.ReportedAt.Equal(t1) {
		t.Errorf("覆盖应刷新 updated_at / reported_at：%v / %v", updated.UpdatedAt, updated.ReportedAt)
	}
}

func TestUpsertArtifactDerivesReportedByFromIdentity(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	path := artifactPath("qtcloud-devops", "cli", "v0.15.0")

	req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(`{"artifacts":[{"name":"a","digest":"sha256:abc"}],"reported_by":"ci"}`))
	req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{Subject: "u1", PreferredUsername: "alice"}))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if got := decodeArtifact(t, rec).ReportedBy; got != "alice" {
		t.Errorf("reported_by = %q, 期望由令牌身份推导为 alice（忽略自声明 ci）", got)
	}
}
