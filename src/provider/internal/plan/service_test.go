package plan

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
	"github.com/quanttide/qtcloud-devops/provider/internal/usecase"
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
	usecase.NewService(st).Register(mux)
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

// seedRepoScope 创建仓库 qtcloud-devops 与 scope cli。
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

// seedVersion 在指定 scope 下登记版本。
func seedVersion(t *testing.T, mux *http.ServeMux, repoName, scopeName, version string) {
	t.Helper()
	rec := doRequest(t, mux, http.MethodPost,
		"/repos/"+repoName+"/scopes/"+scopeName+"/versions",
		`{"version":"`+version+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST version %s = %d, 期望 201（body: %s）", version, rec.Code, rec.Body.String())
	}
}

func planPath(repoName, scopeName, version string) string {
	return "/repos/" + repoName + "/scopes/" + scopeName + "/versions/" + version + "/plan"
}

func decodePlanResponse(t *testing.T, rec *httptest.ResponseRecorder) PlanResponse {
	t.Helper()
	var out PlanResponse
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

func TestCreatePlanWithItems(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")

	rec := doRequest(t, mux, http.MethodPost, planPath("qtcloud-devops", "cli", "v0.14.0"),
		`{"items":[
			{"title":" contract 消费对齐云端 ","category":"changed"},
			{"title":"code status --json","category":"added","done":true}
		]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST plan = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	got := decodePlanResponse(t, rec)
	if got.ID == "" || got.Repo != "qtcloud-devops" || got.Scope != "cli" ||
		got.Version != "v0.14.0" || got.Prerelease {
		t.Errorf("plan 标准字段 = %+v", got)
	}
	if got.Progress != (Progress{Done: 1, Total: 2}) {
		t.Errorf("progress = %+v, 期望 1/2", got.Progress)
	}
	if len(got.Items) != 2 {
		t.Fatalf("items 数量 = %d, 期望 2", len(got.Items))
	}
	first, second := got.Items[0], got.Items[1]
	if first.ID == "" || second.ID == "" || first.ID == second.ID {
		t.Errorf("条目应各自分配不同 ID：%+v", got.Items)
	}
	if first.Title != "contract 消费对齐云端" || first.Category != "changed" || first.Done {
		t.Errorf("第 1 条 = %+v", first)
	}
	if second.Title != "code status --json" || second.Category != "added" || !second.Done {
		t.Errorf("第 2 条 = %+v", second)
	}
	if first.CreatedAt.IsZero() || first.UpdatedAt.IsZero() || got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Error("应填充时间戳")
	}

	// 读取 plan：含 items 与 progress。
	rec = doRequest(t, mux, http.MethodGet, planPath("qtcloud-devops", "cli", "v0.14.0"), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET plan = %d（body: %s）", rec.Code, rec.Body.String())
	}
	read := decodePlanResponse(t, rec)
	if read.ID != got.ID || read.Progress != got.Progress || len(read.Items) != 2 {
		t.Errorf("读取结果 = %+v", read)
	}

	// 列出 scope 下 plans。
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/plans", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET plans = %d（body: %s）", rec.Code, rec.Body.String())
	}
	var list []PlanResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("列表不是合法 JSON: %v", err)
	}
	if len(list) != 1 || list[0].ID != got.ID || list[0].Progress.Done != 1 {
		t.Errorf("plans 列表 = %+v", list)
	}
}

func TestCreatePlanEmptyAndPrerelease(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0-rc.1")

	rec := doRequest(t, mux, http.MethodPost, planPath("qtcloud-devops", "cli", "v0.14.0-rc.1"), `{}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST plan = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Errorf("空 plan items 应为 []：%s", rec.Body.String())
	}
	got := decodePlanResponse(t, rec)
	if !got.Prerelease {
		t.Error("v0.14.0-rc.1 应标记 prerelease=true")
	}
	if got.Progress != (Progress{Done: 0, Total: 0}) || len(got.Items) != 0 {
		t.Errorf("空 plan = %+v", got)
	}
}

func TestCreatePlanValidation(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
	path := planPath("qtcloud-devops", "cli", "v0.14.0")

	bodies := []string{
		`not-json`,
		`{"items":[{"title":""}]}`,
		`{"items":[{"title":"   "}]}`,
		`{"items":[{"title":"x","category":"bogus"}]}`,
		`{"items":[{"title":"x","category":"Added"}]}`,
		`{"progress":{"done":1,"total":1}}`,
		`{"items":[{"title":"x","id":"server-side"}]}`,
		`{"repo":"other"}`,
	}
	for _, body := range bodies {
		rec := doRequest(t, mux, http.MethodPost, path, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("POST plan %s = %d, 期望 400", body, rec.Code)
			continue
		}
		if code, _ := decodeError(t, rec); code != "invalid_request" {
			t.Errorf("错误码 = %q, 期望 invalid_request", code)
		}
	}
}

func TestCreatePlanConflict(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
	path := planPath("qtcloud-devops", "cli", "v0.14.0")
	rec := doRequest(t, mux, http.MethodPost, path, `{}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("首次创建 = %d, 期望 201", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodPost, path, `{}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复创建 = %d, 期望 409", rec.Code)
	}
	code, msg := decodeError(t, rec)
	if code != "conflict" || !strings.Contains(msg, "已存在") {
		t.Errorf("错误 = %q %q", code, msg)
	}
}

func TestRequiresRegistryVersion(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")

	// 仓库不存在。
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/repos/missing/scopes/cli/plans", ""},
		{http.MethodPost, planPath("missing", "cli", "v0.14.0"), `{}`},
		{http.MethodGet, planPath("missing", "cli", "v0.14.0"), ""},
	} {
		rec := doRequest(t, mux, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, 期望 404", tc.method, tc.path, rec.Code)
		}
	}

	// scope 不存在。
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/repos/qtcloud-devops/scopes/missing/plans", ""},
		{http.MethodPost, planPath("qtcloud-devops", "missing", "v0.14.0"), `{}`},
	} {
		rec := doRequest(t, mux, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, 期望 404", tc.method, tc.path, rec.Code)
		}
	}

	// 版本不存在：plan 不隐式创建版本。
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, planPath("qtcloud-devops", "cli", "v9.9.9"), `{}`},
		{http.MethodGet, planPath("qtcloud-devops", "cli", "v9.9.9"), ""},
		{http.MethodDelete, planPath("qtcloud-devops", "cli", "v9.9.9"), ""},
		{http.MethodPost, planPath("qtcloud-devops", "cli", "v9.9.9") + "/items", `{"title":"x"}`},
		{http.MethodPost, planPath("qtcloud-devops", "cli", "v9.9.9") + "/clean", ""},
	} {
		rec := doRequest(t, mux, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, 期望 404", tc.method, tc.path, rec.Code)
		}
		if code, _ := decodeError(t, rec); code != "not_found" {
			t.Errorf("错误码 = %q, 期望 not_found", code)
		}
	}

	// 版本仍只有登记的那一个。
	rec := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions", "")
	var versions []registry.Version
	if err := json.Unmarshal(rec.Body.Bytes(), &versions); err != nil {
		t.Fatalf("versions 不是合法 JSON: %v", err)
	}
	if len(versions) != 1 || versions[0].Version != "v0.14.0" {
		t.Errorf("versions = %+v，plan 不应创建版本", versions)
	}
}

