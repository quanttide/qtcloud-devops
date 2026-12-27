package usecase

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

// Service 是用例登记的读写服务。
type Service struct {
	useCases *repo.Collection[UseCase]
	registry *registry.Service
	now      func() time.Time
}

// NewService 构造服务，用例登记存于 storage 的 use_cases 集合。
func NewService(st storage.Storage) *Service {
	return &Service{
		useCases: repo.NewCollection[UseCase](st, Collection),
		registry: registry.NewService(st),
		now:      func() time.Time { return time.Now().UTC() },
	}
}

// Routes 返回用例路由表（ApiName / 方法 / 路径 / 查询参数 / 处理函数，与 GET /routes 同源）：
//
//	GET    /repos/{repo}/scopes/{scope}/use-cases                    列出 scope 下所有版本的 use case
//	GET    /repos/{repo}/scopes/{scope}/versions/{version}/use-case 读取版本 use case
//	PUT    /repos/{repo}/scopes/{scope}/versions/{version}/use-case 上报 / 覆盖登记（幂等 upsert）
//	DELETE /repos/{repo}/scopes/{scope}/versions/{version}/use-case 删除版本 use case
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-repo-scope-use-cases", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/use-cases", Handler: s.handleList},
		{Name: "qtcloud-devops-repo-scope-version-use-case", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/use-case", Handler: s.handleGet},
		{Name: "qtcloud-devops-repo-scope-version-use-case-put", Method: "PUT", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/use-case", Handler: s.handlePut},
		{Name: "qtcloud-devops-repo-scope-version-use-case-delete", Method: "DELETE", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/use-case", Handler: s.handleDelete},
	}
}

// Register 在 mux 上挂载用例路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

// putRequest 是 PUT .../use-case 的请求体（整份登记）。
type putRequest struct {
	Cases      []UseCaseItem `json:"cases"`
	ReportedBy string        `json:"reported_by"`
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	all, err := s.useCases.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	out := make([]UseCaseResponse, 0)
	for _, tc := range all {
		if tc.Repo == repoName && tc.Scope == scopeName {
			out = append(out, tc.response())
		}
	}
	slices.SortFunc(out, func(a, b UseCaseResponse) int { return strings.Compare(a.Version, b.Version) })
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	tc, ok := s.requireUseCase(w, repoName, scopeName, version)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, tc.response())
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
	cases, err := normalizeCases(req.Cases)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	reportedBy := auth.ReportedByFromRequest(r, req.ReportedBy)
	now := s.now()

	existing, err := s.findUseCase(repoName, scopeName, version)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	if errors.Is(err, storage.ErrNotFound) {
		rec := UseCase{
			Repo:       repoName,
			Scope:      scopeName,
			Version:    version,
			Prerelease: registry.IsPrerelease(version),
			Cases:      cases,
			ReportedBy: reportedBy,
			ReportedAt: now,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		created, err := s.useCases.Create(&rec)
		if err != nil {
			writeInternalError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, created.response())
		return
	}
	// 整份替换：未提供的可选字段按清空处理；保留 id / created_at。
	existing.Prerelease = registry.IsPrerelease(version)
	existing.Cases = cases
	existing.ReportedBy = reportedBy
	existing.ReportedAt = now
	existing.UpdatedAt = now
	updated, err := s.useCases.Update(existing.ID, existing)
	if err != nil {
		writeStorageError(w, err, "use case 不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated.response())
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	tc, ok := s.requireUseCase(w, repoName, scopeName, version)
	if !ok {
		return
	}
	if err := s.useCases.Delete(tc.ID); err != nil {
		writeStorageError(w, err, "use case 不存在")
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

// Find 按 (repo, scope, version) 查找用例登记；不存在返回 storage.ErrNotFound。
func (s *Service) Find(repoName, scopeName, version string) (*UseCase, error) {
	return s.findUseCase(repoName, scopeName, version)
}

// findUseCase 按 (repo, scope, version) 查找用例登记；不存在返回 storage.ErrNotFound。
func (s *Service) findUseCase(repoName, scopeName, version string) (*UseCase, error) {
	all, err := s.useCases.List()
	if err != nil {
		return nil, err
	}
	for _, tc := range all {
		if tc.Repo == repoName && tc.Scope == scopeName && tc.Version == version {
			return tc, nil
		}
	}
	return nil, storage.ErrNotFound
}

// requireUseCase 读取路径对应版本的 use case；不存在时已写 404。
func (s *Service) requireUseCase(w http.ResponseWriter, repoName, scopeName, version string) (*UseCase, bool) {
	tc, err := s.findUseCase(repoName, scopeName, version)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found",
				fmt.Sprintf("版本 %s 的 use case 不存在", version))
			return nil, false
		}
		writeInternalError(w, err)
		return nil, false
	}
	return tc, true
}

// normalizeCases 校验并规范化用例条目：key / title 去空白后非空，key 不重复，status 合法。
func normalizeCases(cases []UseCaseItem) ([]UseCaseItem, error) {
	out := make([]UseCaseItem, 0, len(cases))
	seen := make(map[string]struct{}, len(cases))
	for i, c := range cases {
		key := strings.TrimSpace(c.Key)
		if key == "" {
			return nil, fmt.Errorf("第 %d 个用例: key 不能为空", i+1)
		}
		if _, dup := seen[key]; dup {
			return nil, fmt.Errorf("第 %d 个用例: key 重复: %s", i+1, key)
		}
		seen[key] = struct{}{}
		title := strings.TrimSpace(c.Title)
		if title == "" {
			return nil, fmt.Errorf("第 %d 个用例: title 不能为空", i+1)
		}
		status := strings.TrimSpace(c.Status)
		if status == "" {
			status = StatusPlanned
		}
		if !ValidStatus(status) {
			return nil, fmt.Errorf("第 %d 个用例: status 非法: %s", i+1, c.Status)
		}
		out = append(out, UseCaseItem{
			Key:      key,
			Title:    title,
			Status:   status,
			Evidence: strings.TrimSpace(c.Evidence),
		})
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
