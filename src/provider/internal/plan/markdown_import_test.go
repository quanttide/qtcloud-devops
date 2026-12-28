package plan

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/quanttide/qtcloud-devops/provider/internal/auth"
)

func doImport(t *testing.T, mux *http.ServeMux, path, markdown string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{"markdown": markdown})
	if err != nil {
		t.Fatalf("编码请求失败: %v", err)
	}
	return doRequest(t, mux, http.MethodPut, path, string(body))
}

func decodePlanList(t *testing.T, rec *httptest.ResponseRecorder) []PlanResponse {
	t.Helper()
	var out []PlanResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 Plan[] JSON: %v（body: %s）", err, rec.Body.String())
	}
	return out
}

func TestRoadmapImportReplacesAndCreates(t *testing.T) {
	reply := `{"versions":[
		{"version":"v0.14.0","items":[
			{"title":" 新功能 ","category":"added","done":false,"use_case_keys":["auth.login"]},
			{"title":"修复","category":"Fixed","done":true},
			{"title":"无分类条目","done":false}
		]},
		{"version":"v0.13.0","items":[
			{"title":"历史条目","category":"changed","done":false}
		]}
	]}`
	fake := &fakeLLM{configured: true, reply: reply}
	mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
	seedRepoScope(t, mux)
	for _, v := range []string{"v0.13.0", "v0.14.0", "v0.15.0"} {
		seedVersion(t, mux, "qtcloud-devops", "cli", v)
	}
	seedUseCaseKeys(t, mux, "v0.14.0", "auth.login")
	seedPlan(t, mux, "v0.14.0", "旧条目")
	seedPlan(t, mux, "v0.15.0", "保留条目")

	// 记录已有 plan 的 id / created_at，用于验证整体替换时保留 plan 本身。
	rec := doRequest(t, mux, http.MethodGet, planPath("qtcloud-devops", "cli", "v0.14.0"), "")
	before := decodePlanResponse(t, rec)

	rec = doImport(t, mux, "/repos/qtcloud-devops/scopes/cli/roadmap", "# ROADMAP\n\n## [v0.14.0]\n\n- [ ] 新功能")
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT roadmap = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	plans := decodePlanList(t, rec)
	if len(plans) != 2 {
		t.Fatalf("更新后的 plan 数量 = %d, 期望 2（仅 Markdown 中出现的版本）", len(plans))
	}
	if plans[0].Version != "v0.13.0" || plans[1].Version != "v0.14.0" {
		t.Errorf("响应应按语义化版本升序：[%s, %s]", plans[0].Version, plans[1].Version)
	}
	created := plans[0]
	if created.ID == "" || created.Prerelease || len(created.Items) != 1 ||
		created.Items[0].Title != "历史条目" || created.Items[0].Category != "changed" ||
		created.Progress != (Progress{Done: 0, Total: 1}) {
		t.Errorf("新建 plan = %+v", created)
	}
	updated := plans[1]
	if updated.ID != before.ID || !updated.CreatedAt.Equal(before.CreatedAt) {
		t.Errorf("整体替换应保留 plan id / created_at：before=%+v after=%+v", before, updated)
	}
	if len(updated.Items) != 3 || updated.Progress != (Progress{Done: 1, Total: 3}) {
		t.Fatalf("替换后 items = %+v, progress = %+v", updated.Items, updated.Progress)
	}
	first := updated.Items[0]
	if first.Title != "新功能" || first.Category != "added" || first.Done ||
		len(first.UseCaseKeys) != 1 || first.UseCaseKeys[0] != "auth.login" || first.ID == "" {
		t.Errorf("第 1 条 = %+v", first)
	}
	second := updated.Items[1]
	if second.Title != "修复" || second.Category != "fixed" || !second.Done {
		t.Errorf("第 2 条（大小写归一化）= %+v", second)
	}
	third := updated.Items[2]
	if third.Title != "无分类条目" || third.Category != "" || third.Done {
		t.Errorf("第 3 条（省略 category）= %+v", third)
	}

	// 未出现在 Markdown 中的版本保持不变。
	rec = doRequest(t, mux, http.MethodGet, planPath("qtcloud-devops", "cli", "v0.15.0"), "")
	kept := decodePlanResponse(t, rec)
	if len(kept.Items) != 1 || kept.Items[0].Title != "保留条目" {
		t.Errorf("未涉及的版本应保持不变：%+v", kept)
	}

	if fake.calls != 1 {
		t.Fatalf("LLM 调用次数 = %d, 期望 1", fake.calls)
	}
	if !fake.lastOpts.JSON || fake.lastOpts.MaxTokens != 4096 {
		t.Errorf("LLM 选项 = %+v, 期望 JSON + 4096", fake.lastOpts)
	}
	if prompt := lastUserPrompt(fake); !strings.Contains(prompt, "ROADMAP") || !strings.Contains(prompt, "# ROADMAP") {
		t.Errorf("提示词应包含文档类型与 Markdown 原文：%s", prompt)
	}
}

