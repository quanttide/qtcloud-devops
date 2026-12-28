package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestConfigured(t *testing.T) {
	if c := New(Config{}); c.Configured() {
		t.Error("空配置不应视为已配置")
	}
	if c := New(Config{BaseURL: "https://api.deepseek.com", APIKey: "k", Model: "deepseek-v4-flash"}); !c.Configured() {
		t.Error("齐全配置应视为已配置")
	}
	var c *Client
	if c.Configured() {
		t.Error("nil 客户端不应视为已配置")
	}
}

func TestCompleteSuccess(t *testing.T) {
	var gotPath, gotAuth, gotContentType string
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &gotBody); err != nil {
			t.Errorf("请求体不是合法 JSON: %v", err)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hello markdown"}}]}`))
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL + "/", APIKey: "sk-test", Model: "deepseek-v4-flash", Timeout: 2 * time.Second})
	content, err := c.Complete(context.Background(), []Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "usr"},
	}, Options{MaxTokens: 4096})
	if err != nil {
		t.Fatalf("Complete 失败: %v", err)
	}
	if content != "hello markdown" {
		t.Errorf("content = %q", content)
	}
	if gotPath != "/chat/completions" {
		t.Errorf("path = %q, 期望 /chat/completions", gotPath)
	}
	if gotAuth != "Bearer sk-test" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if !strings.HasPrefix(gotContentType, "application/json") {
		t.Errorf("Content-Type = %q", gotContentType)
	}
	if gotBody.Model != "deepseek-v4-flash" || len(gotBody.Messages) != 2 || gotBody.MaxTokens != 4096 {
		t.Errorf("请求体 = %+v", gotBody)
	}
	if gotBody.ResponseFormat != nil {
		t.Errorf("非 JSON 模式不应带 response_format: %+v", gotBody.ResponseFormat)
	}
}

func TestCompleteJSONMode(t *testing.T) {
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"versions\":[]}"}}]}`))
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, APIKey: "k", Model: "m", Timeout: 2 * time.Second})
	content, err := c.Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, Options{JSON: true})
	if err != nil {
		t.Fatalf("Complete 失败: %v", err)
	}
	if content != `{"versions":[]}` {
		t.Errorf("content = %q", content)
	}
	if gotBody.ResponseFormat == nil || gotBody.ResponseFormat.Type != "json_object" {
		t.Errorf("JSON 模式 response_format = %+v", gotBody.ResponseFormat)
	}
}

func TestCompleteErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		substr string
	}{
		{"非 2xx", http.StatusInternalServerError, `{"error":{"message":"boom"}}`, "500"},
		{"非法 JSON", http.StatusOK, `not-json`, "解析 DeepSeek 响应失败"},
		{"空 choices", http.StatusOK, `{"choices":[]}`, "空 choices"},
		{"API error 字段", http.StatusOK, `{"error":{"message":"quota exceeded"}}`, "quota exceeded"},
		{"空内容", http.StatusOK, `{"choices":[{"message":{"content":"   "}}]}`, "空内容"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := New(Config{BaseURL: srv.URL, APIKey: "k", Model: "m", Timeout: 2 * time.Second})
			if _, err := c.Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, Options{}); err == nil {
				t.Fatal("期望返回错误")
			} else if !strings.Contains(err.Error(), tc.substr) {
				t.Errorf("错误信息 %q 应包含 %q", err.Error(), tc.substr)
			}
		})
	}
}

func TestCompleteTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"late"}}]}`))
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, APIKey: "k", Model: "m", Timeout: 20 * time.Millisecond})
	start := time.Now()
	_, err := c.Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, Options{})
	if err == nil {
		t.Fatal("超时应返回错误")
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("超时返回过慢: %v", time.Since(start))
	}
}

func TestCompleteUnconfigured(t *testing.T) {
	c := New(Config{})
	if _, err := c.Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, Options{}); err == nil {
		t.Fatal("未配置应返回错误")
	}
}
