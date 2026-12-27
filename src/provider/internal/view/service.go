// Package view 提供只读云视图：scope 状态（GET /scopes）与 deploy 就绪度/漂移
// （GET /deployments）。数据来自 provider 已持有的 registry / releases / deployments 记录
// （均由 CLI / CI / agent 上报），不调用 CLI。
package view

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/httpx"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/deployment"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/release"
	"github.com/quanttide/qtcloud-devops/provider/internal/routes"
	"github.com/quanttide/qtcloud-devops/provider/internal/versiontag"
)

// VersionCounts 是 scope 下 registry 版本按 lifecycle 的计数。
type VersionCounts struct {
	Total    int `json:"total"`
	Planned  int `json:"planned"`
	Released int `json:"released"`
	Yanked   int `json:"yanked"`
}

// ReleaseBrief 是 scope 最新发布记录的摘要。
type ReleaseBrief struct {
	ID         string         `json:"id"`
	Version    string         `json:"version"`
	Status     release.Status `json:"status"`
	Prerelease bool           `json:"prerelease"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

// ScopeStatus 是一个 scope 的状态云视图项。
type ScopeStatus struct {
	Repo          string        `json:"repo"`
	Name          string        `json:"name"`
	Dir           string        `json:"dir,omitempty"`
	Language      string        `json:"language,omitempty"`
	Package       string        `json:"package,omitempty"`
	CIWorkflow    string        `json:"ci_workflow,omitempty"`
	Versions      VersionCounts `json:"versions"`
	LatestVersion string        `json:"latest_version,omitempty"` // 按语义化版本最大的已登记版本
	LatestRelease *ReleaseBrief `json:"latest_release"`           // 最新发布记录；无记录时为 null
}

// DeploymentDrift 是部署漂移：生效版本与 scope 最新已发布 release 版本不一致。
type DeploymentDrift struct {
	Drifted         bool   `json:"drifted"`
	ExpectedVersion string `json:"expected_version,omitempty"` // scope 最新已发布 release 的裸版本
}

// DeploymentView 是 deploy 就绪度/漂移云视图项：Deployment 响应 + 只读 ready / drift。
type DeploymentView struct {
	deployment.DeploymentResponse
	Ready bool            `json:"ready"` // 非 retired 目标全部 deployed 且至少有一个 deployed
	Drift DeploymentDrift `json:"drift"`
}

// Service 是云视图服务（只读）。
type Service struct {
	registry   *registry.Service
	releases   *release.Service
	deployment *deployment.Service
}

// NewService 构造云视图服务。
func NewService(st storage.Storage) *Service {
	return &Service{
		registry:   registry.NewService(st),
		releases:   release.NewService(st),
		deployment: deployment.NewService(st),
	}
}

// Routes 返回云视图路由表（ApiName / 方法 / 路径 / 查询参数 / 处理函数，与 GET /routes 同源）：
//
//	GET /scopes       scope 状态云视图（?repo=）
//	GET /deployments  deploy 就绪度/漂移云视图（?repo=&scope=）
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-scopes", Method: "GET", Path: "/scopes", Query: []string{"repo"}, Handler: s.handleScopes},
		{Name: "qtcloud-devops-deployments", Method: "GET", Path: "/deployments", Query: []string{"repo", "scope"}, Handler: s.handleDeployments},
	}
}

// Register 在 mux 上挂载云视图路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

func (s *Service) handleScopes(w http.ResponseWriter, r *http.Request) {
	repoFilter := strings.TrimSpace(r.URL.Query().Get("repo"))
	repos, err := s.registry.ListRepos()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	allReleases, err := s.releases.ListAll()
	if err != nil {
		writeInternalError(w, err)
		return
	}

	out := make([]ScopeStatus, 0)
	for _, repoRec := range repos {
		if repoFilter != "" && repoRec.Name != repoFilter {
			continue
		}
		scopes, err := s.registry.ListScopes(repoRec.Name)
		if err != nil {
			writeInternalError(w, err)
			return
		}
		releasesByScope := make(map[string][]*release.Release)
		for _, rel := range allReleases {
			if rel.Repo == repoRec.Name {
				releasesByScope[rel.Scope] = append(releasesByScope[rel.Scope], rel)
			}
		}
		for _, sc := range scopes {
			versions, err := s.registry.ListVersions(repoRec.Name, sc.Name)
			if err != nil {
				writeInternalError(w, err)
				return
			}
			item := ScopeStatus{
				Repo:       repoRec.Name,
				Name:       sc.Name,
				Dir:        sc.Dir,
				Language:   sc.Language,
				Package:    sc.Package,
				CIWorkflow: sc.CIWorkflow,
			}
			item.Versions.Total = len(versions)
			for _, v := range versions {
				switch v.Lifecycle {
				case registry.LifecyclePlanned:
					item.Versions.Planned++
				case registry.LifecycleReleased:
					item.Versions.Released++
				case registry.LifecycleYanked:
					item.Versions.Yanked++
				}
				if item.LatestVersion == "" || versiontag.Compare(v.Version, item.LatestVersion) > 0 {
					item.LatestVersion = v.Version
				}
			}
			var latest *release.Release
			for _, rel := range releasesByScope[sc.Name] {
				if latest == nil || rel.UpdatedAt.After(latest.UpdatedAt) ||
					(rel.UpdatedAt.Equal(latest.UpdatedAt) && versiontag.Compare(rel.Version, latest.Version) > 0) {
					latest = rel
				}
			}
			if latest != nil {
				item.LatestRelease = &ReleaseBrief{
					ID:         latest.ID,
					Version:    latest.Version,
					Status:     latest.Status,
					Prerelease: latest.Prerelease,
					UpdatedAt:  latest.UpdatedAt,
				}
			}
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b ScopeStatus) int {
		if c := strings.Compare(a.Repo, b.Repo); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Service) handleDeployments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repoFilter := strings.TrimSpace(q.Get("repo"))
	scopeFilter := strings.TrimSpace(q.Get("scope"))

	all, err := s.deployment.ListAll()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	rels, err := s.releases.ListAll()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	// 每个 (repo, scope) 的最新已发布 release，作为部署漂移的参照版本。
	published := make(map[string]*release.Release)
	for _, rel := range rels {
		if rel.Status != release.StatusPublished {
			continue
		}
		key := rel.Repo + "\x00" + rel.Scope
		cur, ok := published[key]
		if !ok || rel.UpdatedAt.After(cur.UpdatedAt) ||
			(rel.UpdatedAt.Equal(cur.UpdatedAt) && versiontag.Compare(rel.Version, cur.Version) > 0) {
			published[key] = rel
		}
	}

	out := make([]DeploymentView, 0, len(all))
	for _, d := range all {
		if repoFilter != "" && d.Repo != repoFilter {
			continue
		}
		if scopeFilter != "" && d.Scope != scopeFilter {
			continue
		}
		resp := d.Response()
		item := DeploymentView{
			DeploymentResponse: resp,
			// 就绪：没有 pending / failed 目标，且至少有一个 deployed 目标（retired 目标不参与阻碍）。
			Ready: resp.Summary.Pending == 0 && resp.Summary.Failed == 0 && resp.Summary.Deployed > 0,
		}
		if rel, ok := published[d.Repo+"\x00"+d.Scope]; ok {
			expected := versiontag.Bare(rel.Version)
			if expected != d.Version {
				item.Drift = DeploymentDrift{Drifted: true, ExpectedVersion: expected}
			}
		}
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b DeploymentView) int {
		if c := strings.Compare(a.Repo, b.Repo); c != 0 {
			return c
		}
		if c := strings.Compare(a.Scope, b.Scope); c != 0 {
			return c
		}
		return versiontag.Compare(a.Version, b.Version)
	})
	httpx.WriteJSON(w, http.StatusOK, out)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	httpx.WriteError(w, httpx.Nested, status, code, message)
}

func writeInternalError(w http.ResponseWriter, err error) {
	writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
}