func TestPlanNotFoundForExistingVersion(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
	path := planPath("qtcloud-devops", "cli", "v0.14.0")

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, path, ""},
		{http.MethodDelete, path, ""},
		{http.MethodPost, path + "/items", `{"title":"x"}`},
		{http.MethodPatch, path + "/items/any", `{"done":true}`},
		{http.MethodDelete, path + "/items/any", ""},
		{http.MethodPost, path + "/clean", ""},
	} {
		rec := doRequest(t, mux, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, 期望 404", tc.method, tc.path, rec.Code)
		}
		if code, _ := decodeError(t, rec); code != "not_found" {
			t.Errorf("错误码 = %q, 期望 not_found", code)
		}
	}
}

func TestItemLifecycle(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
	path := planPath("qtcloud-devops", "cli", "v0.14.0")

	rec := doRequest(t, mux, http.MethodPost, path, `{"items":[{"title":"keep"}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST plan = %d（body: %s）", rec.Code, rec.Body.String())
	}

	// 新增条目：title trim、done 省略为 false。
	rec = doRequest(t, mux, http.MethodPost, path+"/items", `{"title":"  new item  ","category":"fixed"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST item = %d, 期望 201（body: %s）", rec.Code, rec.Body.String())
	}
	afterAdd := decodePlanResponse(t, rec)
	if len(afterAdd.Items) != 2 || afterAdd.Progress != (Progress{Done: 0, Total: 2}) {
		t.Fatalf("新增后 = %+v", afterAdd)
	}
	added := afterAdd.Items[1]
	if added.Title != "new item" || added.Category != "fixed" || added.Done || added.ID == "" {
		t.Errorf("新增条目 = %+v", added)
	}

	// 新增已完成条目。
	rec = doRequest(t, mux, http.MethodPost, path+"/items", `{"title":"done item","done":true}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST done item = %d（body: %s）", rec.Code, rec.Body.String())
	}
	afterDone := decodePlanResponse(t, rec)
	if afterDone.Progress != (Progress{Done: 1, Total: 3}) {
		t.Errorf("完成度 = %+v, 期望 1/3", afterDone.Progress)
	}

	// PATCH 勾选完成。
	itemPath := path + "/items/" + added.ID
	rec = doRequest(t, mux, http.MethodPatch, itemPath, `{"done":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH item = %d（body: %s）", rec.Code, rec.Body.String())
	}
	patched := decodePlanResponse(t, rec)
	if patched.Progress != (Progress{Done: 2, Total: 3}) || !patched.Items[1].Done {
		t.Errorf("勾选完成 = %+v", patched)
	}

	// PATCH title + category。
	rec = doRequest(t, mux, http.MethodPatch, itemPath, `{"title":" renamed ","category":"security"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH title = %d（body: %s）", rec.Code, rec.Body.String())
	}
	renamed := decodePlanResponse(t, rec)
	if renamed.Items[1].Title != "renamed" || renamed.Items[1].Category != "security" {
		t.Errorf("改名后 = %+v", renamed.Items[1])
	}

	// PATCH category 传空字符串清除分类。
	rec = doRequest(t, mux, http.MethodPatch, itemPath, `{"category":""}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH clear category = %d（body: %s）", rec.Code, rec.Body.String())
	}
	cleared := decodePlanResponse(t, rec)
	if cleared.Items[1].Category != "" {
		t.Errorf("清除分类后 = %+v", cleared.Items[1])
	}

	// PATCH 空对象：不改动，原样返回。
	rec = doRequest(t, mux, http.MethodPatch, itemPath, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH empty = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if got := decodePlanResponse(t, rec); got.UpdatedAt != cleared.UpdatedAt {
		t.Errorf("空 PATCH 不应刷新 updated_at：%v → %v", cleared.UpdatedAt, got.UpdatedAt)
	}

	// PATCH 校验与不存在。
	for _, body := range []string{`not-json`, `{"title":"  "}`, `{"category":"bogus"}`, `{"id":"x"}`} {
		rec = doRequest(t, mux, http.MethodPatch, itemPath, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("PATCH %s = %d, 期望 400", body, rec.Code)
		}
	}
	rec = doRequest(t, mux, http.MethodPatch, path+"/items/missing", `{"done":true}`)
	if rec.Code != http.StatusNotFound {
		t.Errorf("PATCH 不存在条目 = %d, 期望 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodDelete, path+"/items/missing", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("DELETE 不存在条目 = %d, 期望 404", rec.Code)
	}

	// DELETE item：进度重算。
	rec = doRequest(t, mux, http.MethodDelete, itemPath, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE item = %d（body: %s）", rec.Code, rec.Body.String())
	}
	deleted := decodePlanResponse(t, rec)
	if len(deleted.Items) != 2 || deleted.Progress != (Progress{Done: 1, Total: 2}) {
		t.Errorf("删除后 = %+v", deleted)
	}

	// 删除全部条目后 items 仍为 []，progress 归零。
	for _, it := range append([]PlanItem{}, deleted.Items...) {
		rec = doRequest(t, mux, http.MethodDelete, path+"/items/"+it.ID, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("DELETE item %s = %d（body: %s）", it.ID, rec.Code, rec.Body.String())
		}
	}
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Errorf("清空后 items 应为 []：%s", rec.Body.String())
	}
	emptied := decodePlanResponse(t, rec)
	if emptied.Progress != (Progress{Done: 0, Total: 0}) {
		t.Errorf("清空后 progress = %+v", emptied.Progress)
	}
}

func TestItemValidation(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
	path := planPath("qtcloud-devops", "cli", "v0.14.0")
	if rec := doRequest(t, mux, http.MethodPost, path, `{}`); rec.Code != http.StatusCreated {
		t.Fatalf("POST plan = %d", rec.Code)
	}
	for _, body := range []string{
		`not-json`,
		`{"title":""}`,
		`{"title":"   "}`,
		`{"title":"x","category":"bogus"}`,
		`{"title":"x","done":true,"id":"x"}`,
	} {
		rec := doRequest(t, mux, http.MethodPost, path+"/items", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("POST item %s = %d, 期望 400", body, rec.Code)
		}
		if code, _ := decodeError(t, rec); code != "invalid_request" {
			t.Errorf("错误码 = %q, 期望 invalid_request", code)
		}
	}
}

func TestCleanCompletedItems(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
	path := planPath("qtcloud-devops", "cli", "v0.14.0")

	rec := doRequest(t, mux, http.MethodPost, path, `{"items":[
		{"title":"a","done":true},
		{"title":"b"},
		{"title":"c","done":true}
	]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST plan = %d（body: %s）", rec.Code, rec.Body.String())
	}

	rec = doRequest(t, mux, http.MethodPost, path+"/clean", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST clean = %d（body: %s）", rec.Code, rec.Body.String())
	}
	cleaned := decodePlanResponse(t, rec)
	if len(cleaned.Items) != 1 || cleaned.Items[0].Title != "b" ||
		cleaned.Progress != (Progress{Done: 0, Total: 1}) {
		t.Errorf("clean 后 = %+v", cleaned)
	}

	// 没有已完成条目时原样返回，不刷新 updated_at。
	rec = doRequest(t, mux, http.MethodPost, path+"/clean", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("再次 clean = %d（body: %s）", rec.Code, rec.Body.String())
	}
	again := decodePlanResponse(t, rec)
	if len(again.Items) != 1 || again.UpdatedAt != cleaned.UpdatedAt {
		t.Errorf("再次 clean 应原样返回：%+v（原 %v）", again, cleaned.UpdatedAt)
	}

	// plan 本身保留。
	rec = doRequest(t, mux, http.MethodGet, path, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET plan = %d", rec.Code)
	}
}

func TestDeletePlan(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
	path := planPath("qtcloud-devops", "cli", "v0.14.0")
	if rec := doRequest(t, mux, http.MethodPost, path, `{"items":[{"title":"a"}]}`); rec.Code != http.StatusCreated {
		t.Fatalf("POST plan = %d", rec.Code)
	}

	rec := doRequest(t, mux, http.MethodDelete, path, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE plan = %d, 期望 204（body: %s）", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("204 不应有响应体: %q", rec.Body.String())
	}
	if rec := doRequest(t, mux, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("删除后 GET = %d, 期望 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/plans", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("删除后列表 = %s, 期望 []", rec.Body.String())
	}
}

func TestListPlansSortedAndScoped(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.13.0")
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.12.0")
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0-rc.1")

	// 另一个 scope 下的版本与 plan，不应出现在 cli 列表里。
	rec := doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"provider"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST provider scope = %d", rec.Code)
	}
	seedVersion(t, mux, "qtcloud-devops", "provider", "v0.1.0")

	for _, version := range []string{"v0.13.0", "v0.12.0", "v0.14.0-rc.1"} {
		rec = doRequest(t, mux, http.MethodPost, planPath("qtcloud-devops", "cli", version),
			`{"items":[{"title":"a"}]}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST plan %s = %d（body: %s）", version, rec.Code, rec.Body.String())
		}
	}
	if rec := doRequest(t, mux, http.MethodPost, planPath("qtcloud-devops", "provider", "v0.1.0"), `{}`); rec.Code != http.StatusCreated {
		t.Fatalf("POST provider plan = %d", rec.Code)
	}

	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/plans", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET plans = %d", rec.Code)
	}
	var list []PlanResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("列表不是合法 JSON: %v", err)
	}
	var gotVersions []string
	for _, p := range list {
		gotVersions = append(gotVersions, p.Version)
	}
	want := []string{"v0.12.0", "v0.13.0", "v0.14.0-rc.1"}
	if len(gotVersions) != len(want) {
		t.Fatalf("versions = %v, 期望 %v", gotVersions, want)
	}
	for i := range want {
		if gotVersions[i] != want[i] {
			t.Errorf("排序 = %v, 期望 %v", gotVersions, want)
			break
		}
	}
	if list[2].Prerelease != true || list[0].Prerelease {
		t.Errorf("prerelease 标记 = %+v", list)
	}

	// 没有 plan 的 scope 返回 []。
	if rec := doRequest(t, mux, http.MethodPost, "/repos/qtcloud-devops/scopes", `{"name":"empty"}`); rec.Code != http.StatusCreated {
		t.Fatalf("POST empty scope = %d", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/empty/plans", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("空 scope 列表 = %s, 期望 []", rec.Body.String())
	}
}