func TestTodoImport(t *testing.T) {
	reply := `{"versions":[
		{"version":"v0.14.0-beta.1","items":[
			{"title":"beta 条目","category":"added","done":false}
		]},
		{"version":"0.14.0-alpha.5","items":[
			{"title":"alpha 条目","category":"fixed","done":true}
		]}
	]}`
	fake := &fakeLLM{configured: true, reply: reply}
	mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
	seedRepoScope(t, mux)
	for _, v := range []string{"v0.14.0", "v0.14.0-alpha.5", "v0.14.0-beta.1", "v0.14.0-rc.1", "v0.15.0"} {
		seedVersion(t, mux, "qtcloud-devops", "cli", v)
	}
	seedPlan(t, mux, "v0.14.0", "stable keep")

	rec := doImport(t, mux, "/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/todo", "# TODO\n\n## [v0.14.0-beta.1]\n\n- [ ] beta 条目")
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT todo = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	plans := decodePlanList(t, rec)
	if len(plans) != 2 {
		t.Fatalf("plan 数量 = %d, 期望 2", len(plans))
	}
	if plans[0].Version != "v0.14.0-alpha.5" || !plans[0].Prerelease ||
		plans[0].Progress != (Progress{Done: 1, Total: 1}) {
		t.Errorf("alpha 版本 = %+v", plans[0])
	}
	if plans[1].Version != "v0.14.0-beta.1" || !plans[1].Prerelease ||
		plans[1].Progress != (Progress{Done: 0, Total: 1}) {
		t.Errorf("beta 版本 = %+v", plans[1])
	}

	// 基准正式版自己的 plan 不受影响。
	rec = doRequest(t, mux, http.MethodGet, planPath("qtcloud-devops", "cli", "v0.14.0"), "")
	stable := decodePlanResponse(t, rec)
	if len(stable.Items) != 1 || stable.Items[0].Title != "stable keep" {
		t.Errorf("正式版 plan 不应被 TODO 导入改动：%+v", stable)
	}

	// 预发布版本作为基准：400，且不调用 LLM。
	calls := fake.calls
	rec = doImport(t, mux, "/repos/qtcloud-devops/scopes/cli/versions/v0.14.0-rc.1/todo", "# TODO")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("预发布版本 PUT todo = %d, 期望 400", rec.Code)
	}
	if code, msg := decodeError(t, rec); code != "invalid_request" || !strings.Contains(msg, "正式版本") {
		t.Errorf("错误 = %q %q", code, msg)
	}
	if fake.calls != calls {
		t.Errorf("参数错误不应调用 LLM")
	}
}

func TestImportRejectsBadVersionsAndWritesNothing(t *testing.T) {
	t.Run("ROADMAP 未知/预发布版本 400 并列出问题版本", func(t *testing.T) {
		fake := &fakeLLM{configured: true, reply: `{"versions":[
			{"version":"v0.14.0-rc.1","items":[{"title":"x","done":false}]},
			{"version":"v9.9.9","items":[{"title":"y","done":false}]}
		]}`}
		mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
		seedRepoScope(t, mux)
		seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
		seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0-rc.1")
		seedPlan(t, mux, "v0.14.0", "keep")

		rec := doImport(t, mux, "/repos/qtcloud-devops/scopes/cli/roadmap", "# ROADMAP")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("PUT roadmap = %d, 期望 400（body: %s）", rec.Code, rec.Body.String())
		}
		code, msg := decodeError(t, rec)
		if code != "invalid_request" || !strings.Contains(msg, "v0.14.0-rc.1") ||
			!strings.Contains(msg, "v9.9.9") || !strings.Contains(msg, "ROADMAP") {
			t.Errorf("错误 = %q %q", code, msg)
		}
		// 校验失败不写入。
		rec = doRequest(t, mux, http.MethodGet, planPath("qtcloud-devops", "cli", "v0.14.0"), "")
		if got := decodePlanResponse(t, rec); len(got.Items) != 1 || got.Items[0].Title != "keep" {
			t.Errorf("校验失败不应改动已有 plan：%+v", got)
		}
	})

	t.Run("TODO 不属于该正式版的版本 400", func(t *testing.T) {
		fake := &fakeLLM{configured: true, reply: `{"versions":[
			{"version":"v0.13.0","items":[{"title":"x","done":false}]}
		]}`}
		mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
		seedRepoScope(t, mux)
		seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
		seedVersion(t, mux, "qtcloud-devops", "cli", "v0.13.0")
		rec := doImport(t, mux, "/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/todo", "# TODO")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("PUT todo = %d, 期望 400（body: %s）", rec.Code, rec.Body.String())
		}
		code, msg := decodeError(t, rec)
		if code != "invalid_request" || !strings.Contains(msg, "v0.13.0") || !strings.Contains(msg, "v0.14.0") {
			t.Errorf("错误 = %q %q", code, msg)
		}
	})
}

func TestImportValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		reply  string
		status int
		code   string
		substr string
	}{
		{"空版本列表", `{"versions":[]}`, http.StatusBadRequest, "invalid_request", "未解析出任何版本"},
		{"version 为空", `{"versions":[{"version":"","items":[]}]}`, http.StatusBadRequest, "invalid_request", "version 为空"},
		{"version 重复", `{"versions":[
			{"version":"v0.14.0","items":[{"title":"a","done":false}]},
			{"version":"0.14.0","items":[{"title":"b","done":false}]}
		]}`, http.StatusBadRequest, "invalid_request", "重复"},
		{"版本无条目", `{"versions":[{"version":"v0.14.0","items":[]}]}`, http.StatusBadRequest, "invalid_request", "未解析出任何条目"},
		{"title 为空", `{"versions":[{"version":"v0.14.0","items":[{"title":"  ","done":false}]}]}`, http.StatusBadRequest, "invalid_request", "第 1 个条目: title 不能为空"},
		{"category 非法", `{"versions":[{"version":"v0.14.0","items":[{"title":"a","category":"bogus","done":false}]}]}`, http.StatusBadRequest, "invalid_request", "category 非法"},
		{"未知 use_case_keys", `{"versions":[{"version":"v0.14.0","items":[{"title":"a","done":false,"use_case_keys":["auth.login"]}]}]}`, http.StatusBadRequest, "invalid_request", "未知能力"},
		{"非法 JSON", `not-json`, http.StatusBadGateway, "llm_error", "不是合法 JSON"},
		{"缺少 versions", `{}`, http.StatusBadGateway, "llm_error", "缺少 versions 字段"},
		{"缺少 version", `{"versions":[{"items":[]}]}`, http.StatusBadGateway, "llm_error", "缺少 version 字段"},
		{"缺少 items", `{"versions":[{"version":"v0.14.0"}]}`, http.StatusBadGateway, "llm_error", "缺少 items 字段"},
		{"缺少 title", `{"versions":[{"version":"v0.14.0","items":[{"done":false}]}]}`, http.StatusBadGateway, "llm_error", "缺少 title 字段"},
		{"缺少 done", `{"versions":[{"version":"v0.14.0","items":[{"title":"a"}]}]}`, http.StatusBadGateway, "llm_error", "缺少 done 字段"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeLLM{configured: true, reply: tc.reply}
			mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
			seedRepoScope(t, mux)
			seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
			seedPlan(t, mux, "v0.14.0", "keep")
			rec := doImport(t, mux, "/repos/qtcloud-devops/scopes/cli/roadmap", "# ROADMAP")
			if rec.Code != tc.status {
				t.Fatalf("PUT roadmap = %d, 期望 %d（body: %s）", rec.Code, tc.status, rec.Body.String())
			}
			code, msg := decodeError(t, rec)
			if code != tc.code || !strings.Contains(msg, tc.substr) {
				t.Errorf("错误 = %q %q，期望 code=%q 且包含 %q", code, msg, tc.code, tc.substr)
			}
			rec = doRequest(t, mux, http.MethodGet, planPath("qtcloud-devops", "cli", "v0.14.0"), "")
			if got := decodePlanResponse(t, rec); len(got.Items) != 1 || got.Items[0].Title != "keep" {
				t.Errorf("校验失败不应写入：%+v", got)
			}
		})
	}
}

