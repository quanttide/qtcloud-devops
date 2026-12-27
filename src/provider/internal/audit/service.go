package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/httpx"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/repo"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/auth"
	"github.com/quanttide/qtcloud-devops/provider/internal/readiness"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/release"
	"github.com/quanttide/qtcloud-devops/provider/internal/routes"
	"github.com/quanttide/qtcloud-devops/provider/internal/versiontag"
)

// Service 是审计报告与发布合规视图服务。
type Service struct {
	repo      *repo.Collection[Report]
	registry  *registry.Service
	readiness *readiness.Service
	releases  *release.Service
	now       func() time.Time
}

// NewService 构造服务，报告存于 storage 的 audits 集合。
func NewService(st storage.Storage) *Service {
	return &Service{
		repo:      repo.NewCollection[Report](st, Collection),
		registry:  registry.NewService(st),
		readiness: readiness.NewService(st),
		releases:  release.NewService(st),
		now:       func() time.Time { return time.Now().UTC() },
	}
}

// Routes 返回审计与发布合规路由表（ApiName / 方法 / 路径 / 查询参数 / 处理函数，与 GET /routes 同源）：
//
//	GET  /audits          审计报告聚合（?repo=&scope=&version=&kind=）
//	POST /audits          上报一条 test / build 审计报告
//	GET  /release-audits  发布合规审计云视图（?repo=&scope=）
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-audits", Method: "GET", Path: "/audits", Query: []string{"repo", "scope", "version", "kind"}, Handler: s.handleList},
		{Name: "qtcloud-devops-audits-post", Method: "POST", Path: "/audits", Handler: s.handleCreate},
		{Name: "qtcloud-devops-release-audits", Method: "GET", Path: "/release-audits", Query: []string{"repo", "scope"}, Handler: s.handleReleaseAudits},
	}
}

// Register 在 mux 上挂载审计路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

// itemRequest 是请求体里的检查项。
type itemRequest struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

