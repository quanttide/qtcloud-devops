package release

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/artifact"
	"github.com/quanttide/qtcloud-devops/provider/internal/plan"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/revision"
	"github.com/quanttide/qtcloud-devops/provider/internal/usecase"
)

// ═══════════════════════════════════════════════════════════════════════
// 纯函数：状态与存量归一化
// ═══════════════════════════════════════════════════════════════════════

func TestStatusValid(t *testing.T) {
	for _, s := range []Status{StatusStaged, StatusPublished, StatusYanked} {
		if !s.Valid() {
			t.Errorf("Status %q 应合法", s)
		}
	}
	if Status("cancelled").Valid() {
		t.Error("未知状态不应合法")
	}
}

func TestNormalizeRepo(t *testing.T) {
	if got := normalizeRepo(""); got != DefaultRepo {
		t.Errorf("空 repo 应归一化为 %q，得到 %q", DefaultRepo, got)
	}
	if got := normalizeRepo(" other "); got != "other" {
		t.Errorf("normalizeRepo = %q", got)
	}
}

// ═══════════════════════════════════════════════════════════════════════
// HTTP 处理器
// ═══════════════════════════════════════════════════════════════════════

// newTestMux 同时挂载 registry 与 release 路由：发布记录创建需要仓库已登记
// （无 scope 前缀版本的 scope 取自仓库 default_scope）。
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
	NewService(st).Register(mux)
	return mux
}

