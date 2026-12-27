package dependency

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

	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/routes"
)

// Service 是依赖登记的读写服务。
type Service struct {
	dependencies *repo.Collection[Dependency]
	registry     *registry.Service
	now          func() time.Time
}

// NewService 构造服务，依赖登记存于 storage 的 dependencies 集合。
func NewService(st storage.Storage) *Service {
	return &Service{
		dependencies: repo.NewCollection[Dependency](st, Collection),
		registry:     registry.NewService(st),
		now:          func() time.Time { return time.Now().UTC() },
	}
}

// Routes 返回依赖登记路由表（ApiName / 方法 / 路径 / 查询参数 / 处理函数，与 GET /routes 同源）：
//
//	GET    /repos/{repo}/scopes/{scope}/dependencies                      列出 scope 下所有版本的依赖登记
//	GET    /repos/{repo}/scopes/{scope}/versions/{version}/dependencies   读取版本依赖登记
//	PUT    /repos/{repo}/scopes/{scope}/versions/{version}/dependencies   上报 / 覆盖登记（幂等 upsert）
//	DELETE /repos/{repo}/scopes/{scope}/versions/{version}/dependencies   删除版本依赖登记
//	GET    /repos/{repo}/scopes/{scope}/dependents                        反向：谁依赖本 scope
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-repo-scope-dependencies", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/dependencies", Handler: s.handleList},
		{Name: "qtcloud-devops-repo-scope-version-dependencies", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/dependencies", Handler: s.handleGet},
		{Name: "qtcloud-devops-repo-scope-version-dependencies-put", Method: "PUT", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/dependencies", Handler: s.handlePut},
		{Name: "qtcloud-devops-repo-scope-version-dependencies-delete", Method: "DELETE", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/dependencies", Handler: s.handleDelete},
		{Name: "qtcloud-devops-repo-scope-dependents", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/dependents", Handler: s.handleDependents},
	}
}

// Register 在 mux 上挂载依赖登记路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

// putRequest 是 PUT .../dependencies 的请求体（整份登记）。
type putRequest struct {
	Deps      []refRequest `json:"deps"`
	UpdatedBy string       `json:"updated_by"`
}

// refRequest 是请求体里的依赖目标。
type refRequest struct {
	Repo    string `json:"repo"`
	Scope   string `json:"scope"`
	Version string `json:"version"`
	Type    string `json:"type"`
}

// invalidError 标记因依赖目标校验失败导致的 400（区别于存储内部错误）。
type invalidError struct {
	msg string
}

func (e *invalidError) Error() string { return e.msg }

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	all, err := s.dependencies.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	out := make([]*Dependency, 0)
	for _, d := range all {
		if d.Repo == repoName && d.Scope == scopeName {
			out = append(out, d.response())
		}
	}
	slices.SortFunc(out, func(a, b *Dependency) int { return strings.Compare(a.Version, b.Version) })
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	d, ok := s.requireDependency(w, repoName, scopeName, version)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d.response())
}