// createRequest 是 POST /audits 的请求体。
type createRequest struct {
	Repo       string        `json:"repo"`
	Scope      string        `json:"scope"`
	Version    string        `json:"version"`
	Kind       string        `json:"kind"`
	Passed     *bool         `json:"passed"`
	Items      []itemRequest `json:"items"`
	ReportedBy string        `json:"reported_by"`
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	repoName := strings.TrimSpace(req.Repo)
	if repoName == "" {
		repoName = DefaultRepo
	}
	if !registry.ValidName(repoName) {
		writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("仓库名格式错误: %s", req.Repo))
		return
	}
	if _, err := s.registry.FindRepo(repoName); err != nil {
		writeStorageError(w, err, "仓库不存在")
		return
	}
	scopeName := strings.TrimSpace(req.Scope)
	if scopeName == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "scope 不能为空")
		return
	}
	if !registry.ValidName(scopeName) {
		writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("scope 名格式错误: %s", req.Scope))
		return
	}
	if _, err := s.registry.FindScope(repoName, scopeName); err != nil {
		writeStorageError(w, err, "scope 不存在")
		return
	}
	version := strings.TrimSpace(req.Version)
	if version != "" {
		if !registry.ValidateVersion(version) {
			writeError(w, http.StatusBadRequest, "invalid_request",
				fmt.Sprintf("版本号格式错误: %s（应为 vX.Y.Z，不带 scope 前缀）", req.Version))
			return
		}
		if _, err := s.registry.FindVersion(repoName, scopeName, version); err != nil {
			writeStorageError(w, err, "版本不存在")
			return
		}
	}
	kind := Kind(strings.TrimSpace(req.Kind))
	if !kind.Valid() {
		writeError(w, http.StatusBadRequest, "invalid_request",
			fmt.Sprintf("kind 非法: %s（允许 test / build）", req.Kind))
		return
	}
	items, err := normalizeItems(req.Items)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	passed := false
	if req.Passed != nil {
		passed = *req.Passed
	} else if len(items) > 0 {
		passed = true
		for _, it := range items {
			if !it.Passed {
				passed = false
				break
			}
		}
	}
	now := s.now()
	record := Report{
		Repo:       repoName,
		Scope:      scopeName,
		Version:    version,
		Prerelease: version != "" && registry.IsPrerelease(version),
		Kind:       kind,
		Passed:     passed,
		Items:      items,
		ReportedBy: auth.ReportedByFromRequest(r, req.ReportedBy),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	created, err := s.repo.Create(&record)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repoFilter := strings.TrimSpace(q.Get("repo"))
	scope := strings.TrimSpace(q.Get("scope"))
	version := strings.TrimSpace(q.Get("version"))
	kindParam := strings.TrimSpace(q.Get("kind"))
	if kindParam != "" && !Kind(kindParam).Valid() {
		writeError(w, http.StatusBadRequest, "invalid_request",
			fmt.Sprintf("未知 kind: %s（允许 test / build）", kindParam))
		return
	}
	all, err := s.repo.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	out := make([]Report, 0, len(all))
	for _, rec := range all {
		rec.Repo = normalizeRepo(rec.Repo)
		if repoFilter != "" && rec.Repo != repoFilter {
			continue
		}
		if scope != "" && rec.Scope != scope {
			continue
		}
		if version != "" && rec.Version != version {
			continue
		}
		if kindParam != "" && string(rec.Kind) != kindParam {
			continue
		}
		if rec.Items == nil {
			rec.Items = []Item{}
		}
		out = append(out, *rec)
	}
	// 新的在前；同刻按 id 保证输出稳定。
	slices.SortFunc(out, func(a, b Report) int {
		if !a.CreatedAt.Equal(b.CreatedAt) {
			if a.CreatedAt.After(b.CreatedAt) {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	resp := ListResponse{Total: len(out), Reports: out}
	for _, rep := range out {
		if rep.Passed {
			resp.Passed++
		} else {
			resp.Failed++
		}
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// handleReleaseAudits 返回发布合规审计云视图：逐条发布记录对照账本四件套、
// 最新 test / build 审计报告与 release 状态给出检查项。
func (s *Service) handleReleaseAudits(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repoFilter := strings.TrimSpace(q.Get("repo"))
	scopeFilter := strings.TrimSpace(q.Get("scope"))

	rels, err := s.releases.ListAll()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	reports, err := s.repo.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	repos, err := s.registry.ListRepos()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	defaultScopes := make(map[string]string, len(repos))
	for _, rp := range repos {
		defaultScopes[rp.Name] = rp.DefaultScope
	}
	// 同一 (repo, scope, version, kind) 只取最新一条报告（按 created_at，tie 取较大的 id）。
	latest := make(map[string]*Report, len(reports))
	for _, rep := range reports {
		if rep.Version == "" {
			continue
		}
		key := reportKey(normalizeRepo(rep.Repo), rep.Scope, rep.Version, string(rep.Kind))
		cur, ok := latest[key]
		if !ok || rep.CreatedAt.After(cur.CreatedAt) ||
			(rep.CreatedAt.Equal(cur.CreatedAt) && rep.ID > cur.ID) {
			latest[key] = rep
		}
	}

	out := make([]ReleaseAudit, 0)
	for _, rel := range rels {
		if repoFilter != "" && rel.Repo != repoFilter {
			continue
		}
		scopeName := rel.Scope
		if strings.TrimSpace(scopeName) == "" {
			scopeName = versiontag.ScopeOf(rel.Version, defaultScopes[rel.Repo])
		}
		if scopeFilter != "" && scopeName != scopeFilter {
			continue
		}
		bare := versiontag.Bare(rel.Version)
		res, err := s.readiness.Check(rel.Repo, scopeName, bare)
		if err != nil {
			writeInternalError(w, err)
			return
		}
		checks := make([]Check, 0, 7)
		for _, part := range []string{readiness.PartPlan, readiness.PartRevision, readiness.PartArtifact, readiness.PartUseCase} {
			passed := !slices.Contains(res.Missing, part)
			checks = append(checks, Check{Name: part, Passed: passed, Detail: partDetail(part, passed)})
		}
		for _, kind := range []Kind{KindTest, KindBuild} {
			rep := latest[reportKey(rel.Repo, scopeName, bare, string(kind))]
			passed := rep != nil && rep.Passed
			checks = append(checks, Check{Name: "audit_" + string(kind), Passed: passed, Detail: auditDetail(kind, rep)})
		}
		statusPassed := rel.Status == release.StatusPublished
		checks = append(checks, Check{Name: "release_status", Passed: statusPassed, Detail: releaseStatusDetail(rel.Status)})
		allPassed := true
		for _, c := range checks {
			if !c.Passed {
				allPassed = false
				break
			}
		}
		out = append(out, ReleaseAudit{
			Repo:          rel.Repo,
			Scope:         scopeName,
			Version:       rel.Version,
			Prerelease:    rel.Prerelease,
			ReleaseStatus: string(rel.Status),
			Checks:        checks,
			Passed:        allPassed,
		})
	}
	slices.SortFunc(out, func(a, b ReleaseAudit) int {
		if c := strings.Compare(a.Repo, b.Repo); c != 0 {
			return c
		}
		if c := strings.Compare(a.Scope, b.Scope); c != 0 {
			return c
		}
		return versiontag.Compare(versiontag.Bare(a.Version), versiontag.Bare(b.Version))
	})
	httpx.WriteJSON(w, http.StatusOK, out)
}

// normalizeItems 校验并规范化检查项：name 非空且不重复，detail 去空白。
func normalizeItems(in []itemRequest) ([]Item, error) {
	out := make([]Item, 0, len(in))
	seen := make(map[string]bool, len(in))
	for i, it := range in {
		name := strings.TrimSpace(it.Name)
		if name == "" {
			return nil, fmt.Errorf("第 %d 个检查项: name 不能为空", i+1)
		}
		if seen[name] {
			return nil, fmt.Errorf("第 %d 个检查项: name 重复: %s", i+1, name)
		}
		seen[name] = true
		out = append(out, Item{Name: name, Passed: it.Passed, Detail: strings.TrimSpace(it.Detail)})
	}
	return out, nil
}

func reportKey(repoName, scopeName, version string, kind string) string {
	return repoName + "\x00" + scopeName + "\x00" + version + "\x00" + kind
}

func partDetail(part string, passed bool) string {
	if passed {
		switch part {
		case readiness.PartPlan:
			return "plan 已完成"
		case readiness.PartRevision:
			return "revision 已登记"
		case readiness.PartArtifact:
			return "artifact 已登记"
		case readiness.PartUseCase:
			return "use_case 已登记"
		}
		return "已完成"
	}
	switch part {
	case readiness.PartPlan:
		return "plan 不存在或未全部完成"
	case readiness.PartRevision:
		return "revision 未登记"
	case readiness.PartArtifact:
		return "artifact 未登记"
	case readiness.PartUseCase:
		return "use_case 未登记"
	}
	return "未满足"
}

func auditDetail(kind Kind, rep *Report) string {
	if rep == nil {
		return fmt.Sprintf("缺少 %s 审计上报", kind)
	}
	if !rep.Passed {
		return fmt.Sprintf("%s 审计未通过", kind)
	}
	return fmt.Sprintf("%s 审计已通过", kind)
}

func releaseStatusDetail(status release.Status) string {
	if status == release.StatusPublished {
		return "已发布（published）"
	}
	return fmt.Sprintf("当前状态 %s（未发布）", status)
}

func normalizeRepo(repoName string) string {
	if trimmed := strings.TrimSpace(repoName); trimmed != "" {
		return trimmed
	}
	return DefaultRepo
}

// decodeJSON 读取并解码 JSON 请求体（拒绝未知字段，限制 1 MiB）。
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体不是合法 JSON")
		return false
	}
	return true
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
