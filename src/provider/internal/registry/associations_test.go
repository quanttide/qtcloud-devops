package registry

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/repo"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"
)

func newTestService(t *testing.T) (*Service, *http.ServeMux, storage.Storage) {
	t.Helper()
	st, err := storage.New(storage.Config{Driver: "file", Path: t.TempDir()})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := NewService(st)
	mux := http.NewServeMux()
	svc.Register(mux)
	return svc, mux, st
}

func seedRecord(t *testing.T, st storage.Storage, collection string, fields map[string]any) {
	t.Helper()
	coll := repo.NewCollection[map[string]any](st, collection)
	rec := make(map[string]any, len(fields))
	for k, v := range fields {
		rec[k] = v
	}
	if _, err := coll.Create(&rec); err != nil {
		t.Fatalf("写入 %s 记录失败: %v", collection, err)
	}
}

func rawRecords(t *testing.T, st storage.Storage, collection string) []map[string]any {
	t.Helper()
	coll := repo.NewCollection[map[string]any](st, collection)
	items, err := coll.List()
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", collection, err)
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		out = append(out, *it)
	}
	return out
}

func hasRecord(recs []map[string]any, want func(map[string]any) bool) bool {
	for _, rec := range recs {
		if want(rec) {
			return true
		}
	}
	return false
}

func TestDeleteRepo(t *testing.T) {
	_, mux, st := newTestService(t)

	// 空仓库可直接删除；重复删除 404。
	createRepo(t, mux, "empty")
	rec := doRequest(t, mux, http.MethodDelete, "/repos/empty", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /repos/empty = %d, 期望 204（body: %s）", rec.Code, rec.Body.String())
	}
	if got := doRequest(t, mux, http.MethodGet, "/repos/empty", ""); got.Code != http.StatusNotFound {
		t.Errorf("删除后 GET = %d, 期望 404", got.Code)
	}
	if got := doRequest(t, mux, http.MethodDelete, "/repos/empty", ""); got.Code != http.StatusNotFound {
		t.Errorf("重复 DELETE = %d, 期望 404", got.Code)
	}

	// 存在 scope 时 409 并列出阻碍。
	createRepo(t, mux, "with-scope")
	createScope(t, mux, "with-scope", "cli")
	rec = doRequest(t, mux, http.MethodDelete, "/repos/with-scope", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("DELETE with-scope = %d, 期望 409", rec.Code)
	}
	if _, msg := decodeError(t, rec); !strings.Contains(msg, "cli") {
		t.Errorf("阻碍信息应列出 scope cli: %s", msg)
	}

	// 存在 release 记录时 409 并列出阻碍。
	createRepo(t, mux, "with-release")
	seedRecord(t, st, collectionReleases, map[string]any{
		"repo": "with-release", "scope": "root", "version": "v1.0.0", "status": "staged",
	})
	rec = doRequest(t, mux, http.MethodDelete, "/repos/with-release", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("DELETE with-release = %d, 期望 409", rec.Code)
	}
	if _, msg := decodeError(t, rec); !strings.Contains(msg, "v1.0.0") {
		t.Errorf("阻碍信息应列出 release 版本: %s", msg)
	}
}