func seedRepo(t *testing.T, mux *http.ServeMux, body string) {
	t.Helper()
	rec := doRequest(t, mux, http.MethodPost, "/repos", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /repos = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
}

func seedDefaultRepo(t *testing.T, mux *http.ServeMux) {
	t.Helper()
	seedRepo(t, mux, `{"name":"`+DefaultRepo+`"}`)
}

// seedScopeAndVersion 在 registry 登记 scope 与版本（已存在按成功处理）。
func seedScopeAndVersion(t *testing.T, mux *http.ServeMux, repo, scope, version string) {
	t.Helper()
	rec := doRequest(t, mux, http.MethodPost, "/repos/"+repo+"/scopes", `{"name":"`+scope+`"}`)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusConflict {
		t.Fatalf("POST scope = %d（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodPost, "/repos/"+repo+"/scopes/"+scope+"/versions", `{"version":"`+version+`"}`)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusConflict {
		t.Fatalf("POST version = %d（body: %s）", rec.Code, rec.Body.String())
	}
}

// seedLedger 为 (repo, scope, version) 补齐账本四件套（plan 完成 + revision/artifact/use-case 已登记）。
func seedLedger(t *testing.T, mux *http.ServeMux, repo, scope, version string) {
	t.Helper()
	seedScopeAndVersion(t, mux, repo, scope, version)
	base := "/repos/" + repo + "/scopes/" + scope + "/versions/" + version
	rec := doRequest(t, mux, http.MethodPost, base+"/plan", `{"items":[{"title":"seed","done":true}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed plan = %d（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodPut, base+"/revision", `{"notes":"seed"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed revision = %d（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodPut, base+"/artifact", `{"artifacts":[{"name":"seed","digest":"sha256:seed"}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed artifact = %d（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodPut, base+"/use-case", `{"cases":[{"key":"seed","title":"seed","status":"passed"}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed use-case = %d（body: %s）", rec.Code, rec.Body.String())
	}
}

// lifecycleOf 读取 registry 版本的 lifecycle。
func lifecycleOf(t *testing.T, mux *http.ServeMux, repo, scope, version string) registry.Lifecycle {
	t.Helper()
	rec := doRequest(t, mux, http.MethodGet, "/repos/"+repo+"/scopes/"+scope+"/versions/"+version, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET version = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var v registry.Version
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	return v.Lifecycle
}

func doRequest(t *testing.T, mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func createRelease(t *testing.T, mux *http.ServeMux, body string) Release {
	t.Helper()
	rec := doRequest(t, mux, http.MethodPost, "/releases", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /releases = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	var out Release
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

func TestCreateStaged(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)
	rec := doRequest(t, mux, http.MethodPost, "/releases",
		`{"version":"cli/v0.12.0-alpha.4","notes":"### Added\n- feature"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /releases = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	var out Release
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if out.ID == "" {
		t.Error("应分配 UUID id")
	}
	if out.Repo != DefaultRepo {
		t.Errorf("Repo = %q, 期望 %q", out.Repo, DefaultRepo)
	}
	if out.Scope != "cli" {
		t.Errorf("Scope = %q, 期望 cli", out.Scope)
	}
	if out.Version != "cli/v0.12.0-alpha.4" {
		t.Errorf("Version = %q", out.Version)
	}
	if !out.Prerelease {
		t.Error("alpha 版本应标记为预发布")
	}
	if out.Status != StatusStaged {
		t.Errorf("Status = %q, 期望 staged", out.Status)
	}
	if out.CreatedAt.IsZero() || !out.CreatedAt.Equal(out.UpdatedAt) {
		t.Errorf("时间戳异常: created=%v updated=%v", out.CreatedAt, out.UpdatedAt)
	}
}

func TestCreatePublishedDirect(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)
	seedLedger(t, mux, DefaultRepo, registry.DefaultScopeName, "v1.0.0")
	out := createRelease(t, mux, `{"version":"v1.0.0","status":"published"}`)
	if out.Repo != DefaultRepo {
		t.Errorf("Repo = %q, 期望 %q", out.Repo, DefaultRepo)
	}
	if out.Scope != registry.DefaultScopeName {
		t.Errorf("Scope = %q, 期望 %s", out.Scope, registry.DefaultScopeName)
	}
	if out.Prerelease {
		t.Error("正式版不应标记为预发布")
	}
	if out.Status != StatusPublished {
		t.Errorf("Status = %q, 期望 published", out.Status)
	}
}

func TestCreateRejectsInvalidVersion(t *testing.T) {
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodPost, "/releases", `{"version":"1.0.0"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法版本 = %d, 期望 400", rec.Code)
	}
	code, msg := decodeError(t, rec)
	if code != "invalid_request" || !strings.Contains(msg, "版本号格式错误") {
		t.Errorf("错误 = %s: %s", code, msg)
	}
}

func TestCreateRejectsYankedStatus(t *testing.T) {
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodPost, "/releases", `{"version":"v1.0.0","status":"yanked"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("创建即 yanked = %d, 期望 400", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "invalid_request" {
		t.Errorf("错误码 = %q", code)
	}
}

func TestCreateRejectsInvalidBody(t *testing.T) {
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodPost, "/releases", `not json`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON = %d, 期望 400", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "invalid_request" {
		t.Errorf("错误码 = %q", code)
	}
}

func TestCreateRejectsDuplicateVersion(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)
	first := createRelease(t, mux, `{"version":"cli/v0.1.0"}`)
	rec := doRequest(t, mux, http.MethodPost, "/releases", `{"version":"cli/v0.1.0"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复版本 = %d, 期望 409", rec.Code)
	}
	code, msg := decodeError(t, rec)
	if code != "conflict" || !strings.Contains(msg, first.ID) {
		t.Errorf("错误 = %s: %s", code, msg)
	}
}

func TestCreateRequiresRegisteredRepo(t *testing.T) {
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodPost, "/releases", `{"version":"v1.0.0"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("仓库未登记 = %d, 期望 404（body: %s）", rec.Code, rec.Body.String())
	}
	if code, msg := decodeError(t, rec); code != "not_found" || !strings.Contains(msg, "仓库") {
		t.Errorf("错误 = %s: %s", code, msg)
	}
}

func TestCreateRejectsInvalidRepoName(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)
	rec := doRequest(t, mux, http.MethodPost, "/releases", `{"repo":"bad name","version":"v1.0.0"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法仓库名 = %d, 期望 400", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "invalid_request" {
		t.Errorf("错误码 = %q", code)
	}
}

func TestCreateUsesRepoDefaultScope(t *testing.T) {
	mux := newTestMux(t)
	seedRepo(t, mux, `{"name":"qtcloud-devops","default_scope":"trunk"}`)

	// 无 scope 前缀版本归属仓库 default_scope（取消 root 硬编码）。
	root := createRelease(t, mux, `{"version":"v1.0.0"}`)
	if root.Scope != "trunk" {
		t.Errorf("无前缀版本 Scope = %q, 期望 trunk（仓库 default_scope）", root.Scope)
	}
	// 有 scope 前缀时仍取前缀。
	prefixed := createRelease(t, mux, `{"version":"cli/v1.0.0"}`)
	if prefixed.Scope != "cli" {
		t.Errorf("带前缀版本 Scope = %q, 期望 cli", prefixed.Scope)
	}
}

func TestCreateMultiRepo(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)
	seedRepo(t, mux, `{"name":"other-repo"}`)

	a := createRelease(t, mux, `{"version":"v1.0.0"}`)
	b := createRelease(t, mux, `{"repo":"other-repo","version":"v1.0.0"}`)
	if a.Repo != DefaultRepo || b.Repo != "other-repo" {
		t.Errorf("repo = %q / %q", a.Repo, b.Repo)
	}
	if a.ID == b.ID {
		t.Error("不同仓库的同版本号应各成一条记录")
	}
}

func TestListFilters(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)
	createRelease(t, mux, `{"version":"cli/v0.1.0"}`)
	seedLedger(t, mux, DefaultRepo, "cli", "v0.2.0")
	createRelease(t, mux, `{"version":"cli/v0.2.0","status":"published"}`)
	createRelease(t, mux, `{"version":"studio/v0.1.0"}`)

	list := func(query string) []Release {
		t.Helper()
		rec := doRequest(t, mux, http.MethodGet, "/releases"+query, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /releases%s = %d（body: %s）", query, rec.Code, rec.Body.String())
		}
		var out []Release
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("响应不是合法 JSON: %v", err)
		}
		return out
	}

	if got := list(""); len(got) != 3 {
		t.Errorf("全量 = %d, 期望 3", len(got))
	}
	if got := list("?scope=cli"); len(got) != 2 {
		t.Errorf("按 scope 过滤 = %d, 期望 2", len(got))
	}
	if got := list("?status=published"); len(got) != 1 || got[0].Version != "cli/v0.2.0" {
		t.Errorf("按 status 过滤 = %+v", got)
	}
	if got := list("?scope=cli&status=staged"); len(got) != 1 || got[0].Version != "cli/v0.1.0" {
		t.Errorf("按 scope+status 过滤 = %+v", got)
	}
	if got := list("?repo=" + DefaultRepo); len(got) != 3 {
		t.Errorf("按 repo 过滤 = %d, 期望 3", len(got))
	}
	if got := list("?repo=other-repo"); len(got) != 0 {
		t.Errorf("按不存在的 repo 过滤 = %d, 期望 0", len(got))
	}

	rec := doRequest(t, mux, http.MethodGet, "/releases?status=bogus", "")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("未知 status 过滤 = %d, 期望 400", rec.Code)
	}
}

func TestListRepoFilterMultiRepo(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)
	seedRepo(t, mux, `{"name":"other-repo"}`)
	createRelease(t, mux, `{"version":"cli/v0.1.0"}`)
	createRelease(t, mux, `{"repo":"other-repo","version":"cli/v0.1.0"}`)

	rec := doRequest(t, mux, http.MethodGet, "/releases?repo=other-repo", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /releases?repo= = %d", rec.Code)
	}
	var out []Release
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(out) != 1 || out[0].Repo != "other-repo" {
		t.Errorf("按 repo 过滤 = %+v", out)
	}
}

func TestGet(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)
	created := createRelease(t, mux, `{"version":"cli/v0.1.0"}`)

	rec := doRequest(t, mux, http.MethodGet, "/releases/"+created.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /releases/{id} = %d, 期望 200", rec.Code)
	}
	var got Release
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if got.ID != created.ID || got.Version != created.Version || got.Repo != DefaultRepo {
		t.Errorf("记录 = %+v", got)
	}

	rec = doRequest(t, mux, http.MethodGet, "/releases/not-exist", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET 不存在 = %d, 期望 404", rec.Code)
	}
	if code, _ := decodeError(t, rec); code != "not_found" {
		t.Errorf("错误码 = %q", code)
	}
}

func TestPublishTransition(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)
	created := createRelease(t, mux, `{"version":"cli/v1.0.0-alpha.1"}`)
	if created.Status != StatusStaged {
		t.Fatalf("初始状态 = %q, 期望 staged", created.Status)
	}
	seedLedger(t, mux, DefaultRepo, "cli", "v1.0.0-alpha.1")

	rec := doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/publish", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("publish = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	var published Release
	if err := json.Unmarshal(rec.Body.Bytes(), &published); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if published.Status != StatusPublished {
		t.Errorf("Status = %q, 期望 published", published.Status)
	}
	if published.UpdatedAt.Before(published.CreatedAt) {
		t.Errorf("updated_at 不应早于 created_at")
	}
	// 状态变更回写 registry：published → released。
	if got := lifecycleOf(t, mux, DefaultRepo, "cli", "v1.0.0-alpha.1"); got != registry.LifecycleReleased {
		t.Errorf("lifecycle = %q, 期望 released", got)
	}

	// 已发布不能再次 publish（只有 staged 才能流转）。
	rec = doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/publish", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复 publish = %d, 期望 409", rec.Code)
	}
}

