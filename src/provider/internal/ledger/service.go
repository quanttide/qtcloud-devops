// Package ledger 提供版本账本聚合视图：一次返回 plan / revision / artifact / use-case / release
// 与发布就绪判定。数据来自各实体已上报记录，聚合不落库。
package ledger

import (
	"errors"
	"net/http"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/httpx"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/artifact"
	"github.com/quanttide/qtcloud-devops/provider/internal/plan"
	"github.com/quanttide/qtcloud-devops/provider/internal/readiness"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/release"
	"github.com/quanttide/qtcloud-devops/provider/internal/revision"
	"github.com/quanttide/qtcloud-devops/provider/internal/routes"
	"github.com/quanttide/qtcloud-devops/provider/internal/usecase"
	"github.com/quanttide/qtcloud-devops/provider/internal/versiontag"
)

// Ledger 是版本账本对外形状：五个实体（可为 null）+ 只读 readiness。
type Ledger struct {
	Repo       string                   `json:"repo"`
	Scope      string                   `json:"scope"`
	Version    string                   `json:"version"`
	Prerelease bool                     `json:"prerelease"`
	Plan       *plan.PlanResponse       `json:"plan"`
	Revision   *revision.Revision       `json:"revision"`
	Artifact   *artifact.Artifact       `json:"artifact"`
	UseCase    *usecase.UseCaseResponse `json:"use_case"`
	Release    *release.Release         `json:"release"`
	Readiness  readiness.Result         `json:"readiness"`
}

// Service 是版本账本聚合视图服务（只读）。
type Service struct {
	registry  *registry.Service
	plans     *plan.Service
	revisions *revision.Service
	artifacts *artifact.Service
	useCases  *usecase.Service
	releases  *release.Service
	readiness *readiness.Service
}

// NewService 构造账本视图服务。
func NewService(st storage.Storage) *Service {
	return &Service{
		registry:  registry.NewService(st),
		plans:     plan.NewService(st),
		revisions: revision.NewService(st),
		artifacts: artifact.NewService(st),
		useCases:  usecase.NewService(st),
		releases:  release.NewService(st),
		readiness: readiness.NewService(st),
	}
}

// Routes 返回账本视图路由表：
//
//	GET /repos/{repo}/scopes/{scope}/versions/{version}/ledger
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-repo-scope-version-ledger", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/ledger", Handler: s.handleGet},
	}
}

// Register 在 mux 上挂载账本视图路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	repoName := r.PathValue("repo")
	scopeName := r.PathValue("scope")
	version := r.PathValue("version")

	repoRec, err := s.registry.FindRepo(repoName)
	if err != nil {
		writeStorageError(w, err, "仓库不存在")
		return
	}
	if _, err := s.registry.FindScope(repoName, scopeName); err != nil {
		writeStorageError(w, err, "scope 不存在")
		return
	}
	if _, err := s.registry.FindVersion(repoName, scopeName, version); err != nil {
		writeStorageError(w, err, "版本不存在")
		return
	}

	led := Ledger{Repo: repoName, Scope: scopeName, Version: version, Prerelease: versiontag.IsPrerelease(version)}

	if p, err := s.plans.Find(repoName, scopeName, version); err == nil {
		resp := p.Response()
		led.Plan = &resp
	} else if !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	if rev, err := s.revisions.Find(repoName, scopeName, version); err == nil {
		if rev.Scopes == nil {
			rev.Scopes = []revision.ScopeRef{}
		}
		led.Revision = rev
	} else if !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	if a, err := s.artifacts.Find(repoName, scopeName, version); err == nil {
		if a.Artifacts == nil {
			a.Artifacts = []artifact.Item{}
		}
		led.Artifact = a
	} else if !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	if uc, err := s.useCases.Find(repoName, scopeName, version); err == nil {
		resp := uc.Response()
		led.UseCase = &resp
	} else if !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	// release 记录的 version 键带 scope 前缀，默认 scope 不带前缀（与仓库 default_scope 对齐）。
	releaseVersion := versiontag.ReleaseVersion(scopeName, version, repoRec.DefaultScope)
	if rel, err := s.releases.FindByRepoVersion(repoName, releaseVersion); err == nil {
		led.Release = rel
	} else if !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}

	res, err := s.readiness.Check(repoName, scopeName, version)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	led.Readiness = res
	httpx.WriteJSON(w, http.StatusOK, led)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	httpx.WriteError(w, httpx.Nested, status, code, message)
}

func writeStorageError(w http.ResponseWriter, err error, notFoundMessage string) {
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", notFoundMessage)
		return
	}
	writeInternalError(w, err)
}

func writeInternalError(w http.ResponseWriter, err error) {
	writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
}
