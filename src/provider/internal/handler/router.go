// Package handler 装配 provider 的 HTTP 应用：core server 骨架、CORS、
// 健康检查与各资源路由。
package handler

import (
	"net/http"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/httpx"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/server"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/artifact"
	"github.com/quanttide/qtcloud-devops/provider/internal/audit"
	"github.com/quanttide/qtcloud-devops/provider/internal/auth"
	"github.com/quanttide/qtcloud-devops/provider/internal/config"
	"github.com/quanttide/qtcloud-devops/provider/internal/contract"
	"github.com/quanttide/qtcloud-devops/provider/internal/dependency"
	"github.com/quanttide/qtcloud-devops/provider/internal/deployment"
	"github.com/quanttide/qtcloud-devops/provider/internal/drift"
	"github.com/quanttide/qtcloud-devops/provider/internal/idempotency"
	"github.com/quanttide/qtcloud-devops/provider/internal/ledger"
	"github.com/quanttide/qtcloud-devops/provider/internal/llm"
	"github.com/quanttide/qtcloud-devops/provider/internal/plan"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/release"
	"github.com/quanttide/qtcloud-devops/provider/internal/revision"
	"github.com/quanttide/qtcloud-devops/provider/internal/routes"
	"github.com/quanttide/qtcloud-devops/provider/internal/usecase"
	"github.com/quanttide/qtcloud-devops/provider/internal/version"
	"github.com/quanttide/qtcloud-devops/provider/internal/view"
)

// routeService 是能挂载自身路由并导出路由表的服务。
type routeService interface {
	server.Registrar
	Routes() []routes.Route
}

// NewApp 按 quanttide-core 的 provider 规范骨架装配应用：
// server.App + CORS 中间件 + GET /healthz + registry / release / plan / revision / artifact / usecase / deployment / dependency / contract 路由
// + 账本（ledger）/ 漂移（drift）/ 审计（audit）/ 云视图（view）路由
// + GET /routes（聚合各服务路由表后的路由目录，供网关脚本与 Terraform 审计清单生成/校验）。
func NewApp(cfg *config.Config, st storage.Storage) *server.App {
	app := server.New()
	app.Use(httpx.CORS{
		AllowedOrigins: cfg.AllowedOrigins,
		AllowHeaders:   []string{"Authorization", "Content-Type", "If-Match", idempotency.Header},
	}.Middleware)
	var verifier auth.Verifier
	if cfg.AuthEnabled {
		verifier = auth.NewUserInfoVerifier(cfg.AuthIssuer, cfg.AuthTimeout, cfg.AuthCacheTTL)
		app.Use(auth.RequireWriteAuth(verifier))
	}
	if cfg.IdempotencyTTL > 0 {
		// 幂等中间件在鉴权内层：重放前也须先通过写鉴权。
		app.Use(idempotency.New(st, cfg.IdempotencyTTL).Wrap)
	}
	app.Healthz(func() map[string]any {
		return map[string]any{
			"status":  "ok",
			"version": version.Version,
		}
	})

	llmClient := llm.New(llm.Config{
		BaseURL: cfg.LLMBaseURL,
		APIKey:  cfg.LLMAPIKey,
		Model:   cfg.LLMModel,
		Timeout: cfg.LLMTimeout,
	})

	// 路由表顺序即 GET /routes 与网关审计清单的顺序。
	services := []routeService{
		contract.NewService(st, cfg.ContractKey),
		registry.NewService(st),
		plan.NewService(st, plan.Options{LLM: llmClient, Verifier: verifier}),
		revision.NewService(st),
		artifact.NewService(st),
		usecase.NewService(st),
		deployment.NewService(st),
		dependency.NewService(st),
		release.NewService(st),
		ledger.NewService(st),
		drift.NewService(st, cfg.ContractKey),
		audit.NewService(st),
		view.NewService(st),
	}
	catalog := []routes.Route{
		{Name: "qtcloud-devops-healthz", Method: "GET", Path: "/healthz"}, // 处理函数由 app.Healthz 挂载
	}
	for _, svc := range services {
		app.Mount(svc)
		catalog = append(catalog, svc.Routes()...)
	}

	// /routes：导出聚合后的路由目录（自身也登记进目录）。
	routesHandler := func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, routes.Descriptors(catalog))
	}
	routesRoute := routes.Route{Name: "qtcloud-devops-routes", Method: "GET", Path: "/routes", Handler: routesHandler}
	catalog = append(catalog, routesRoute)
	routes.Register(app.Mux, []routes.Route{routesRoute})
	return app
}