func TestYankTransition(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)
	created := createRelease(t, mux, `{"version":"v1.0.0-alpha.1"}`)
	seedLedger(t, mux, DefaultRepo, registry.DefaultScopeName, "v1.0.0-alpha.1")

	// staged 不能直接 yank。
	rec := doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/yank", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("staged yank = %d, 期望 409", rec.Code)
	}
	if code, msg := decodeError(t, rec); code != "conflict" || !strings.Contains(msg, "published") {
		t.Errorf("错误 = %s: %s", code, msg)
	}

	if rec := doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/publish", ""); rec.Code != http.StatusOK {
		t.Fatalf("publish = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/yank", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("yank = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	var yanked Release
	if err := json.Unmarshal(rec.Body.Bytes(), &yanked); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if yanked.Status != StatusYanked {
		t.Errorf("Status = %q, 期望 yanked", yanked.Status)
	}
	if got := lifecycleOf(t, mux, DefaultRepo, registry.DefaultScopeName, "v1.0.0-alpha.1"); got != registry.LifecycleYanked {
		t.Errorf("lifecycle = %q, 期望 yanked", got)
	}

	// 终态不可逆。
	rec = doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/yank", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复 yank = %d, 期望 409", rec.Code)
	}
}

func TestPublishRequiresReadiness(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)
	seedScopeAndVersion(t, mux, DefaultRepo, "cli", "v2.0.0")
	created := createRelease(t, mux, `{"version":"cli/v2.0.0"}`)

	rec := doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/publish", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("账本不全 publish = %d, 期望 409（body: %s）", rec.Code, rec.Body.String())
	}
	code, msg := decodeError(t, rec)
	if code != "conflict" || !strings.Contains(msg, "发布就绪") || !strings.Contains(msg, "plan") {
		t.Errorf("错误 = %s: %s", code, msg)
	}

	// plan 未完成也不算就绪。
	base := "/repos/" + DefaultRepo + "/scopes/cli/versions/v2.0.0"
	if rec := doRequest(t, mux, http.MethodPost, base+"/plan", `{"items":[{"title":"a"}]}`); rec.Code != http.StatusCreated {
		t.Fatalf("seed plan = %d（body: %s）", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, mux, http.MethodPost, "/releases/"+created.ID+"/publish", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("plan 未完成 publish = %d, 期望 409（body: %s）", rec.Code, rec.Body.String())
	}
	if code, msg := decodeError(t, rec); code != "conflict" || !strings.Contains(msg, "plan") {
		t.Errorf("错误 = %s: %s", code, msg)
	}
}

