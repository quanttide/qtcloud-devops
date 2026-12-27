// Package routes 是 provider 路由目录的单一来源。
//
// 各服务用 Routes() 声明自己的路由表（网关 ApiName + 方法 + 路径 + 查询参数 + 处理函数），
// Register 按路由表挂载；handler.NewApp 聚合全部路由表后通过 GET /routes 导出，
// API 网关脚本（scripts/api-gateway/deploy.sh）与 Terraform 审计清单
// （manifests/terraform/outputs.tf）由该目录生成 / 校验，不再多处手工维护。
package routes

import (
	"fmt"
	"net/http"
	"strings"
)

// GatewayPrefix 是 API 网关对外前缀：/qtcloud-devops/* 转发到 provider 根路径（不带 /api 前缀）。
const GatewayPrefix = "/qtcloud-devops"

// Route 是路由目录的一项：网关元数据 + 处理函数。
type Route struct {
	Name    string           `json:"name"`            // 网关 ApiName（如 qtcloud-devops-repos）
	Method  string           `json:"method"`          // HTTP 方法（GET / POST / PUT / PATCH / DELETE）
	Path    string           `json:"path"`            // provider 路径（直挂，不带 /api 前缀）
	Query   []string         `json:"query,omitempty"` // 需网关透传的查询参数
	Handler http.HandlerFunc `json:"-"`               // 为空表示路由由别处挂载（如 /healthz 由 server.App）
}

// Descriptor 是 GET /routes 的对外形状（不含处理函数）。
type Descriptor struct {
	Name        string   `json:"name"`
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	GatewayPath string   `json:"gateway_path"`
	Query       []string `json:"query,omitempty"`
}

// Descriptors 把路由表转为对外描述（保留顺序与查询参数）。
func Descriptors(rs []Route) []Descriptor {
	out := make([]Descriptor, 0, len(rs))
	for _, r := range rs {
		out = append(out, Descriptor{
			Name:        r.Name,
			Method:      r.Method,
			Path:        r.Path,
			GatewayPath: GatewayPrefix + r.Path,
			Query:       r.Query,
		})
	}
	return out
}

// Register 把路由表挂到 mux；Handler 为 nil 的路由只登记目录，不重复注册。
func Register(mux *http.ServeMux, rs []Route) {
	for _, r := range rs {
		if r.Handler != nil {
			mux.HandleFunc(r.Method+" "+r.Path, r.Handler)
		}
	}
}

// Validate 校验路由目录自身：ApiName 与「方法 + 路径」唯一、关键字段非空。
func Validate(rs []Route) error {
	seenName := make(map[string]bool, len(rs))
	seenPattern := make(map[string]bool, len(rs))
	for _, r := range rs {
		if r.Name == "" || r.Method == "" || !strings.HasPrefix(r.Path, "/") {
			return fmt.Errorf("routes: 路由项不完整: %+v", r)
		}
		if seenName[r.Name] {
			return fmt.Errorf("routes: ApiName 重复: %s", r.Name)
		}
		seenName[r.Name] = true
		pattern := r.Method + " " + r.Path
		if seenPattern[pattern] {
			return fmt.Errorf("routes: 路由重复: %s", pattern)
		}
		seenPattern[pattern] = true
	}
	return nil
}
