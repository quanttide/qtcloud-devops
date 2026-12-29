package registry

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

	"github.com/quanttide/qtcloud-devops/provider/internal/routes"
)

// Service 是仓库 / scope / 版本注册表的读写服务。
type Service struct {
	st       storage.Storage
	repos    *repo.Collection[Repo]
	scopes   *repo.Collection[Scope]
	versions *repo.Collection[Version]
	now      func() time.Time
}

// NewService 构造服务，三个实体分存 repos / scopes / versions 集合。
func NewService(st storage.Storage) *Service {
	return &Service{
		st:       st,
		repos:    repo.NewCollection[Repo](st, CollectionRepos),
		scopes:   repo.NewCollection[Scope](st, CollectionScopes),
		versions: repo.NewCollection[Version](st, CollectionVersions),
		now:      func() time.Time { return time.Now().UTC() },
	}
}

// Routes 返回注册表路由表（ApiName / 方法 / 路径 / 查询参数 / 处理函数，与 GET /routes 同源）：
//
//	GET    /repos                                            列出仓库
//	POST   /repos                                            创建仓库
//	GET    /repos/{repo}                                     查看仓库
//	PATCH  /repos/{repo}                                     改名仓库（同步各集合 repo 引用）
//	DELETE /repos/{repo}                                     删除仓库（存在关联记录 409）
//	GET    /repos/{repo}/scopes                              列出仓库的 scope
//	POST   /repos/{repo}/scopes                              在仓库下创建 scope
//	GET    /repos/{repo}/scopes/{scope}                      查看 scope
//	PATCH  /repos/{repo}/scopes/{scope}                       修改 scope 元数据与改名（同步 scope 引用）
//	DELETE /repos/{repo}/scopes/{scope}                       删除 scope（级联清理 versions 与 plans；关联记录 409）
//	GET    /repos/{repo}/scopes/{scope}/versions             列出 scope 的版本（?lifecycle= 过滤）
//	POST   /repos/{repo}/scopes/{scope}/versions             在 scope 下创建版本
//	GET    /repos/{repo}/scopes/{scope}/versions/{version}   查看版本
//	DELETE /repos/{repo}/scopes/{scope}/versions/{version}   删除版本（级联删除该版本 plan；关联记录 409）
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-repos", Method: "GET", Path: "/repos", Handler: s.handleListRepos},
		{Name: "qtcloud-devops-repos-post", Method: "POST", Path: "/repos", Handler: s.handleCreateRepo},
		{Name: "qtcloud-devops-repo", Method: "GET", Path: "/repos/{repo}", Handler: s.handleGetRepo},
		{Name: "qtcloud-devops-repo-patch", Method: "PATCH", Path: "/repos/{repo}", Handler: s.handlePatchRepo},
		{Name: "qtcloud-devops-repo-delete", Method: "DELETE", Path: "/repos/{repo}", Handler: s.handleDeleteRepo},
		{Name: "qtcloud-devops-repo-scopes", Method: "GET", Path: "/repos/{repo}/scopes", Handler: s.handleListScopes},
		{Name: "qtcloud-devops-repo-scopes-post", Method: "POST", Path: "/repos/{repo}/scopes", Handler: s.handleCreateScope},
		{Name: "qtcloud-devops-repo-scope", Method: "GET", Path: "/repos/{repo}/scopes/{scope}", Handler: s.handleGetScope},
		{Name: "qtcloud-devops-repo-scope-patch", Method: "PATCH", Path: "/repos/{repo}/scopes/{scope}", Handler: s.handlePatchScope},
		{Name: "qtcloud-devops-repo-scope-delete", Method: "DELETE", Path: "/repos/{repo}/scopes/{scope}", Handler: s.handleDeleteScope},
		{Name: "qtcloud-devops-repo-scope-versions", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/versions", Query: []string{"lifecycle"}, Handler: s.handleListVersions},
		{Name: "qtcloud-devops-repo-scope-versions-post", Method: "POST", Path: "/repos/{repo}/scopes/{scope}/versions", Handler: s.handleCreateVersion},
		{Name: "qtcloud-devops-repo-scope-version", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/versions/{version}", Handler: s.handleGetVersion},
		{Name: "qtcloud-devops-repo-scope-version-delete", Method: "DELETE", Path: "/repos/{repo}/scopes/{scope}/versions/{version}", Handler: s.handleDeleteVersion},
	}
}

