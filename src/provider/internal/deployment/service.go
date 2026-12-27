package deployment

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

// Service 是部署登记的读写服务。
type Service struct {
	deployments *repo.Collection[Deployment]
	registry    *registry.Service
	now         func() time.Time
}

// NewService 构造服务，部署登记存于 storage 的 deployments 集合。
func NewService(st storage.Storage) *Service {
	return &Service{
		deployments: repo.NewCollection[Deployment](st, Collection),
		registry:    registry.NewService(st),
		now:         func() time.Time { return time.Now().UTC() },
	}
}

// Routes 返回部署登记路由表（ApiName / 方法 / 路径 / 查询参数 / 处理函数，与 GET /routes 同源）：
//
//	GET    /repos/{repo}/scopes/{scope}/deployments                    列出 scope 下所有版本的 deployment
//	GET    /repos/{repo}/scopes/{scope}/versions/{version}/deployment   读取版本 deployment
//	PUT    /repos/{repo}/scopes/{scope}/versions/{version}/deployment   上报 / 覆盖登记（幂等 upsert）
//	DELETE /repos/{repo}/scopes/{scope}/versions/{version}/deployment   删除版本 deployment
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-repo-scope-deployments", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/deployments", Handler: s.handleList},
		{Name: "qtcloud-devops-repo-scope-version-deployment", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/deployment", Handler: s.handleGet},
		{Name: "qtcloud-devops-repo-scope-version-deployment-put", Method: "PUT", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/deployment", Handler: s.handlePut},
		{Name: "qtcloud-devops-repo-scope-version-deployment-delete", Method: "DELETE", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/deployment", Handler: s.handleDelete},
	}
}

// Register 在 mux 上挂载部署登记路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

// putRequest 是 PUT .../deployment 的请求体（整份登记）。
type putRequest struct {
	Targets   []targetRequest `json:"targets"`
	UpdatedBy string          `json:"updated_by"`
}

// targetRequest 是请求体里的部署目标；deployed_at 以 RFC3339 字符串提供。
type targetRequest struct {
	Name        string `json:"name"`
	Environment string `json:"environment"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	Endpoint    string `json:"endpoint"`
	Artifact    string `json:"artifact"`
	Evidence    string `json:"evidence"`
	DeployedAt  string `json:"deployed_at"`
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	all, err := s.deployments.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	out := make([]DeploymentResponse, 0)
	for _, d := range all {
		if d.Repo == repoName && d.Scope == scopeName {
			out = append(out, d.response())
		}
	}
	slices.SortFunc(out, func(a, b DeploymentResponse) int { return strings.Compare(a.Version, b.Version) })
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	d, ok := s.requireDeployment(w, repoName, scopeName, version)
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
	targets, err := normalizeTargets(req.Targets)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	updatedBy := strings.TrimSpace(req.UpdatedBy)
	now := s.now()

	existing, err := s.findDeployment(repoName, scopeName, version)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	if errors.Is(err, storage.ErrNotFound) {
		rec := Deployment{
			Repo:       repoName,
			Scope:      scopeName,
			Version:    version,
			Prerelease: registry.IsPrerelease(version),
			Targets:    targets,
			CreatedBy:  updatedBy,
			CreatedAt:  now,
			UpdatedBy:  updatedBy,
			UpdatedAt:  now,
		}
		created, err := s.deployments.Create(&rec)
		if err != nil {
			writeInternalError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, created.response())
		return
	}
	// 整份替换：未提供的可选字段按清空处理；保留 id / created_at / created_by。
	existing.Prerelease = registry.IsPrerelease(version)
	existing.Targets = targets
	existing.UpdatedBy = updatedBy
	existing.UpdatedAt = now
	updated, err := s.deployments.Update(existing.ID, existing)
	if err != nil {
		writeStorageError(w, err, "deployment 不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated.response())
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	d, ok := s.requireDeployment(w, repoName, scopeName, version)
	if !ok {
		return
	}
	if err := s.deployments.Delete(d.ID); err != nil {
		writeStorageError(w, err, "deployment 不存在")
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

// Find 按 (repo, scope, version) 查找部署登记；不存在返回 storage.ErrNotFound。
func (s *Service) Find(repoName, scopeName, version string) (*Deployment, error) {
	return s.findDeployment(repoName, scopeName, version)
}

// ListAll 返回全部部署登记（未排序；调用方按需排序）。
func (s *Service) ListAll() ([]*Deployment, error) {
	return s.deployments.List()
}

// findDeployment 按 (repo, scope, version) 查找部署登记；不存在返回 storage.ErrNotFound。
func (s *Service) findDeployment(repoName, scopeName, version string) (*Deployment, error) {
	all, err := s.deployments.List()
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

// requireDeployment 读取路径对应版本的 deployment；不存在时已写 404。
func (s *Service) requireDeployment(w http.ResponseWriter, repoName, scopeName, version string) (*Deployment, bool) {
	d, err := s.findDeployment(repoName, scopeName, version)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found",
				fmt.Sprintf("版本 %s 的 deployment 不存在", version))
			return nil, false
		}
		writeInternalError(w, err)
		return nil, false
	}
	return d, true
}

// normalizeTargets 校验并规范部署目标：name 去空白后非空且不重复，status 合法
// （省略按 pending），deployed_at 为合法 RFC3339（归一化为 UTC）。
func normalizeTargets(reqs []targetRequest) ([]DeploymentTarget, error) {
	out := make([]DeploymentTarget, 0, len(reqs))
	seen := make(map[string]struct{}, len(reqs))
	for i, r := range reqs {
		name := strings.TrimSpace(r.Name)
		if name == "" {
			return nil, fmt.Errorf("第 %d 个部署目标: name 不能为空", i+1)
		}
		if _, dup := seen[name]; dup {
			return nil, fmt.Errorf("第 %d 个部署目标: name 重复: %s", i+1, name)
		}
		seen[name] = struct{}{}
		status := strings.TrimSpace(r.Status)
		if status == "" {
			status = StatusPending
		}
		if !ValidStatus(status) {
			return nil, fmt.Errorf("第 %d 个部署目标: status 非法: %s", i+1, r.Status)
		}
		var deployedAt *time.Time
		if raw := strings.TrimSpace(r.DeployedAt); raw != "" {
			parsed, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil {
				return nil, fmt.Errorf("第 %d 个部署目标: deployed_at 不是合法 RFC3339 时间: %s", i+1, r.DeployedAt)
			}
			utc := parsed.UTC()
			deployedAt = &utc
		}
		out = append(out, DeploymentTarget{
			Name:        name,
			Environment: strings.TrimSpace(r.Environment),
			Kind:        strings.TrimSpace(r.Kind),
			Status:      status,
			Endpoint:    strings.TrimSpace(r.Endpoint),
			Artifact:    strings.TrimSpace(r.Artifact),
			Evidence:    strings.TrimSpace(r.Evidence),
			DeployedAt:  deployedAt,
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
