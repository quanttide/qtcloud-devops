package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type routeDescriptor struct {
	Name        string   `json:"name"`
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	GatewayPath string   `json:"gateway_path"`
	Query       []string `json:"query"`
}

func getRouteDescriptors(t *testing.T, h http.Handler) []routeDescriptor {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/routes", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /routes = %d, 期望 200（body: %s）", rec.Code, rec.Body.String())
	}
	var out []routeDescriptor
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("GET /routes 响应不是合法 JSON: %v", err)
	}
	return out
}

func TestRoutesEndpointExportsCatalog(t *testing.T) {
	h := newTestApp(t)
	descs := getRouteDescriptors(t, h)
	if len(descs) == 0 {
		t.Fatal("路由目录为空")
	}

	names := make(map[string]bool, len(descs))
	patterns := make(map[string]bool, len(descs))
	byPath := make(map[string]routeDescriptor, len(descs))
	for _, d := range descs {
		if d.Name == "" || d.Method == "" || d.Path == "" {
			t.Errorf("路由项不完整: %+v", d)
		}
		if d.GatewayPath != "/qtcloud-devops"+d.Path {
			t.Errorf("gateway_path = %q, 期望 /qtcloud-devops + %q", d.GatewayPath, d.Path)
		}
		if names[d.Name] {
			t.Errorf("ApiName 重复: %s", d.Name)
		}
		names[d.Name] = true
		pattern := d.Method + " " + d.Path
		if patterns[pattern] {
			t.Errorf("路由重复: %s", pattern)
		}
		patterns[pattern] = true
		byPath[d.Method+" "+d.Path] = d
	}

	// 目录自身与关键路由都在。
	for _, want := range []string{
		"GET /routes",
		"GET /healthz",
		"GET /contract",
		"GET /repos",
		"PATCH /repos/{repo}",
		"DELETE /repos/{repo}",
		"DELETE /repos/{repo}/scopes/{scope}",
		"DELETE /repos/{repo}/scopes/{scope}/versions/{version}",
		"GET /releases",
		"GET /repos/{repo}/scopes/{scope}/roadmap",
		"PUT /repos/{repo}/scopes/{scope}/roadmap",
		"GET /repos/{repo}/scopes/{scope}/versions/{version}/todo",
		"PUT /repos/{repo}/scopes/{scope}/versions/{version}/todo",
	} {
		if _, ok := byPath[want]; !ok {
			t.Errorf("路由目录缺少 %s", want)
		}
	}
	if d := byPath["GET /routes"]; d.Name != "qtcloud-devops-routes" || d.GatewayPath != "/qtcloud-devops/routes" {
		t.Errorf("GET /routes 目录项 = %+v", d)
	}

	// 查询参数透传：GET /releases 声明 repo / scope / status。
	rel := byPath["GET /releases"]
	wantQuery := []string{"repo", "scope", "status"}
	if !slices.Equal(rel.Query, wantQuery) {
		t.Errorf("GET /releases query = %v, 期望 %v", rel.Query, wantQuery)
	}
	// GET .../versions 声明 lifecycle 过滤。
	var versionsQuery []string
	for _, d := range descs {
		if d.Method == "GET" && d.Path == "/repos/{repo}/scopes/{scope}/versions" {
			versionsQuery = d.Query
		}
	}
	if !slices.Equal(versionsQuery, []string{"lifecycle"}) {
		t.Errorf("GET versions query = %v, 期望 [lifecycle]", versionsQuery)
	}
}

func TestRoutesEndpointIsPublicWhenAuthEnabled(t *testing.T) {
	h := newAuthTestApp(t, func(w http.ResponseWriter, _ string) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	rec := doAuthRequest(h, http.MethodGet, "/routes", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("无令牌 GET /routes = %d, 期望 200（读端点公开）", rec.Code)
	}
}

func TestRouteCatalogMatchesTerraformOutputs(t *testing.T) {
	h := newTestApp(t)
	descs := getRouteDescriptors(t, h)

	got := make([]string, 0, len(descs))
	for _, d := range descs {
		got = append(got, d.Method+" "+d.GatewayPath)
	}
	slices.Sort(got)

	raw, err := os.ReadFile("../../../../manifests/terraform/outputs.tf")
	if err != nil {
		t.Fatalf("读取 outputs.tf 失败: %v", err)
	}
	re := regexp.MustCompile(`"(?:GET|POST|PUT|PATCH|DELETE) /qtcloud-devops/[^"]+"`)
	matches := re.FindAllString(string(raw), -1)
	want := make([]string, 0, len(matches))
	for _, m := range matches {
		want = append(want, strings.Trim(m, `"`))
	}
	slices.Sort(want)

	if !slices.Equal(got, want) {
		missing := slices.DeleteFunc(slices.Clone(want), func(s string) bool { return slices.Contains(got, s) })
		extra := slices.DeleteFunc(slices.Clone(got), func(s string) bool { return slices.Contains(want, s) })
		t.Errorf("outputs.tf 的 apigateway_apis 与 GET /routes 不一致（请按 GET /routes 更新）：\n  outputs.tf 缺少（目录有、清单无）: %v\n  outputs.tf 多出（清单有、目录无）: %v", extra, missing)
	}
}

func TestDeployScriptUsesRoutesCatalog(t *testing.T) {
	raw, err := os.ReadFile("../../../../scripts/api-gateway/deploy.sh")
	if err != nil {
		t.Fatalf("读取 deploy.sh 失败: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "/routes") {
		t.Error("deploy.sh 应从 provider GET /routes 读取路由目录")
	}
	if strings.Contains(text, "qtcloud-devops-repos|") {
		t.Error("deploy.sh 不应再硬编码路由清单（应从 GET /routes 生成）")
	}
}
