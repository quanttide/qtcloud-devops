// Package handler 装配 provider 的 HTTP 应用：core server 骨架、CORS、
// 健康检查与各资源路由。
package handler

import (
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/httpx"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/server"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/artifact"
	"github.com/quanttide/qtcloud-devops/provider/internal/auth"
	"github.com/quanttide/qtcloud-devops/provider/internal/config"
	"github.com/quanttide/qtcloud-devops/provider/internal/contract"
	"github.com/quanttide/qtcloud-devops/provider/internal/dependency"
	"github.com/quanttide/qtcloud-devops/provider/internal/deployment"
	"github.com/quanttide/qtcloud-devops/provider/internal/plan"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/release"
	"github.com/quanttide/qtcloud-devops/provider/internal/revision"
	"github.com/quanttide/qtcloud-devops/provider/internal/usecase"
	"github.com/quanttide/qtcloud-devops/provider/internal/version"
)

// NewApp 按 quanttide-core 的 provider 规范骨架装配应用：
// server.App + CORS 中间件 + GET /healthz + registry / release / plan / revision / artifact / usecase / deployment / dependency / contract 路由。
func NewApp(cfg *config.Config, st storage.Storage) *server.App {
	app := server.New()
	app.Use(httpx.CORS{AllowedOrigins: cfg.AllowedOrigins}.Middleware)
	if cfg.AuthEnabled {
		verifier := auth.NewUserInfoVerifier(cfg.AuthIssuer, cfg.AuthTimeout, cfg.AuthCacheTTL)
		app.Use(auth.RequireWriteAuth(verifier))
	}
	app.Healthz(func() map[string]any {
		return map[string]any{
			"status":  "ok",
			"version": version.Version,
		}
	})
	registry.NewService(st).Register(app.Mux)
	release.NewService(st).Register(app.Mux)
	plan.NewService(st).Register(app.Mux)
	revision.NewService(st).Register(app.Mux)
	artifact.NewService(st).Register(app.Mux)
	usecase.NewService(st).Register(app.Mux)
	deployment.NewService(st).Register(app.Mux)
	dependency.NewService(st).Register(app.Mux)
	contract.NewService(st, cfg.ContractKey).Register(app.Mux)
	return app
}