func TestUpdatedAtRefreshOnItemChange(t *testing.T) {
	mux, svc := newTestMuxWithService(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
	path := planPath("qtcloud-devops", "cli", "v0.14.0")

	t0 := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return t0 }
	rec := doRequest(t, mux, http.MethodPost, path, `{"items":[{"title":"a"}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST plan = %d（body: %s）", rec.Code, rec.Body.String())
	}
	created := decodePlanResponse(t, rec)
	if !created.CreatedAt.Equal(t0) || !created.UpdatedAt.Equal(t0) {
		t.Fatalf("创建时间戳 = %v / %v, 期望 %v", created.CreatedAt, created.UpdatedAt, t0)
	}

	t1 := t0.Add(5 * time.Minute)
	svc.now = func() time.Time { return t1 }
	rec = doRequest(t, mux, http.MethodPatch, path+"/items/"+created.Items[0].ID, `{"done":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH item = %d（body: %s）", rec.Code, rec.Body.String())
	}
	updated := decodePlanResponse(t, rec)
	if !updated.UpdatedAt.Equal(t1) || !updated.Items[0].UpdatedAt.Equal(t1) {
		t.Errorf("条目变更应刷新 plan 与条目的 updated_at：%+v", updated)
	}
	if !updated.CreatedAt.Equal(t0) || !updated.Items[0].CreatedAt.Equal(t0) {
		t.Errorf("created_at 不应变：%+v", updated)
	}
}

// seedUseCaseKeys 为 (qtcloud-devops, cli, version) 上报 use case，登记能力 key。
func seedUseCaseKeys(t *testing.T, mux *http.ServeMux, version string, keys ...string) {
	t.Helper()
	cases := make([]string, 0, len(keys))
	for _, k := range keys {
		cases = append(cases, `{"key":"`+k+`","title":"t","status":"passed"}`)
	}
	rec := doRequest(t, mux, http.MethodPut,
		"/repos/qtcloud-devops/scopes/cli/versions/"+version+"/use-case",
		`{"cases":[`+strings.Join(cases, ",")+`]}`)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("PUT use-case %s = %d（body: %s）", version, rec.Code, rec.Body.String())
	}
}

