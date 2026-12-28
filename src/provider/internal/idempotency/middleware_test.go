package idempotency

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"
)

func newTestMiddleware(t *testing.T, ttl time.Duration, now func() time.Time) *Middleware {
	t.Helper()
	st, err := storage.New(storage.Config{Driver: "file", Path: t.TempDir()})
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	m := New(st, ttl)
	if now != nil {
		m.now = now
	}
	return m
}

// countingHandler 记录调用次数并回显请求体，用于验证处理函数是否被重复执行。
func countingHandler(calls *int, status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		(*calls)++
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		if status == http.StatusNoContent || status == http.StatusNotModified {
			return
		}
		_, _ = w.Write([]byte(`{"echo":` + quoteJSON(string(body)) + `}`))
	})
}

func quoteJSON(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

func doRequest(h http.Handler, method, path, body, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		req.Header.Set(Header, key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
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

func TestReplaySameKeyAndBody(t *testing.T) {
	m := newTestMiddleware(t, time.Hour, nil)
	var calls int
	h := m.Wrap(countingHandler(&calls, http.StatusCreated))

	first := doRequest(h, http.MethodPost, "/repos/r/scopes/s/versions/v1/plan/items", `{"title":"a"}`, "k1")
	second := doRequest(h, http.MethodPost, "/repos/r/scopes/s/versions/v1/plan/items", `{"title":"a"}`, "k1")

	if calls != 1 {
		t.Fatalf("处理函数调用次数 = %d, 期望 1（同键同请求应重放）", calls)
	}
	if first.Code != http.StatusCreated || second.Code != http.StatusCreated {
		t.Fatalf("状态码 = %d / %d, 期望 201 / 201", first.Code, second.Code)
	}
	if first.Body.String() != second.Body.String() {
		t.Errorf("重放响应体不一致：%q vs %q", first.Body.String(), second.Body.String())
	}
	if got := first.Header().Get(ReplayHeader); got != "" {
		t.Errorf("首次响应不应带 %s，得到 %q", ReplayHeader, got)
	}
	if got := second.Header().Get(ReplayHeader); got != "true" {
		t.Errorf("重放响应 %s = %q, 期望 true", ReplayHeader, got)
	}
	if got := second.Header().Get("Content-Type"); !strings.Contains(got, "application/json") {
		t.Errorf("重放响应 Content-Type = %q, 应保留原值", got)
	}
}

func TestDifferentBodySameKeyConflict(t *testing.T) {
	m := newTestMiddleware(t, time.Hour, nil)
	var calls int
	h := m.Wrap(countingHandler(&calls, http.StatusCreated))

	doRequest(h, http.MethodPost, "/plan/items", `{"title":"a"}`, "k2")
	rec := doRequest(h, http.MethodPost, "/plan/items", `{"title":"b"}`, "k2")

	if calls != 1 {
		t.Fatalf("处理函数调用次数 = %d, 期望 1", calls)
	}
	if rec.Code != http.StatusConflict {
		t.Fatalf("同键不同请求状态码 = %d, 期望 409（body: %s）", rec.Code, rec.Body.String())
	}
	code, message := decodeError(t, rec)
	if code != "conflict" || !strings.Contains(message, "幂等键已用于其他请求") {
		t.Errorf("错误体 = %s / %s", code, message)
	}
}

func TestDifferentPathSameKeyConflict(t *testing.T) {
	m := newTestMiddleware(t, time.Hour, nil)
	var calls int
	h := m.Wrap(countingHandler(&calls, http.StatusCreated))

	doRequest(h, http.MethodPost, "/path/a", `{}`, "k3")
	rec := doRequest(h, http.MethodPost, "/path/b", `{}`, "k3")

	if calls != 1 {
		t.Fatalf("处理函数调用次数 = %d, 期望 1", calls)
	}
	if rec.Code != http.StatusConflict {
		t.Fatalf("同键不同路径状态码 = %d, 期望 409", rec.Code)
	}
}

func TestDifferentMethodSameKeyConflict(t *testing.T) {
	m := newTestMiddleware(t, time.Hour, nil)
	var calls int
	h := m.Wrap(countingHandler(&calls, http.StatusOK))

	doRequest(h, http.MethodPost, "/path/a", `{}`, "k4")
	rec := doRequest(h, http.MethodPatch, "/path/a", `{}`, "k4")

	if calls != 1 {
		t.Fatalf("处理函数调用次数 = %d, 期望 1", calls)
	}
	if rec.Code != http.StatusConflict {
		t.Fatalf("同键不同方法状态码 = %d, 期望 409", rec.Code)
	}
}

func TestPendingRecordConflict(t *testing.T) {
	m := newTestMiddleware(t, time.Hour, nil)
	var calls int
	h := m.Wrap(countingHandler(&calls, http.StatusCreated))

	now := m.now()
	body := `{"title":"a"}`
	pending := Record{
		Key:         "k5",
		Method:      http.MethodPost,
		Path:        "/plan/items",
		RequestHash: requestHash(http.MethodPost, "/plan/items", []byte(body)),
		State:       StatePending,
		CreatedAt:   now,
		UpdatedAt:   now,
		ExpiresAt:   now.Add(time.Hour),
	}
	if err := m.records.Put(keyID("k5"), &pending); err != nil {
		t.Fatalf("预置 pending 记录失败: %v", err)
	}

	rec := doRequest(h, http.MethodPost, "/plan/items", body, "k5")
	if calls != 0 {
		t.Fatalf("处理中记录不应再次执行处理函数，calls = %d", calls)
	}
	if rec.Code != http.StatusConflict {
		t.Fatalf("处理中状态码 = %d, 期望 409", rec.Code)
	}
	_, message := decodeError(t, rec)
	if !strings.Contains(message, "正在处理中") {
		t.Errorf("错误文案 = %q, 应提示正在处理中", message)
	}
}

func TestExpiredKeyReexecutes(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m := newTestMiddleware(t, time.Minute, func() time.Time { return clock })
	var calls int
	h := m.Wrap(countingHandler(&calls, http.StatusCreated))

	doRequest(h, http.MethodPost, "/plan/items", `{"title":"a"}`, "k6")
	clock = clock.Add(2 * time.Minute)
	rec := doRequest(h, http.MethodPost, "/plan/items", `{"title":"a"}`, "k6")

	if calls != 2 {
		t.Fatalf("过期后应重新执行处理函数，calls = %d, 期望 2", calls)
	}
	if rec.Code != http.StatusCreated {
		t.Fatalf("状态码 = %d, 期望 201", rec.Code)
	}
	if got := rec.Header().Get(ReplayHeader); got != "" {
		t.Errorf("过期记录不应重放，得到 %s=%q", ReplayHeader, got)
	}
}

func TestServerErrorNotCached(t *testing.T) {
	m := newTestMiddleware(t, time.Hour, nil)
	var calls int
	h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))

	first := doRequest(h, http.MethodPost, "/plan/items", `{}`, "k7")
	second := doRequest(h, http.MethodPost, "/plan/items", `{}`, "k7")

	if calls != 2 {
		t.Fatalf("5xx 不应缓存，calls = %d, 期望 2", calls)
	}
	if first.Code != http.StatusInternalServerError || second.Code != http.StatusCreated {
		t.Fatalf("状态码 = %d / %d, 期望 500 / 201", first.Code, second.Code)
	}
	if got := second.Header().Get(ReplayHeader); got != "" {
		t.Errorf("重试成功的响应不应标记重放，得到 %q", got)
	}
}

func TestNoHeaderPassesThrough(t *testing.T) {
	m := newTestMiddleware(t, time.Hour, nil)
	var calls int
	h := m.Wrap(countingHandler(&calls, http.StatusCreated))

	doRequest(h, http.MethodPost, "/plan/items", `{"title":"a"}`, "")
	doRequest(h, http.MethodPost, "/plan/items", `{"title":"a"}`, "")

	if calls != 2 {
		t.Fatalf("未带幂等键应每次执行，calls = %d, 期望 2", calls)
	}
}

func TestBlankKeyTreatedAsAbsent(t *testing.T) {
	m := newTestMiddleware(t, time.Hour, nil)
	var calls int
	h := m.Wrap(countingHandler(&calls, http.StatusCreated))

	doRequest(h, http.MethodPost, "/plan/items", `{"title":"a"}`, "   ")
	doRequest(h, http.MethodPost, "/plan/items", `{"title":"a"}`, "   ")

	if calls != 2 {
		t.Fatalf("空白幂等键应按未提供处理，calls = %d, 期望 2", calls)
	}
}

func TestSafeMethodIgnored(t *testing.T) {
	m := newTestMiddleware(t, time.Hour, nil)
	var calls int
	h := m.Wrap(countingHandler(&calls, http.StatusOK))

	doRequest(h, http.MethodGet, "/plan", "", "k8")
	doRequest(h, http.MethodGet, "/plan", "", "k8")

	if calls != 2 {
		t.Fatalf("读方法不应参与幂等，calls = %d, 期望 2", calls)
	}
}

func TestKeyTooLong(t *testing.T) {
	m := newTestMiddleware(t, time.Hour, nil)
	var calls int
	h := m.Wrap(countingHandler(&calls, http.StatusCreated))

	rec := doRequest(h, http.MethodPost, "/plan/items", `{}`, strings.Repeat("x", maxKeyLen+1))

	if calls != 0 {
		t.Fatalf("超长幂等键不应进入处理函数，calls = %d", calls)
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("状态码 = %d, 期望 400", rec.Code)
	}
	code, _ := decodeError(t, rec)
	if code != "invalid_request" {
		t.Errorf("错误码 = %q, 期望 invalid_request", code)
	}
}

func TestNoContentReplay(t *testing.T) {
	m := newTestMiddleware(t, time.Hour, nil)
	var calls int
	h := m.Wrap(countingHandler(&calls, http.StatusNoContent))

	first := doRequest(h, http.MethodDelete, "/plan/items/1", "", "k9")
	second := doRequest(h, http.MethodDelete, "/plan/items/1", "", "k9")

	if calls != 1 {
		t.Fatalf("处理函数调用次数 = %d, 期望 1", calls)
	}
	if first.Code != http.StatusNoContent || second.Code != http.StatusNoContent {
		t.Fatalf("状态码 = %d / %d, 期望 204 / 204", first.Code, second.Code)
	}
	if second.Body.Len() != 0 {
		t.Errorf("204 重放不应带响应体，得到 %q", second.Body.String())
	}
	if got := second.Header().Get(ReplayHeader); got != "true" {
		t.Errorf("重放响应 %s = %q, 期望 true", ReplayHeader, got)
	}
}

func TestOversizedBodySkipsIdempotency(t *testing.T) {
	m := newTestMiddleware(t, time.Hour, nil)
	var calls int
	sizes := make([]int, 0, 2)
	h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		sizes = append(sizes, len(body))
		w.WriteHeader(http.StatusCreated)
	}))

	body := strings.Repeat("x", maxBodyBytes+64)
	doRequest(h, http.MethodPost, "/plan/items", body, "k10")
	doRequest(h, http.MethodPost, "/plan/items", body, "k10")

	if calls != 2 {
		t.Fatalf("超大请求体应跳过幂等、原样交给下游，calls = %d, 期望 2", calls)
	}
	for i, size := range sizes {
		if size != len(body) {
			t.Errorf("第 %d 次下游读到的请求体长度 = %d, 期望 %d（请求体应原样还原）", i+1, size, len(body))
		}
	}
}

func TestDisabledWhenTTLNonPositive(t *testing.T) {
	m := newTestMiddleware(t, 0, nil)
	var calls int
	h := m.Wrap(countingHandler(&calls, http.StatusCreated))

	doRequest(h, http.MethodPost, "/plan/items", `{}`, "k11")
	doRequest(h, http.MethodPost, "/plan/items", `{}`, "k11")

	if calls != 2 {
		t.Fatalf("ttl<=0 应关闭幂等，calls = %d, 期望 2", calls)
	}
}