// Register 在 mux 上挂载注册表路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

// createRepoRequest 是 POST /repos 的请求体。
type createRepoRequest struct {
	Name         string `json:"name"`
	DefaultScope string `json:"default_scope"`
	Description  string `json:"description"`
	URL          string `json:"url"`
}

func (s *Service) handleCreateRepo(w http.ResponseWriter, r *http.Request) {
	var req createRepoRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if !ValidName(name) {
		writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("仓库名格式错误: %s", req.Name))
		return
	}
	defaultScope := strings.TrimSpace(req.DefaultScope)
	if defaultScope == "" {
		defaultScope = DefaultScopeName
	}
	if !ValidName(defaultScope) {
		writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("default_scope 格式错误: %s", req.DefaultScope))
		return
	}
	items, err := s.repos.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	for _, it := range items {
		if it.Name == name {
			writeError(w, http.StatusConflict, "conflict", fmt.Sprintf("仓库 %s 已存在（id: %s）", name, it.ID))
			return
		}
	}
	now := s.now()
	rec := Repo{
		Name:         name,
		DefaultScope: defaultScope,
		Description:  strings.TrimSpace(req.Description),
		URL:          strings.TrimSpace(req.URL),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	created, err := s.repos.Create(&rec)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

func (s *Service) handleListRepos(w http.ResponseWriter, r *http.Request) {
	items, err := s.repos.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	for _, it := range items {
		normalizeRepo(it)
	}
	slices.SortFunc(items, func(a, b *Repo) int { return strings.Compare(a.Name, b.Name) })
	httpx.WriteJSON(w, http.StatusOK, items)
}

func (s *Service) handleGetRepo(w http.ResponseWriter, r *http.Request) {
	rec, err := s.findRepo(r.PathValue("repo"))
	if err != nil {
		writeStorageError(w, err, "仓库不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rec)
}

// patchRepoRequest 是 PATCH /repos/{repo} 的请求体（目前仅支持改名）。
type patchRepoRequest struct {
	Name *string `json:"name"`
}

func (s *Service) handlePatchRepo(w http.ResponseWriter, r *http.Request) {
	repoRec, err := s.findRepo(r.PathValue("repo"))
	if err != nil {
		writeStorageError(w, err, "仓库不存在")
		return
	}
	var req patchRepoRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Name == nil {
		httpx.WriteJSON(w, http.StatusOK, repoRec)
		return
	}
	name := strings.TrimSpace(*req.Name)
	if !ValidName(name) {
		writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("仓库名格式错误: %s", *req.Name))
		return
	}
	if name == repoRec.Name {
		httpx.WriteJSON(w, http.StatusOK, repoRec)
		return
	}
	existing, err := s.findRepo(name)
	if err == nil {
		writeError(w, http.StatusConflict, "conflict", fmt.Sprintf("仓库 %s 已存在（id: %s）", name, existing.ID))
		return
	}
	if !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	if err := s.syncRepoRename(repoRec.Name, name); err != nil {
		writeInternalError(w, err)
		return
	}
	repoRec.Name = name
	repoRec.UpdatedAt = s.now()
	updated, err := s.repos.Update(repoRec.ID, repoRec)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

func (s *Service) handleDeleteRepo(w http.ResponseWriter, r *http.Request) {
	repoRec, err := s.findRepo(r.PathValue("repo"))
	if err != nil {
		writeStorageError(w, err, "仓库不存在")
		return
	}
	blockers, err := s.repoBlockers(repoRec.Name)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	if len(blockers) > 0 {
		writeError(w, http.StatusConflict, "conflict",
			fmt.Sprintf("存在关联记录，无法删除仓库 %s：%s", repoRec.Name, strings.Join(blockers, "；")))
		return
	}
	if err := s.repos.Delete(repoRec.ID); err != nil {
		writeStorageError(w, err, "仓库不存在")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// createScopeRequest 是 POST /repos/{repo}/scopes 的请求体。
type createScopeRequest struct {
	Name       string `json:"name"`
	Dir        string `json:"dir"`
	Language   string `json:"language"`
	Package    string `json:"package"`
	CIWorkflow string `json:"ci_workflow"`
}

func (s *Service) handleCreateScope(w http.ResponseWriter, r *http.Request) {
	repoRec, err := s.findRepo(r.PathValue("repo"))
	if err != nil {
		writeStorageError(w, err, "仓库不存在")
		return
	}
	var req createScopeRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if !ValidName(name) {
		writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("scope 名格式错误: %s", req.Name))
		return
	}
	if name == ReservedScopeName {
		writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("scope 名 %s 为保留名", name))
		return
	}
	existing, err := s.findScope(repoRec.Name, name)
	if err == nil {
		writeError(w, http.StatusConflict, "conflict",
			fmt.Sprintf("scope %s/%s 已存在（id: %s）", repoRec.Name, name, existing.ID))
		return
	}
	if !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	lang := strings.TrimSpace(req.Language)
	pkg := strings.TrimSpace(req.Package)
	if pkg != "" {
		occupied, err := s.findScopeByPackage(pkg, lang, "")
		if err == nil {
			writeError(w, http.StatusConflict, "conflict",
				fmt.Sprintf("package %s（language=%s）已登记在 scope %s/%s（id: %s）", pkg, lang, occupied.Repo, occupied.Name, occupied.ID))
			return
		}
		if !errors.Is(err, storage.ErrNotFound) {
			writeInternalError(w, err)
			return
		}
	}
	now := s.now()
	rec := Scope{
		Repo:       repoRec.Name,
		Name:       name,
		Dir:        strings.TrimSpace(req.Dir),
		Language:   lang,
		Package:    pkg,
		CIWorkflow: strings.TrimSpace(req.CIWorkflow),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	created, err := s.scopes.Create(&rec)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

func (s *Service) handleListScopes(w http.ResponseWriter, r *http.Request) {
	repoRec, err := s.findRepo(r.PathValue("repo"))
	if err != nil {
		writeStorageError(w, err, "仓库不存在")
		return
	}
	items, err := s.scopes.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	out := make([]*Scope, 0)
	for _, it := range items {
		if it.Repo == repoRec.Name {
			out = append(out, it)
		}
	}
	slices.SortFunc(out, func(a, b *Scope) int { return strings.Compare(a.Name, b.Name) })
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Service) handleGetScope(w http.ResponseWriter, r *http.Request) {
	repoRec, err := s.findRepo(r.PathValue("repo"))
	if err != nil {
		writeStorageError(w, err, "仓库不存在")
		return
	}
	scopeRec, err := s.findScope(repoRec.Name, r.PathValue("scope"))
	if err != nil {
		writeStorageError(w, err, "scope 不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, scopeRec)
}

// patchScopeRequest 是 PATCH /repos/{repo}/scopes/{scope} 的请求体；字段按需提供，
// 未提供的字段保持原值，空字符串表示清空。repo 不可改；name 提供时执行改名
// （同步 versions / plans / releases / 账本证据 / 依赖 / 审计的 scope 引用）。
type patchScopeRequest struct {
	Name       *string `json:"name"`
	Dir        *string `json:"dir"`
	Language   *string `json:"language"`
	Package    *string `json:"package"`
	CIWorkflow *string `json:"ci_workflow"`
}

func (s *Service) handlePatchScope(w http.ResponseWriter, r *http.Request) {
	repoRec, err := s.findRepo(r.PathValue("repo"))
	if err != nil {
		writeStorageError(w, err, "仓库不存在")
		return
	}
	scopeRec, err := s.findScope(repoRec.Name, r.PathValue("scope"))
	if err != nil {
		writeStorageError(w, err, "scope 不存在")
		return
	}
	var req patchScopeRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	newName := scopeRec.Name
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if !ValidName(name) {
			writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("scope 名格式错误: %s", *req.Name))
			return
		}
		if name == ReservedScopeName {
			writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("scope 名 %s 为保留名", name))
			return
		}
		if name != scopeRec.Name {
			existing, err := s.findScope(repoRec.Name, name)
			if err == nil {
				writeError(w, http.StatusConflict, "conflict",
					fmt.Sprintf("scope %s/%s 已存在（id: %s）", repoRec.Name, name, existing.ID))
				return
			}
			if !errors.Is(err, storage.ErrNotFound) {
				writeInternalError(w, err)
				return
			}
		}
		newName = name
	}
	if req.Dir != nil {
		scopeRec.Dir = strings.TrimSpace(*req.Dir)
	}
	if req.Language != nil {
		scopeRec.Language = strings.TrimSpace(*req.Language)
	}
	if req.Package != nil {
		pkg := strings.TrimSpace(*req.Package)
		if pkg != "" {
			occupied, err := s.findScopeByPackage(pkg, scopeRec.Language, scopeRec.ID)
			if err == nil {
				writeError(w, http.StatusConflict, "conflict",
					fmt.Sprintf("package %s（language=%s）已登记在 scope %s/%s（id: %s）", pkg, scopeRec.Language, occupied.Repo, occupied.Name, occupied.ID))
				return
			}
			if !errors.Is(err, storage.ErrNotFound) {
				writeInternalError(w, err)
				return
			}
		}
		scopeRec.Package = pkg
	}
	if req.CIWorkflow != nil {
		scopeRec.CIWorkflow = strings.TrimSpace(*req.CIWorkflow)
	}
	if newName != scopeRec.Name {
		if err := s.syncScopeRename(repoRec, scopeRec.Name, newName); err != nil {
			writeInternalError(w, err)
			return
		}
		scopeRec.Name = newName
	}
	scopeRec.UpdatedAt = s.now()
	updated, err := s.scopes.Update(scopeRec.ID, scopeRec)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

func (s *Service) handleDeleteScope(w http.ResponseWriter, r *http.Request) {
	repoRec, scopeRec, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	blockers, err := s.scopeBlockers(repoRec.Name, scopeRec.Name, repoRec.DefaultScope)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	if len(blockers) > 0 {
		writeError(w, http.StatusConflict, "conflict",
			fmt.Sprintf("存在关联记录，无法删除 scope %s/%s：%s", repoRec.Name, scopeRec.Name, strings.Join(blockers, "；")))
		return
	}
	if err := s.deletePlansForScope(repoRec.Name, scopeRec.Name); err != nil {
		writeInternalError(w, err)
		return
	}
	versions, err := s.versions.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	for _, v := range versions {
		if v.Repo != repoRec.Name || v.Scope != scopeRec.Name {
			continue
		}
		if err := s.versions.Delete(v.ID); err != nil && !errors.Is(err, storage.ErrNotFound) {
			writeInternalError(w, err)
			return
		}
	}
	if err := s.scopes.Delete(scopeRec.ID); err != nil {
		writeStorageError(w, err, "scope 不存在")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// createVersionRequest 是 POST /repos/{repo}/scopes/{scope}/versions 的请求体。
type createVersionRequest struct {
	Version   string    `json:"version"`
	Lifecycle Lifecycle `json:"lifecycle"`
}

func (s *Service) handleCreateVersion(w http.ResponseWriter, r *http.Request) {
	repoRec, scopeRec, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	var req createVersionRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	version := strings.TrimSpace(req.Version)
	if !ValidateVersion(version) {
		writeError(w, http.StatusBadRequest, "invalid_request",
			fmt.Sprintf("版本号格式错误: %s（应为 vX.Y.Z，如 v0.12.0）", req.Version))
		return
	}
	lifecycle := Lifecycle(strings.TrimSpace(string(req.Lifecycle)))
	if lifecycle == "" {
		lifecycle = LifecyclePlanned
	}
	if !lifecycle.Valid() {
		writeError(w, http.StatusBadRequest, "invalid_request",
			fmt.Sprintf("lifecycle 非法: %s（允许 planned / released / yanked）", req.Lifecycle))
		return
	}
	existing, err := s.findVersion(repoRec.Name, scopeRec.Name, version)
	if err == nil {
		writeError(w, http.StatusConflict, "conflict",
			fmt.Sprintf("版本 %s/%s/%s 已存在（id: %s）", repoRec.Name, scopeRec.Name, version, existing.ID))
		return
	}
	if !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	now := s.now()
	rec := Version{
		Repo:       repoRec.Name,
		Scope:      scopeRec.Name,
		Version:    version,
		Prerelease: IsPrerelease(version),
		Lifecycle:  lifecycle,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	created, err := s.versions.Create(&rec)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

func (s *Service) handleListVersions(w http.ResponseWriter, r *http.Request) {
	repoRec, scopeRec, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	lifecycleParam := strings.TrimSpace(r.URL.Query().Get("lifecycle"))
	var lifecycleFilter Lifecycle
	if lifecycleParam != "" {
		lifecycleFilter = Lifecycle(lifecycleParam)
		if !lifecycleFilter.Valid() {
			writeError(w, http.StatusBadRequest, "invalid_request",
				fmt.Sprintf("未知 lifecycle: %s（允许 planned / released / yanked）", lifecycleParam))
			return
		}
	}
	items, err := s.versions.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	out := make([]*Version, 0)
	for _, it := range items {
		if it.Repo != repoRec.Name || it.Scope != scopeRec.Name {
			continue
		}
		it.Lifecycle = normalizeLifecycle(it.Lifecycle)
		if lifecycleFilter != "" && it.Lifecycle != lifecycleFilter {
			continue
		}
		out = append(out, it)
	}
	slices.SortFunc(out, func(a, b *Version) int { return strings.Compare(a.Version, b.Version) })
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Service) handleGetVersion(w http.ResponseWriter, r *http.Request) {
	repoRec, scopeRec, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	ver, err := s.findVersion(repoRec.Name, scopeRec.Name, r.PathValue("version"))
	if err != nil {
		writeStorageError(w, err, "版本不存在")
		return
	}
	ver.Lifecycle = normalizeLifecycle(ver.Lifecycle)
	httpx.WriteJSON(w, http.StatusOK, ver)
}

func (s *Service) handleDeleteVersion(w http.ResponseWriter, r *http.Request) {
	repoRec, scopeRec, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	version := r.PathValue("version")
	ver, err := s.findVersion(repoRec.Name, scopeRec.Name, version)
	if err != nil {
		writeStorageError(w, err, "版本不存在")
		return
	}
	blockers, err := s.versionBlockers(repoRec.Name, scopeRec.Name, version, repoRec.DefaultScope)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	if len(blockers) > 0 {
		writeError(w, http.StatusConflict, "conflict",
			fmt.Sprintf("存在关联记录，无法删除版本 %s/%s/%s：%s",
				repoRec.Name, scopeRec.Name, version, strings.Join(blockers, "；")))
		return
	}
	if err := s.deletePlanForVersion(repoRec.Name, scopeRec.Name, version); err != nil {
		writeInternalError(w, err)
		return
	}
	if err := s.versions.Delete(ver.ID); err != nil {
		writeStorageError(w, err, "版本不存在")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// FindRepo 按名称查找仓库；不存在时返回 storage.ErrNotFound。
func (s *Service) FindRepo(name string) (*Repo, error) {
	return s.findRepo(name)
}

// FindScope 按仓库名与 scope 名查找 scope；不存在时返回 storage.ErrNotFound。
func (s *Service) FindScope(repoName, name string) (*Scope, error) {
	return s.findScope(repoName, name)
}

// FindVersion 按 repo / scope / 版本号查找版本；不存在时返回 storage.ErrNotFound。
func (s *Service) FindVersion(repoName, scopeName, version string) (*Version, error) {
	return s.findVersion(repoName, scopeName, version)
}

// ListRepos 返回全部仓库（按 name 升序，default_scope 已归一化）。
func (s *Service) ListRepos() ([]*Repo, error) {
	items, err := s.repos.List()
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		normalizeRepo(it)
	}
	slices.SortFunc(items, func(a, b *Repo) int { return strings.Compare(a.Name, b.Name) })
	return items, nil
}

// ListScopes 返回仓库下全部 scope（按 name 升序）；仓库不存在返回 storage.ErrNotFound。
func (s *Service) ListScopes(repoName string) ([]*Scope, error) {
	if _, err := s.findRepo(repoName); err != nil {
		return nil, err
	}
	items, err := s.scopes.List()
	if err != nil {
		return nil, err
	}
	out := make([]*Scope, 0)
	for _, it := range items {
		if it.Repo == repoName {
			out = append(out, it)
		}
	}
	slices.SortFunc(out, func(a, b *Scope) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// ListVersions 返回 scope 下全部版本（按 version 升序，lifecycle 已归一化）；
// 仓库或 scope 不存在返回 storage.ErrNotFound。
func (s *Service) ListVersions(repoName, scopeName string) ([]*Version, error) {
	if _, err := s.findScope(repoName, scopeName); err != nil {
		return nil, err
	}
	items, err := s.versions.List()
	if err != nil {
		return nil, err
	}
	out := make([]*Version, 0)
	for _, it := range items {
		if it.Repo == repoName && it.Scope == scopeName {
			it.Lifecycle = normalizeLifecycle(it.Lifecycle)
			out = append(out, it)
		}
	}
	slices.SortFunc(out, func(a, b *Version) int { return strings.Compare(a.Version, b.Version) })
	return out, nil
}

// SetLifecycle 回写版本的 lifecycle（调用方保证枚举合法）；版本不存在返回 storage.ErrNotFound。
func (s *Service) SetLifecycle(repoName, scopeName, version string, lifecycle Lifecycle) (*Version, error) {
	rec, err := s.findVersion(repoName, scopeName, version)
	if err != nil {
		return nil, err
	}
	rec.Lifecycle = normalizeLifecycle(lifecycle)
	rec.UpdatedAt = s.now()
	return s.versions.Update(rec.ID, rec)
}

// resolveScope 解析路径上的 repo / scope（不存在时已写错误响应）。
func (s *Service) resolveScope(w http.ResponseWriter, r *http.Request) (*Repo, *Scope, bool) {
	repoRec, err := s.findRepo(r.PathValue("repo"))
	if err != nil {
		writeStorageError(w, err, "仓库不存在")
		return nil, nil, false
	}
	scopeRec, err := s.findScope(repoRec.Name, r.PathValue("scope"))
	if err != nil {
		writeStorageError(w, err, "scope 不存在")
		return nil, nil, false
	}
	return repoRec, scopeRec, true
}

func (s *Service) findRepo(name string) (*Repo, error) {
	items, err := s.repos.List()
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.Name == name {
			normalizeRepo(it)
			return it, nil
		}
	}
	return nil, storage.ErrNotFound
}

func (s *Service) findScope(repoName, name string) (*Scope, error) {
	items, err := s.scopes.List()
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.Repo == repoName && it.Name == name {
			return it, nil
		}
	}
	return nil, storage.ErrNotFound
}

// findScopeByPackage 按 (language, package) 查找占用该包名的 scope（excludeID 非空时排除自身）。
// 唯一性按 language 收窄：不同语言允许同名（如 npm / crates / PyPI 的 quanttide-core）。
func (s *Service) findScopeByPackage(pkg, language, excludeID string) (*Scope, error) {
	items, err := s.scopes.List()
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.Package == pkg && it.Language == language && it.ID != excludeID {
			return it, nil
		}
	}
	return nil, storage.ErrNotFound
}

func (s *Service) findVersion(repoName, scopeName, version string) (*Version, error) {
	items, err := s.versions.List()
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.Repo == repoName && it.Scope == scopeName && it.Version == version {
			return it, nil
		}
	}
	return nil, storage.ErrNotFound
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