func TestPatchRepoRename(t *testing.T) {
	_, mux, st := newTestService(t)
	createRepo(t, mux, "old-repo")
	createScope(t, mux, "old-repo", "cli")
	createVersion(t, mux, "old-repo", "cli", "v1.0.0")
	createRepo(t, mux, "taken")

	// 准备跨集合引用记录。
	seedRecord(t, st, collectionPlans, map[string]any{"repo": "old-repo", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionReleases, map[string]any{"repo": "old-repo", "scope": "cli", "version": "cli/v1.0.0", "status": "staged"})
	seedRecord(t, st, collectionRevisions, map[string]any{"repo": "old-repo", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionArtifacts, map[string]any{"repo": "old-repo", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionUseCases, map[string]any{"repo": "old-repo", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionDeployments, map[string]any{"repo": "old-repo", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionAudits, map[string]any{"repo": "old-repo", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionDependencies, map[string]any{
		"repo": "other-repo", "scope": "app", "version": "v1.0.0",
		"deps": []map[string]any{{"repo": "old-repo", "scope": "cli", "type": "code"}},
	})
	seedRecord(t, st, collectionDependencies, map[string]any{
		"repo": "old-repo", "scope": "cli", "version": "v1.0.0",
		"deps": []map[string]any{{"repo": "taken", "scope": "root", "type": "code"}},
	})

	rec := doRequest(t, mux, http.MethodPatch, "/repos/old-repo", `{"name":" new-repo "}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH rename = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	if got := doRequest(t, mux, http.MethodGet, "/repos/old-repo", ""); got.Code != http.StatusNotFound {
		t.Errorf("旧名 GET = %d, 期望 404", got.Code)
	}
	if got := doRequest(t, mux, http.MethodGet, "/repos/new-repo/scopes/cli/versions/v1.0.0", ""); got.Code != http.StatusOK {
		t.Errorf("新名下 version GET = %d, 期望 200", got.Code)
	}

	for _, c := range []string{
		collectionPlans, collectionReleases, collectionRevisions, collectionArtifacts,
		collectionUseCases, collectionDeployments, collectionAudits,
	} {
		recs := rawRecords(t, st, c)
		if !hasRecord(recs, func(m map[string]any) bool { return m["repo"] == "new-repo" }) {
			t.Errorf("%s 未同步 repo 引用: %+v", c, recs)
		}
		if hasRecord(recs, func(m map[string]any) bool { return m["repo"] == "old-repo" }) {
			t.Errorf("%s 仍残留旧 repo 引用: %+v", c, recs)
		}
	}
	// 依赖目标引用（来自其它仓库）也同步。
	deps := rawRecords(t, st, collectionDependencies)
	if !hasRecord(deps, func(m map[string]any) bool {
		targets, _ := m["deps"].([]any)
		if len(targets) != 1 {
			return false
		}
		target, _ := targets[0].(map[string]any)
		return target["repo"] == "new-repo"
	}) {
		t.Errorf("依赖目标 repo 引用未同步: %+v", deps)
	}

	// 冲突 / 非法 / 缺失 / 未知字段。
	if rec := doRequest(t, mux, http.MethodPatch, "/repos/new-repo", `{"name":"taken"}`); rec.Code != http.StatusConflict {
		t.Errorf("重名 rename = %d, 期望 409", rec.Code)
	}
	if rec := doRequest(t, mux, http.MethodPatch, "/repos/new-repo", `{"name":"bad name"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("非法名 rename = %d, 期望 400", rec.Code)
	}
	if rec := doRequest(t, mux, http.MethodPatch, "/repos/missing", `{"name":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("缺失 repo rename = %d, 期望 404", rec.Code)
	}
	if rec := doRequest(t, mux, http.MethodPatch, "/repos/new-repo", `{"unknown":1}`); rec.Code != http.StatusBadRequest {
		t.Errorf("未知字段 rename = %d, 期望 400", rec.Code)
	}
}

func TestDeleteScopeCascadeAndBlockers(t *testing.T) {
	_, mux, st := newTestService(t)
	createRepo(t, mux, "qtcloud-devops")
	createScope(t, mux, "qtcloud-devops", "cli")
	createScope(t, mux, "qtcloud-devops", "keep")
	createVersion(t, mux, "qtcloud-devops", "cli", "v1.0.0")
	createVersion(t, mux, "qtcloud-devops", "cli", "v1.1.0")
	seedRecord(t, st, collectionPlans, map[string]any{"repo": "qtcloud-devops", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionPlans, map[string]any{"repo": "qtcloud-devops", "scope": "cli", "version": "v1.1.0"})

	rec := doRequest(t, mux, http.MethodDelete, "/repos/qtcloud-devops/scopes/cli", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE scope = %d, 期望 204（body: %s）", rec.Code, rec.Body.String())
	}
	if got := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli", ""); got.Code != http.StatusNotFound {
		t.Errorf("删除后 scope GET = %d, 期望 404", got.Code)
	}
	if got := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/keep", ""); got.Code != http.StatusOK {
		t.Errorf("其它 scope GET = %d, 期望 200", got.Code)
	}
	if recs := rawRecords(t, st, collectionPlans); len(recs) != 0 {
		t.Errorf("scope 下 plans 未级联删除: %+v", recs)
	}

	// 关联记录阻断：每类各建一个 scope。
	createScope(t, mux, "qtcloud-devops", "busy")
	seedRecord(t, st, collectionReleases, map[string]any{"repo": "qtcloud-devops", "scope": "busy", "version": "busy/v1.0.0", "status": "staged"})
	seedRecord(t, st, collectionRevisions, map[string]any{"repo": "qtcloud-devops", "scope": "busy", "version": "v1.0.0"})
	seedRecord(t, st, collectionArtifacts, map[string]any{"repo": "qtcloud-devops", "scope": "busy", "version": "v1.0.0"})
	seedRecord(t, st, collectionUseCases, map[string]any{"repo": "qtcloud-devops", "scope": "busy", "version": "v1.0.0"})
	seedRecord(t, st, collectionDeployments, map[string]any{"repo": "qtcloud-devops", "scope": "busy", "version": "v1.0.0"})
	seedRecord(t, st, collectionAudits, map[string]any{"repo": "qtcloud-devops", "scope": "busy", "version": "v1.0.0"})
	seedRecord(t, st, collectionDependencies, map[string]any{"repo": "qtcloud-devops", "scope": "busy", "version": "v1.0.0"})
	rec = doRequest(t, mux, http.MethodDelete, "/repos/qtcloud-devops/scopes/busy", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("DELETE busy scope = %d, 期望 409", rec.Code)
	}
	_, msg := decodeError(t, rec)
	for _, want := range []string{"release", "artifact", "use-case", "dependency", "revision", "deployment", "audit"} {
		if !strings.Contains(msg, want) {
			t.Errorf("阻碍信息缺少 %s: %s", want, msg)
		}
	}
	if got := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/busy", ""); got.Code != http.StatusOK {
		t.Errorf("冲突后 scope 应保留: %d", got.Code)
	}
}

func TestDeleteVersionCascadeAndBlockers(t *testing.T) {
	_, mux, st := newTestService(t)
	createRepo(t, mux, "qtcloud-devops")
	createScope(t, mux, "qtcloud-devops", "cli")
	createVersion(t, mux, "qtcloud-devops", "cli", "v1.0.0")
	createVersion(t, mux, "qtcloud-devops", "cli", "v1.1.0")
	seedRecord(t, st, collectionPlans, map[string]any{"repo": "qtcloud-devops", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionPlans, map[string]any{"repo": "qtcloud-devops", "scope": "cli", "version": "v1.1.0"})

	rec := doRequest(t, mux, http.MethodDelete, "/repos/qtcloud-devops/scopes/cli/versions/v1.0.0", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE version = %d, 期望 204（body: %s）", rec.Code, rec.Body.String())
	}
	if got := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v1.0.0", ""); got.Code != http.StatusNotFound {
		t.Errorf("删除后 version GET = %d, 期望 404", got.Code)
	}
	if got := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v1.1.0", ""); got.Code != http.StatusOK {
		t.Errorf("其它版本应保留: %d", got.Code)
	}
	plans := rawRecords(t, st, collectionPlans)
	if len(plans) != 1 || plans[0]["version"] != "v1.1.0" {
		t.Errorf("应仅级联删除该版本 plan: %+v", plans)
	}

	// release 记录阻断（含预发布版本按独立记录处理）。
	createVersion(t, mux, "qtcloud-devops", "cli", "v2.0.0-rc.1")
	seedRecord(t, st, collectionReleases, map[string]any{"repo": "qtcloud-devops", "scope": "cli", "version": "cli/v2.0.0-rc.1", "status": "staged"})
	rec = doRequest(t, mux, http.MethodDelete, "/repos/qtcloud-devops/scopes/cli/versions/v2.0.0-rc.1", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("有 release 时 DELETE version = %d, 期望 409", rec.Code)
	}
	if _, msg := decodeError(t, rec); !strings.Contains(msg, "v2.0.0-rc.1") {
		t.Errorf("阻碍信息应列出 release 版本: %s", msg)
	}
	if got := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli/versions/v2.0.0-rc.1", ""); got.Code != http.StatusOK {
		t.Errorf("冲突后 version 应保留: %d", got.Code)
	}

	// 其它账本证据同样阻断。
	createVersion(t, mux, "qtcloud-devops", "cli", "v3.0.0")
	seedRecord(t, st, collectionArtifacts, map[string]any{"repo": "qtcloud-devops", "scope": "cli", "version": "v3.0.0"})
	if rec := doRequest(t, mux, http.MethodDelete, "/repos/qtcloud-devops/scopes/cli/versions/v3.0.0", ""); rec.Code != http.StatusConflict {
		t.Errorf("有 artifact 时 DELETE version = %d, 期望 409", rec.Code)
	}
	if rec := doRequest(t, mux, http.MethodDelete, "/repos/qtcloud-devops/scopes/cli/versions/v9.9.9", ""); rec.Code != http.StatusNotFound {
		t.Errorf("缺失 version DELETE = %d, 期望 404", rec.Code)
	}
}

func TestPatchScopeRenameSync(t *testing.T) {
	_, mux, st := newTestService(t)
	createRepo(t, mux, "qtcloud-devops")
	createScope(t, mux, "qtcloud-devops", "cli")
	createScope(t, mux, "qtcloud-devops", "app")
	createVersion(t, mux, "qtcloud-devops", "cli", "v1.0.0")
	createVersion(t, mux, "qtcloud-devops", "app", "v1.0.0")

	seedRecord(t, st, collectionPlans, map[string]any{"repo": "qtcloud-devops", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionReleases, map[string]any{
		"repo": "qtcloud-devops", "scope": "cli", "version": "cli/v1.0.0", "status": "staged",
	})
	seedRecord(t, st, collectionRevisions, map[string]any{
		"repo": "qtcloud-devops", "scope": "cli", "version": "v1.0.0",
		"scopes": []map[string]any{{"scope": "cli", "version": "v1.0.0"}},
	})
	seedRecord(t, st, collectionArtifacts, map[string]any{"repo": "qtcloud-devops", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionUseCases, map[string]any{"repo": "qtcloud-devops", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionDeployments, map[string]any{"repo": "qtcloud-devops", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionAudits, map[string]any{"repo": "qtcloud-devops", "scope": "cli", "version": "v1.0.0"})
	seedRecord(t, st, collectionDependencies, map[string]any{
		"repo": "qtcloud-devops", "scope": "app", "version": "v1.0.0",
		"deps": []map[string]any{{"repo": "qtcloud-devops", "scope": "cli", "type": "code", "version": "v1.0.0"}},
	})

	rec := doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-devops/scopes/cli", `{"name":"client"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH scope rename = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	if got := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/cli", ""); got.Code != http.StatusNotFound {
		t.Errorf("旧名 scope GET = %d, 期望 404", got.Code)
	}
	if got := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops/scopes/client/versions/v1.0.0", ""); got.Code != http.StatusOK {
		t.Errorf("新名下 version GET = %d, 期望 200", got.Code)
	}

	releases := rawRecords(t, st, collectionReleases)
	if !hasRecord(releases, func(m map[string]any) bool {
		return m["scope"] == "client" && m["version"] == "client/v1.0.0"
	}) {
		t.Errorf("release scope / version 前缀未同步: %+v", releases)
	}
	revisions := rawRecords(t, st, collectionRevisions)
	if !hasRecord(revisions, func(m map[string]any) bool {
		if m["scope"] != "client" {
			return false
		}
		refs, _ := m["scopes"].([]any)
		if len(refs) != 1 {
			return false
		}
		ref, _ := refs[0].(map[string]any)
		return ref["scope"] == "client"
	}) {
		t.Errorf("revision 及其 scopes 对位未同步: %+v", revisions)
	}
	for _, c := range []string{collectionPlans, collectionArtifacts, collectionUseCases, collectionDeployments, collectionAudits} {
		recs := rawRecords(t, st, c)
		if !hasRecord(recs, func(m map[string]any) bool { return m["scope"] == "client" }) {
			t.Errorf("%s scope 引用未同步: %+v", c, recs)
		}
	}
	deps := rawRecords(t, st, collectionDependencies)
	if !hasRecord(deps, func(m map[string]any) bool {
		targets, _ := m["deps"].([]any)
		if len(targets) != 1 {
			return false
		}
		target, _ := targets[0].(map[string]any)
		return target["scope"] == "client"
	}) {
		t.Errorf("依赖目标 scope 引用未同步: %+v", deps)
	}

	// 冲突 / 保留名 / 非法 / 缺失。
	if rec := doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-devops/scopes/client", `{"name":"app"}`); rec.Code != http.StatusConflict {
		t.Errorf("scope 重名 rename = %d, 期望 409", rec.Code)
	}
	if rec := doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-devops/scopes/client", `{"name":"drift"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("保留名 rename = %d, 期望 400", rec.Code)
	}
	if rec := doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-devops/scopes/client", `{"name":"bad name"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("非法名 rename = %d, 期望 400", rec.Code)
	}
	if rec := doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-devops/scopes/missing", `{"name":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("缺失 scope rename = %d, 期望 404", rec.Code)
	}
}

func TestPatchDefaultScopeRename(t *testing.T) {
	_, mux, st := newTestService(t)
	createRepo(t, mux, "qtcloud-devops")
	createScope(t, mux, "qtcloud-devops", "root")
	createVersion(t, mux, "qtcloud-devops", "root", "v1.0.0")
	seedRecord(t, st, collectionReleases, map[string]any{
		"repo": "qtcloud-devops", "scope": "root", "version": "v1.0.0", "status": "staged",
	})

	rec := doRequest(t, mux, http.MethodPatch, "/repos/qtcloud-devops/scopes/root", `{"name":"trunk"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH 默认 scope rename = %d（body: %s）", rec.Code, rec.Body.String())
	}
	repoResp := doRequest(t, mux, http.MethodGet, "/repos/qtcloud-devops", "")
	var repoRec Repo
	if err := json.Unmarshal(repoResp.Body.Bytes(), &repoRec); err != nil {
		t.Fatalf("repo 响应不是合法 JSON: %v", err)
	}
	if repoRec.DefaultScope != "trunk" {
		t.Errorf("default_scope = %q, 期望 trunk", repoRec.DefaultScope)
	}
	releases := rawRecords(t, st, collectionReleases)
	if !hasRecord(releases, func(m map[string]any) bool {
		return m["scope"] == "trunk" && m["version"] == "v1.0.0"
	}) {
		t.Errorf("默认 scope rename 后 release version 应保持裸版本且 scope=trunk: %+v", releases)
	}
}