func TestImportEmptyMarkdownAndLLMUnavailable(t *testing.T) {
	t.Run("空 markdown 400", func(t *testing.T) {
		fake := &fakeLLM{configured: true, reply: `{}`}
		mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
		seedRepoScope(t, mux)
		rec := doImport(t, mux, "/repos/qtcloud-devops/scopes/cli/roadmap", "   ")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("PUT roadmap = %d, 期望 400（body: %s）", rec.Code, rec.Body.String())
		}
		if code, msg := decodeError(t, rec); code != "invalid_request" || !strings.Contains(msg, "markdown") {
			t.Errorf("错误 = %q %q", code, msg)
		}
		if fake.calls != 0 {
			t.Errorf("空 markdown 不应调用 LLM")
		}
	})

	t.Run("LLM 未配置 503", func(t *testing.T) {
		fake := &fakeLLM{}
		mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
		seedRepoScope(t, mux)
		seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
		rec := doImport(t, mux, "/repos/qtcloud-devops/scopes/cli/roadmap", "# ROADMAP")
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("PUT roadmap = %d, 期望 503（body: %s）", rec.Code, rec.Body.String())
		}
		if code, _ := decodeError(t, rec); code != "llm_unavailable" {
			t.Errorf("错误码 = %q, 期望 llm_unavailable", code)
		}
		if fake.calls != 0 {
			t.Errorf("未配置不应调用 LLM")
		}
	})

	t.Run("LLM 调用失败 502", func(t *testing.T) {
		fake := &fakeLLM{configured: true, err: errors.New("boom")}
		mux, _ := newTestMuxWithOptions(t, Options{LLM: fake})
		seedRepoScope(t, mux)
		seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
		rec := doImport(t, mux, "/repos/qtcloud-devops/scopes/cli/roadmap", "# ROADMAP")
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("PUT roadmap = %d, 期望 502（body: %s）", rec.Code, rec.Body.String())
		}
		code, msg := decodeError(t, rec)
		if code != "llm_error" || !strings.Contains(msg, "boom") {
			t.Errorf("错误 = %q %q", code, msg)
		}
	})
}

func TestImportRequiresAuthAndSetsReportedBy(t *testing.T) {
	reply := `{"versions":[{"version":"v0.14.0","items":[{"title":"条目","category":"added","done":false}]}]}`
	fake := &fakeLLM{configured: true, reply: reply}
	verifier := &fakeVerifier{identity: auth.Identity{Subject: "u1", PreferredUsername: "alice"}}
	mux, svc := newTestMuxWithOptions(t, Options{LLM: fake, Verifier: verifier})
	seedRepoScope(t, mux)
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0")
	seedVersion(t, mux, "qtcloud-devops", "cli", "v0.14.0-beta.1")

	t0 := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return t0 }

	// 无令牌：401，不调用 LLM、不写入。
	rec := doImport(t, mux, "/repos/qtcloud-devops/scopes/cli/roadmap", "# ROADMAP")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("无令牌 PUT roadmap = %d, 期望 401（body: %s）", rec.Code, rec.Body.String())
	}
	if code, _ := decodeError(t, rec); code != "unauthorized" {
		t.Errorf("错误码 = %q, 期望 unauthorized", code)
	}
	rec = doImport(t, mux, "/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/todo", "# TODO")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("无令牌 PUT todo = %d, 期望 401", rec.Code)
	}
	if verifier.calls != 0 || fake.calls != 0 {
		t.Errorf("无令牌不应校验/调用 LLM：verifier=%d llm=%d", verifier.calls, fake.calls)
	}
	rec = doRequest(t, mux, http.MethodGet, planPath("qtcloud-devops", "cli", "v0.14.0"), "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("未授权请求不应创建 plan，GET = %d", rec.Code)
	}

	// 有效令牌：创建 plan，reported_by 由令牌身份推导。
	func() {
		req := httptest.NewRequest(http.MethodPut, "/repos/qtcloud-devops/scopes/cli/roadmap",
			strings.NewReader(`{"markdown":"# ROADMAP"}`))
		req.Header.Set("Authorization", "Bearer good-token")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("带令牌 PUT roadmap = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
		}
		plans := decodePlanList(t, rec)
		if len(plans) != 1 || plans[0].ReportedBy != "alice" || plans[0].Progress.Total != 1 {
			t.Errorf("创建结果 = %+v", plans)
		}
	}()

	// 再次导入同一版本：保留 plan id / created_at，刷新 updated_at 与 reported_by。
	t1 := t0.Add(5 * time.Minute)
	svc.now = func() time.Time { return t1 }
	req := httptest.NewRequest(http.MethodPut, "/repos/qtcloud-devops/scopes/cli/roadmap",
		strings.NewReader(`{"markdown":"# ROADMAP"}`))
	req.Header.Set("Authorization", "Bearer good-token")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("再次 PUT roadmap = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	plans := decodePlanList(t, rec)
	if len(plans) != 1 || plans[0].ReportedBy != "alice" ||
		!plans[0].CreatedAt.Equal(t0) || !plans[0].UpdatedAt.Equal(t1) {
		t.Errorf("再次导入应保留 created_at 并刷新 updated_at：%+v", plans)
	}
	if fake.calls != 2 {
		t.Errorf("LLM 调用次数 = %d, 期望 2", fake.calls)
	}
}
