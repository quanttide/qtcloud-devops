package revision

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
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/routes"
)

// Service 是版本修订登记的读写服务。
type Service struct {
	revisions *repo.Collection[Revision]
	registry  *registry.Service
	now       func() time.Time
}

// NewService 构造服务，修订登记存于 storage 的 revisions 集合。
func NewService(st storage.Storage) *Service {
	return &Service{
		revisions: repo.NewCollection[Revision](st, Collection),
		registry:  registry.NewService(st),
		now:       func() time.Time { return time.Now().UTC() },
	}
}

// Routes 返回修订登记路由表（ApiName / 方法 / 路径 / 查询参数 / 处理函数，与 GET /routes 同源）：
//
//	GET    /repos/{repo}/scopes/{scope}/revisions                  列出 scope 下所有版本的 revision
//	GET    /repos/{repo}/scopes/{scope}/versions/{version}/revision 读取版本 revision
//	PUT    /repos/{repo}/scopes/{scope}/versions/{version}/revision 上报 / 覆盖登记（幂等 upsert）
//	DELETE /repos/{repo}/scopes/{scope}/versions/{version}/revision 删除版本 revision
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-repo-scope-revisions", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/revisions", Handler: s.handleList},
		{Name: "qtcloud-devops-repo-scope-version-revision", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/revision", Handler: s.handleGet},
		{Name: "qtcloud-devops-repo-scope-version-revision-put", Method: "PUT", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/revision", Handler: s.handlePut},
		{Name: "qtcloud-devops-repo-scope-version-revision-delete", Method: "DELETE", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/revision", Handler: s.handleDelete},
	}
}

// Register 在 mux 上挂载修订登记路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

// putRequest 是 PUT .../revision 的请求体（整份登记）。
type putRequest struct {
	Notes      string     `json:"notes"`
	Scopes     []ScopeRef `json:"scopes"`
	ReportedBy string     `json:"reported_by"`
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	all, err := s.revisions.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	out := make([]Revision, 0)
	for _, rev := range all {
		if rev.Repo == repoName && rev.Scope == scopeName {
			if rev.Scopes == nil {
				rev.Scopes = []ScopeRef{}
			}
			out = append(out, *rev)
		}
	}
	slices.SortFunc(out, func(a, b Revision) int { return strings.Compare(a.Version, b.Version) })
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	rev, ok := s.requireRevision(w, repoName, scopeName, version)
	if !ok {
		return
	}
	if rev.Scopes == nil {
		rev.Scopes = []ScopeRef{}
	}
	httpx.WriteJSON(w, http.StatusOK, rev)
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
	scopes, err := normalizeScopes(req.Scopes)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	notes := strings.TrimSpace(req.Notes)
	reportedBy := auth.ReportedByFromRequest(r, req.ReportedBy)
	now := s.now()

	existing, err := s.findRevision(repoName, scopeName, version)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	if errors.Is(err, storage.ErrNotFound) {
		rec := Revision{
			Repo:       repoName,
			Scope:      scopeName,
			Version:    version,
			Prerelease: registry.IsPrerelease(version),
			Notes:      notes,
			Scopes:     scopes,
			ReportedBy: reportedBy,
			ReportedAt: now,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		created, err := s.revisions.Create(&rec)
		if err != nil {
			writeInternalError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, created)
		return
	}
	// 整份替换：未提供的可选字段按清空处理；保留 id / created_at。
	existing.Prerelease = registry.IsPrerelease(version)
	existing.Notes = notes
	existing.Scopes = scopes
	existing.ReportedBy = reportedBy
	existing.ReportedAt = now
	existing.UpdatedAt = now
	updated, err := s.revisions.Update(existing.ID, existing)
	if err != nil {
		writeStorageError(w, err, "revision 不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	rev, ok := s.requireRevision(w, repoName, scopeName, version)
	if !ok {
		return
	}
	if err := s.revisions.Delete(rev.ID); err != nil {
		writeStorageError(w, err, "revision 不存在")
		return
	}
	w.WriteHeader(http.StatusNoContent)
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

// Find 按 (repo, scope, version) 查找修订登记；不存在返回 storage.ErrNotFound。
func (s *Service) Find(repoName, scopeName, version string) (*Revision, error) {
	return s.findRevision(repoName, scopeName, version)
}

// findRevision 按 (repo, scope, version) 查找修订登记；不存在返回 storage.ErrNotFound。
func (s *Service) findRevision(repoName, scopeName, version string) (*Revision, error) {
	all, err := s.revisions.List()
	if err != nil {
		return nil, err
	}
	for _, rev := range all {
		if rev.Repo == repoName && rev.Scope == scopeName && rev.Version == version {
			return rev, nil
		}
	}
	return nil, storage.ErrNotFound
}

// requireRevision 读取路径对应版本的 revision；不存在时已写 404。
func (s *Service) requireRevision(w http.ResponseWriter, repoName, scopeName, version string) (*Revision, bool) {
	rev, err := s.findRevision(repoName, scopeName, version)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found",
				fmt.Sprintf("版本 %s 的 revision 不存在", version))
			return nil, false
		}
		writeInternalError(w, err)
		return nil, false
	}
	return rev, true
}

// normalizeScopes 校验并规范化 scope 对位条目：scope 合法且不重复，version 可省略但提供时须合法。
func normalizeScopes(scopes []ScopeRef) ([]ScopeRef, error) {
	out := make([]ScopeRef, 0, len(scopes))
	seen := make(map[string]struct{}, len(scopes))
	for i, ref := range scopes {
		name := strings.TrimSpace(ref.Scope)
		if !registry.ValidName(name) {
			return nil, fmt.Errorf("第 %d 个 scope 对位：scope 非法: %s", i+1, ref.Scope)
		}
		if _, dup := seen[name]; dup {
			return nil, fmt.Errorf("第 %d 个 scope 对位：scope 重复: %s", i+1, name)
		}
		seen[name] = struct{}{}
		ver := strings.TrimSpace(ref.Version)
		if ver != "" && !registry.ValidateVersion(ver) {
			return nil, fmt.Errorf("第 %d 个 scope 对位：版本号格式错误: %s", i+1, ref.Version)
		}
		out = append(out, ScopeRef{Scope: name, Version: ver})
	}
	return out, nil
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