func TestCreatePublishedRequiresReadiness(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)
	rec := doRequest(t, mux, http.MethodPost, "/releases", `{"version":"v2.0.0","status":"published"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("未就绪直发 published = %d, 期望 409（body: %s）", rec.Code, rec.Body.String())
	}
}

func TestCreateScopeNormalizationAndReporter(t *testing.T) {
	mux := newTestMux(t)
	seedDefaultRepo(t, mux)

	// scope + 无前缀版本：补上 scope/ 前缀。
	rec := doRequest(t, mux, http.MethodPost, "/releases", `{"scope":"cli","version":"v0.9.0","reported_by":" ci "}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var out Release
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if out.Version != "cli/v0.9.0" || out.Scope != "cli" {
		t.Errorf("version/scope = %q / %q", out.Version, out.Scope)
	}
	if out.ReportedBy != "ci" {
		t.Errorf("reported_by = %q, 期望 ci", out.ReportedBy)
	}

	// 带前缀版本与 scope 冲突 → 400。
	rec = doRequest(t, mux, http.MethodPost, "/releases", `{"scope":"studio","version":"cli/v0.9.1"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("scope 冲突 = %d, 期望 400（body: %s）", rec.Code, rec.Body.String())
	}
}

func TestPublishMissingRecord(t *testing.T) {
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodPost, "/releases/not-exist/publish", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("不存在记录 publish = %d, 期望 404", rec.Code)
	}
}

func TestRoutesDoNotUseApiPrefix(t *testing.T) {
	// 生态约定：路径直挂，不带 /api 前缀。
	mux := newTestMux(t)
	rec := doRequest(t, mux, http.MethodGet, "/api/releases", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /api/releases = %d, 期望 404（API 禁止 api/ 前缀）", rec.Code)
	}
}

func TestListStableOrder(t *testing.T) {
	// 同一时刻创建的记录按版本号升序，输出稳定。
	st, err := storage.New(storage.Config{Driver: "file", Path: t.TempDir()})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := NewService(st)
	fixed := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return fixed }
	mux := http.NewServeMux()
	registry.NewService(st).Register(mux)
	svc.Register(mux)
	seedDefaultRepo(t, mux)

	createRelease(t, mux, `{"version":"cli/v0.2.0"}`)
	createRelease(t, mux, `{"version":"cli/v0.1.0"}`)

	rec := doRequest(t, mux, http.MethodGet, "/releases", "")
	var out []Release
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(out) != 2 || out[0].Version != "cli/v0.1.0" || out[1].Version != "cli/v0.2.0" {
		t.Errorf("同刻排序 = %+v", out)
	}
}