func TestUseCaseKeysLink(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.1")
	seedUseCaseKeys(t, mux, "v0.15.0", "auth.login", "plan.item.create")
	// 另一版本的能力也在同 scope 能力清单内（按 scope 并集校验）。
	seedUseCaseKeys(t, mux, "v0.15.1", "release.publish")

	// 创建 plan 时条目携带 use_case_keys：trim、去重保序。
	rec := doRequest(t, mux, http.MethodPost, planPath("qtcloud-devops", "cli", "v0.15.0"),
		`{"items":[{"title":"登录能力","category":"added","use_case_keys":[" auth.login ","auth.login","release.publish"]}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST plan = %d（body: %s）", rec.Code, rec.Body.String())
	}
	plan := decodePlanResponse(t, rec)
	if want := []string{"auth.login", "release.publish"}; !slices.Equal(plan.Items[0].UseCaseKeys, want) {
		t.Errorf("use_case_keys = %v, 期望 %v（trim 并去重保序）", plan.Items[0].UseCaseKeys, want)
	}

	// 新增条目：引用未知能力 400。
	rec = doRequest(t, mux, http.MethodPost, planPath("qtcloud-devops", "cli", "v0.15.0")+"/items",
		`{"title":"未知","use_case_keys":["auth.logout"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("未知 use_case_keys = %d, 期望 400（body: %s）", rec.Code, rec.Body.String())
	}
	if code, msg := decodeError(t, rec); code != "invalid_request" || !strings.Contains(msg, "auth.logout") {
		t.Errorf("错误 = %s / %s", code, msg)
	}

	// 新增条目：空项 400。
	rec = doRequest(t, mux, http.MethodPost, planPath("qtcloud-devops", "cli", "v0.15.0")+"/items",
		`{"title":"空项","use_case_keys":[" "]}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("空 use_case_keys 项 = %d, 期望 400（body: %s）", rec.Code, rec.Body.String())
	}

	// 新增条目：合法引用（无 use case 登记的版本仍可用同 scope 能力）。
	rec = doRequest(t, mux, http.MethodPost, planPath("qtcloud-devops", "cli", "v0.15.0")+"/items",
		`{"title":"带能力","use_case_keys":["plan.item.create"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST item use_case_keys = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if len(rec.Body.Bytes()) == 0 {
		t.Fatal("响应体为空")
	}

	// PATCH 设置 / 清空 use_case_keys。
	itemID := plan.Items[0].ID
	rec = doRequest(t, mux, http.MethodPatch, planPath("qtcloud-devops", "cli", "v0.15.0")+"/items/"+itemID,
		`{"use_case_keys":["plan.item.create"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH use_case_keys = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if got := decodePlanResponse(t, rec).Items[0].UseCaseKeys; !slices.Equal(got, []string{"plan.item.create"}) {
		t.Errorf("PATCH 后 = %v", got)
	}
	rec = doRequest(t, mux, http.MethodPatch, planPath("qtcloud-devops", "cli", "v0.15.0")+"/items/"+itemID,
		`{"use_case_keys":[]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH 清空 = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if got := decodePlanResponse(t, rec).Items[0].UseCaseKeys; len(got) != 0 {
		t.Errorf("清空后 = %v", got)
	}
	rec = doRequest(t, mux, http.MethodPatch, planPath("qtcloud-devops", "cli", "v0.15.0")+"/items/"+itemID,
		`{"use_case_keys":["auth.logout"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("PATCH 未知能力 = %d, 期望 400（body: %s）", rec.Code, rec.Body.String())
	}
}

// TestUseCaseKeysEmptyAllowed 验证空 use_case_keys 与省略等价，且无需任何 use case 登记。
func TestUseCaseKeysEmptyAllowed(t *testing.T) {
	mux := newTestMux(t)
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.15.0")
	rec := doRequest(t, mux, http.MethodPost, planPath("qtcloud-devops", "cli", "v0.15.0"),
		`{"items":[{"title":"无关联"}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST plan = %d（body: %s）", rec.Code, rec.Body.String())
	}
	if got := decodePlanResponse(t, rec).Items[0].UseCaseKeys; len(got) != 0 {
		t.Errorf("use_case_keys 应为空: %v", got)
	}
}