func (s *Service) handlePut(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	var req putRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	deps, err := normalizeRefs(req.Deps)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err := s.checkRefTargets(repoName, scopeName, deps); err != nil {
		var ie *invalidError
		if errors.As(err, &ie) {
			writeError(w, http.StatusBadRequest, "invalid_request", ie.msg)
			return
		}
		writeInternalError(w, err)
		return
	}
	cycle, err := s.detectCycle(repoName, scopeName, version, deps)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	if cycle != nil {
		writeError(w, http.StatusBadRequest, "invalid_request",
			"依赖成环: "+strings.Join(cycle, " → "))
		return
	}
	updatedBy := strings.TrimSpace(req.UpdatedBy)
	now := s.now()

	existing, err := s.findDependency(repoName, scopeName, version)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	if errors.Is(err, storage.ErrNotFound) {
		rec := Dependency{
			Repo:       repoName,
			Scope:      scopeName,
			Version:    version,
			Prerelease: registry.IsPrerelease(version),
			Deps:       deps,
			CreatedBy:  updatedBy,
			CreatedAt:  now,
			UpdatedBy:  updatedBy,
			UpdatedAt:  now,
		}
		created, err := s.dependencies.Create(&rec)
		if err != nil {
			writeInternalError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, created.response())
		return
	}
	// 整份替换：未提供的可选字段按清空处理；保留 id / created_at / created_by。
	existing.Prerelease = registry.IsPrerelease(version)
	existing.Deps = deps
	existing.UpdatedBy = updatedBy
	existing.UpdatedAt = now
	updated, err := s.dependencies.Update(existing.ID, existing)
	if err != nil {
		writeStorageError(w, err, "dependency 不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated.response())
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	d, ok := s.requireDependency(w, repoName, scopeName, version)
	if !ok {
		return
	}
	if err := s.dependencies.Delete(d.ID); err != nil {
		writeStorageError(w, err, "dependency 不存在")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleDependents(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	all, err := s.dependencies.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	out := make([]Dependent, 0)
	for _, rec := range all {
		for _, ref := range rec.Deps {
			if ref.Repo == repoName && ref.Scope == scopeName {
				out = append(out, Dependent{
					Repo:          rec.Repo,
					Scope:         rec.Scope,
					Version:       rec.Version,
					Type:          ref.Type,
					TargetVersion: ref.Version,
				})
			}
		}
	}
	slices.SortFunc(out, func(a, b Dependent) int {
		if c := strings.Compare(a.Repo, b.Repo); c != 0 {
			return c
		}
		if c := strings.Compare(a.Scope, b.Scope); c != 0 {
			return c
		}
		if c := strings.Compare(a.Version, b.Version); c != 0 {
			return c
		}
		return strings.Compare(a.Type, b.Type)
	})
	httpx.WriteJSON(w, http.StatusOK, out)
}

// resolveScope 解析路径上的 repo / scope（不存在时已写错误响应）。
func (s *Service) resolveScope(w http.ResponseWriter, r *http.Request) (repoName, scopeName string, ok bool) {
	repoName = r.PathValue("repo")
	scopeName = r.PathValue("scope")
	if _, err := s.registry.FindRepo(repoName); err != nil {
		writeStorageError(w, err, "仓库不存在")
		return "", "", false
	}
	if _, err := s.registry.FindScope(repoName, scopeName); err != nil {
		writeStorageError(w, err, "scope 不存在")
		return "", "", false
	}
	return repoName, scopeName, true
}

// resolveVersion 按 repo → scope → version 解析 registry（任一不存在返回 404）。
func (s *Service) resolveVersion(w http.ResponseWriter, r *http.Request) (repoName, scopeName, version string, ok bool) {
	repoName, scopeName, ok = s.resolveScope(w, r)
	if !ok {
		return "", "", "", false
	}
	version = r.PathValue("version")
	if _, err := s.registry.FindVersion(repoName, scopeName, version); err != nil {
		writeStorageError(w, err, "版本不存在")
		return "", "", "", false
	}
	return repoName, scopeName, version, true
}

// findDependency 按 (repo, scope, version) 查找依赖登记；不存在返回 storage.ErrNotFound。
func (s *Service) findDependency(repoName, scopeName, version string) (*Dependency, error) {
	all, err := s.dependencies.List()
	if err != nil {
		return nil, err
	}
	for _, d := range all {
		if d.Repo == repoName && d.Scope == scopeName && d.Version == version {
			return d, nil
		}
	}
	return nil, storage.ErrNotFound
}

// requireDependency 读取路径对应版本的依赖登记；不存在时已写 404。
func (s *Service) requireDependency(w http.ResponseWriter, repoName, scopeName, version string) (*Dependency, bool) {
	d, err := s.findDependency(repoName, scopeName, version)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found",
				fmt.Sprintf("版本 %s 的 dependencies 不存在", version))
			return nil, false
		}
		writeInternalError(w, err)
		return nil, false
	}
	return d, true
}

// normalizeRefs 校验并规范依赖目标：repo / scope 合法，type 必填且合法，
// version 可省略但提供时须合法；同一登记内 (repo, scope, type) 唯一。
func normalizeRefs(reqs []refRequest) ([]DependencyRef, error) {
	out := make([]DependencyRef, 0, len(reqs))
	seen := make(map[string]struct{}, len(reqs))
	for i, r := range reqs {
		repoName := strings.TrimSpace(r.Repo)
		scopeName := strings.TrimSpace(r.Scope)
		if !registry.ValidName(repoName) {
			return nil, fmt.Errorf("第 %d 个依赖目标: repo 格式错误: %s", i+1, r.Repo)
		}
		if !registry.ValidName(scopeName) {
			return nil, fmt.Errorf("第 %d 个依赖目标: scope 格式错误: %s", i+1, r.Scope)
		}
		depType := strings.TrimSpace(r.Type)
		if depType == "" {
			return nil, fmt.Errorf("第 %d 个依赖目标: type 不能为空（应为 code 或 api）", i+1)
		}
		if !ValidType(depType) {
			return nil, fmt.Errorf("第 %d 个依赖目标: type 非法: %s（应为 code 或 api）", i+1, r.Type)
		}
		ver := strings.TrimSpace(r.Version)
		if ver != "" && !registry.ValidateVersion(ver) {
			return nil, fmt.Errorf("第 %d 个依赖目标: version 格式错误: %s", i+1, r.Version)
		}
		key := repoName + "\x00" + scopeName + "\x00" + depType
		if _, dup := seen[key]; dup {
			return nil, fmt.Errorf("第 %d 个依赖目标: 目标重复: %s/%s（type=%s）", i+1, repoName, scopeName, depType)
		}
		seen[key] = struct{}{}
		out = append(out, DependencyRef{Repo: repoName, Scope: scopeName, Version: ver, Type: depType})
	}
	return out, nil
}

// checkRefTargets 校验依赖目标存在、非自依赖；校验失败返回 *invalidError。
func (s *Service) checkRefTargets(repoName, scopeName string, refs []DependencyRef) error {
	for _, ref := range refs {
		if ref.Repo == repoName && ref.Scope == scopeName {
			return &invalidError{msg: fmt.Sprintf("不能依赖自己: %s/%s", ref.Repo, ref.Scope)}
		}
		if _, err := s.registry.FindScope(ref.Repo, ref.Scope); err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				return &invalidError{msg: fmt.Sprintf("依赖目标未登记为 scope: %s/%s（先登记 repo/scope）", ref.Repo, ref.Scope)}
			}
			return err
		}
		if ref.Version != "" {
			if _, err := s.registry.FindVersion(ref.Repo, ref.Scope, ref.Version); err != nil {
				if errors.Is(err, storage.ErrNotFound) {
					return &invalidError{msg: fmt.Sprintf("依赖目标版本未登记: %s/%s/%s（先登记版本）", ref.Repo, ref.Scope, ref.Version)}
				}
				return err
			}
		}
	}
	return nil
}

