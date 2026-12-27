package artifact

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

// Service 是构建制品登记的读写服务。
type Service struct {
	artifacts *repo.Collection[Artifact]
	registry  *registry.Service
	now       func() time.Time
}

// NewService 构造服务，构建制品登记存于 storage 的 artifacts 集合。
func NewService(st storage.Storage) *Service {
	return &Service{
		artifacts: repo.NewCollection[Artifact](st, Collection),
		registry:  registry.NewService(st),
		now:       func() time.Time { return time.Now().UTC() },
	}
}

// Routes 返回构建制品路由表（ApiName / 方法 / 路径 / 查询参数 / 处理函数，与 GET /routes 同源）：
//
//	GET    /repos/{repo}/scopes/{scope}/artifacts                   列出 scope 下所有版本的 artifact
//	GET    /repos/{repo}/scopes/{scope}/versions/{version}/artifact 读取版本 artifact
//	PUT    /repos/{repo}/scopes/{scope}/versions/{version}/artifact 上报 / 覆盖登记（幂等 upsert）
//	DELETE /repos/{repo}/scopes/{scope}/versions/{version}/artifact 删除版本 artifact
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-repo-scope-artifacts", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/artifacts", Handler: s.handleList},
		{Name: "qtcloud-devops-repo-scope-version-artifact", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/artifact", Handler: s.handleGet},
		{Name: "qtcloud-devops-repo-scope-version-artifact-put", Method: "PUT", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/artifact", Handler: s.handlePut},
		{Name: "qtcloud-devops-repo-scope-version-artifact-delete", Method: "DELETE", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/artifact", Handler: s.handleDelete},
	}
}

// Register 在 mux 上挂载构建制品路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

// putRequest 是 PUT .../artifact 的请求体（整份登记）。
type putRequest struct {
	Artifacts  []Item `json:"artifacts"`
	ReportedBy string `json:"reported_by"`
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	all, err := s.artifacts.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	out := make([]Artifact, 0)
	for _, a := range all {
		if a.Repo == repoName && a.Scope == scopeName {
			if a.Artifacts == nil {
				a.Artifacts = []Item{}
			}
			out = append(out, *a)
		}
	}
	slices.SortFunc(out, func(a, b Artifact) int { return strings.Compare(a.Version, b.Version) })
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	rec, ok := s.requireArtifact(w, repoName, scopeName, version)
	if !ok {
		return
	}
	if rec.Artifacts == nil {
		rec.Artifacts = []Item{}
	}
	httpx.WriteJSON(w, http.StatusOK, rec)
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
	items, err := normalizeArtifacts(req.Artifacts)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	reportedBy := auth.ReportedByFromRequest(r, req.ReportedBy)
	now := s.now()

	existing, err := s.findArtifact(repoName, scopeName, version)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	if errors.Is(err, storage.ErrNotFound) {
		rec := Artifact{
			Repo:       repoName,
			Scope:      scopeName,
			Version:    version,
			Prerelease: registry.IsPrerelease(version),
			Artifacts:  items,
			ReportedBy: reportedBy,
			ReportedAt: now,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		created, err := s.artifacts.Create(&rec)
		if err != nil {
			writeInternalError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, created)
		return
	}
	// 整份替换：未提供的可选字段按清空处理；保留 id / created_at。
	existing.Prerelease = registry.IsPrerelease(version)
	existing.Artifacts = items
	existing.ReportedBy = reportedBy
	existing.ReportedAt = now
	existing.UpdatedAt = now
	updated, err := s.artifacts.Update(existing.ID, existing)
	if err != nil {
		writeStorageError(w, err, "artifact 不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	rec, ok := s.requireArtifact(w, repoName, scopeName, version)
	if !ok {
		return
	}
	if err := s.artifacts.Delete(rec.ID); err != nil {
		writeStorageError(w, err, "artifact 不存在")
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

// Find 按 (repo, scope, version) 查找构建制品登记；不存在返回 storage.ErrNotFound。
func (s *Service) Find(repoName, scopeName, version string) (*Artifact, error) {
	return s.findArtifact(repoName, scopeName, version)
}

// findArtifact 按 (repo, scope, version) 查找构建制品登记；不存在返回 storage.ErrNotFound。
func (s *Service) findArtifact(repoName, scopeName, version string) (*Artifact, error) {
	all, err := s.artifacts.List()
	if err != nil {
		return nil, err
	}
	for _, a := range all {
		if a.Repo == repoName && a.Scope == scopeName && a.Version == version {
			return a, nil
		}
	}
	return nil, storage.ErrNotFound
}

// requireArtifact 读取路径对应版本的 artifact；不存在时已写 404。
func (s *Service) requireArtifact(w http.ResponseWriter, repoName, scopeName, version string) (*Artifact, bool) {
	rec, err := s.findArtifact(repoName, scopeName, version)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found",
				fmt.Sprintf("版本 %s 的 artifact 不存在", version))
			return nil, false
		}
		writeInternalError(w, err)
		return nil, false
	}
	return rec, true
}

// normalizeArtifacts 校验并规范化制品条目：name / digest 去空白后非空，name 不重复，size 非负。
func normalizeArtifacts(items []Item) ([]Item, error) {
	out := make([]Item, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for i, it := range items {
		name := strings.TrimSpace(it.Name)
		if name == "" {
			return nil, fmt.Errorf("第 %d 个制品: name 不能为空", i+1)
		}
		if _, dup := seen[name]; dup {
			return nil, fmt.Errorf("第 %d 个制品: name 重复: %s", i+1, name)
		}
		seen[name] = struct{}{}
		digest := strings.TrimSpace(it.Digest)
		if digest == "" {
			return nil, fmt.Errorf("第 %d 个制品: digest 不能为空", i+1)
		}
		var size *int64
		if it.Size != nil {
			if *it.Size < 0 {
				return nil, fmt.Errorf("第 %d 个制品: size 不能为负", i+1)
			}
			v := *it.Size
			size = &v
		}
		out = append(out, Item{
			Name:     name,
			Kind:     strings.TrimSpace(it.Kind),
			Digest:   digest,
			Location: strings.TrimSpace(it.Location),
			Size:     size,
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
