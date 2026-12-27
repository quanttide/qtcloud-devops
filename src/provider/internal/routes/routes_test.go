package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	ok := []Route{
		{Name: "qtcloud-devops-repos", Method: "GET", Path: "/repos"},
		{Name: "qtcloud-devops-repos-post", Method: "POST", Path: "/repos"},
	}
	if err := Validate(ok); err != nil {
		t.Fatalf("合法路由表报错: %v", err)
	}

	if err := Validate([]Route{{Name: "a", Method: "GET", Path: "/x"}, {Name: "a", Method: "POST", Path: "/y"}}); err == nil {
		t.Error("ApiName 重复应报错")
	}
	if err := Validate([]Route{{Name: "a", Method: "GET", Path: "/x"}, {Name: "b", Method: "GET", Path: "/x"}}); err == nil {
		t.Error("方法 + 路径重复应报错")
	}
	if err := Validate([]Route{{Name: "", Method: "GET", Path: "/x"}}); err == nil {
		t.Error("ApiName 为空应报错")
	}
	if err := Validate([]Route{{Name: "a", Method: "GET", Path: "repos"}}); err == nil {
		t.Error("路径不以 / 开头应报错")
	}
}

func TestDescriptors(t *testing.T) {
	rs := []Route{
		{Name: "qtcloud-devops-releases", Method: "GET", Path: "/releases", Query: []string{"repo", "scope", "status"}},
		{Name: "qtcloud-devops-healthz", Method: "GET", Path: "/healthz"},
	}
	out := Descriptors(rs)
	if len(out) != 2 {
		t.Fatalf("描述数量 = %d", len(out))
	}
	if out[0].GatewayPath != "/qtcloud-devops/releases" || out[0].Path != "/releases" {
		t.Errorf("descriptor = %+v", out[0])
	}
	if len(out[0].Query) != 3 || out[0].Query[0] != "repo" {
		t.Errorf("query = %+v", out[0].Query)
	}
	if out[1].GatewayPath != "/qtcloud-devops/healthz" || out[1].Query != nil {
		t.Errorf("descriptor = %+v", out[1])
	}
}

func TestRegister(t *testing.T) {
	mux := http.NewServeMux()
	hit := false
	Register(mux, []Route{
		{Name: "healthz", Method: "GET", Path: "/healthz"}, // Handler 为空：只登记目录
		{Name: "ping", Method: "GET", Path: "/ping", Handler: func(w http.ResponseWriter, _ *http.Request) {
			hit = true
			w.WriteHeader(http.StatusOK)
		}},
	})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if rec.Code != http.StatusOK || !hit {
		t.Fatalf("GET /ping = %d, hit=%v", rec.Code, hit)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("Handler 为空的路由不应被注册，得到 %d", rec.Code)
	}
}

func TestDescriptorsKeepQueryNormalized(t *testing.T) {
	// 空查询参数切片也应序列化为缺失（omitempty）。
	rs := []Route{{Name: "x", Method: "GET", Path: "/x", Query: nil}}
	if strings.Contains(Descriptors(rs)[0].GatewayPath, " ") {
		t.Error("GatewayPath 不应含空格")
	}
}