// detectCycle 基于全量 type=code 依赖的边（替换当前记录后）检测成环；
// 成环返回环路径（首尾同一节点），无环返回 nil。
func (s *Service) detectCycle(repoName, scopeName, version string, deps []DependencyRef) ([]string, error) {
	all, err := s.dependencies.List()
	if err != nil {
		return nil, err
	}
	adj := buildCodeGraph(all, repoName, scopeName, version, deps)
	return findCycle(adj), nil
}

// buildCodeGraph 汇总全量依赖记录中 type=code 的边（替换指定记录后）为邻接表；
// 节点为 (repo, scope)。
func buildCodeGraph(all []*Dependency, replaceRepo, replaceScope, replaceVersion string, newDeps []DependencyRef) map[string][]string {
	adj := make(map[string][]string)
	add := func(from string, refs []DependencyRef) {
		for _, ref := range refs {
			if ref.Type != TypeCode {
				continue
			}
			to := nodeKey(ref.Repo, ref.Scope)
			adj[from] = append(adj[from], to)
		}
	}
	for _, rec := range all {
		if rec.Repo == replaceRepo && rec.Scope == replaceScope && rec.Version == replaceVersion {
			continue
		}
		add(nodeKey(rec.Repo, rec.Scope), rec.Deps)
	}
	add(nodeKey(replaceRepo, replaceScope), newDeps)
	for from := range adj {
		slices.Sort(adj[from])
		adj[from] = slices.Compact(adj[from])
	}
	return adj
}

func nodeKey(repoName, scopeName string) string {
	return repoName + "/" + scopeName
}

// findCycle 在有向图中找环，返回环路径（首尾同一节点）；无环返回 nil。
func findCycle(adj map[string][]string) []string {
	const (
		white = iota
		gray
		black
	)
	color := make(map[string]int, len(adj))
	var stack []string
	var cycle []string
	var dfs func(n string) bool
	dfs = func(n string) bool {
		color[n] = gray
		stack = append(stack, n)
		for _, m := range adj[n] {
			switch color[m] {
			case white:
				if dfs(m) {
					return true
				}
			case gray:
				for i, v := range stack {
					if v == m {
						cycle = append(append([]string{}, stack[i:]...), m)
						return true
					}
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[n] = black
		return false
	}
	nodes := make([]string, 0, len(adj))
	for n := range adj {
		nodes = append(nodes, n)
	}
	slices.Sort(nodes)
	for _, n := range nodes {
		if color[n] == white {
			if dfs(n) {
				return cycle
			}
		}
	}
	return nil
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
