package release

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
	"github.com/quanttide/qtcloud-devops/provider/internal/versiontag"
)

// Collection 是发布记录在 storage 中的集合名（键：releases/<id>.json）。
const Collection = "releases"

// Service 是发布记录的读写与生命周期流转服务。
type Service struct {
	repo     *repo.Collection[Release]
	registry *registry.Service
	now      func() time.Time
}

// NewService 构造服务，记录存于 storage 的 releases 集合。
func NewService(st storage.Storage) *Service {
	return &Service{
		repo:     repo.NewCollection[Release](st, Collection),
		registry: registry.NewService(st),
		now:      func() time.Time { return time.Now().UTC() },
	}
}

// Routes 返回发布记录路由表（ApiName / 方法 / 路径 / 查询参数 / 处理函数，与 GET /routes 同源）：
//
//	GET  /releases                列出发布记录（?repo=&scope=&status=）
//	POST /releases                记录一条发布（默认 staged）
//	GET  /releases/{id}           单条发布记录
//	POST /releases/{id}/publish   Staged → Published
//	POST /releases/{id}/retire    Published → Retired
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-releases", Method: "GET", Path: "/releases", Query: []string{"repo", "scope", "status"}, Handler: s.handleList},
		{Name: "qtcloud-devops-releases-post", Method: "POST", Path: "/releases", Handler: s.handleCreate},
		{Name: "qtcloud-devops-release", Method: "GET", Path: "/releases/{id}", Handler: s.handleGet},
		{Name: "qtcloud-devops-release-publish", Method: "POST", Path: "/releases/{id}/publish", Handler: s.handlePublish},
		{Name: "qtcloud-devops-release-retire", Method: "POST", Path: "/releases/{id}/retire", Handler: s.handleRetire},
	}
}

// Register 在 mux 上挂载发布记录路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

// createRequest 是 POST /releases 的请求体。
type createRequest struct {
	Repo    string `json:"repo"`
	Version string `json:"version"`
	Notes   string `json:"notes"`
	// Status 可省略（默认 staged）；正式版可直发 published，retired 只能由流转得到。
	Status Status `json:"status"`
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体不是合法 JSON")
		return
	}
	if !versiontag.Validate(req.Version) {
		writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("版本号格式错误: %s", req.Version))
		return
	}
	status := req.Status
	if status == "" {
		status = StatusStaged
	}
	if status != StatusStaged && status != StatusPublished {
		writeError(w, http.StatusBadRequest, "invalid_request",
			fmt.Sprintf("创建时状态只能是 %s 或 %s: %s", StatusStaged, StatusPublished, status))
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
	repoRec, err := s.registry.FindRepo(repoName)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", fmt.Sprintf("仓库 %s 不存在", repoName))
			return
		}
		writeInternalError(w, err)
		return
	}
	existing, err := s.repo.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	for _, rec := range existing {
		if normalizeRepo(rec.Repo) == repoRec.Name && rec.Version == req.Version {
			writeError(w, http.StatusConflict, "conflict",
				fmt.Sprintf("版本 %s 已存在（repo: %s, id: %s）", req.Version, repoRec.Name, rec.ID))
			return
		}
	}
	now := s.now()
	record := Release{
		Repo:       repoRec.Name,
		Scope:      versiontag.ScopeOf(req.Version, repoRec.DefaultScope),
		Version:    req.Version,
		Prerelease: versiontag.IsPrerelease(req.Version),
		Status:     status,
		Notes:      req.Notes,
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
	items, err := s.repo.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	repoFilter := strings.TrimSpace(r.URL.Query().Get("repo"))
	scope := strings.TrimSpace(r.URL.Query().Get("scope"))
	status := Status(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && !status.Valid() {
		writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("未知状态: %s", status))
		return
	}
	out := make([]*Release, 0, len(items))
	for _, rec := range items {
		rec.Repo = normalizeRepo(rec.Repo)
		if repoFilter != "" && rec.Repo != repoFilter {
			continue
		}
		if scope != "" && rec.Scope != scope {
			continue
		}
		if status != "" && rec.Status != status {
			continue
		}
		out = append(out, rec)
	}
	// 新的在前；同一时刻按版本号升序，保证输出稳定。
	slices.SortFunc(out, func(a, b *Release) int {
		if !a.CreatedAt.Equal(b.CreatedAt) {
			if a.CreatedAt.After(b.CreatedAt) {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Version, b.Version)
	})
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	rec, err := s.repo.Get(r.PathValue("id"))
	if err != nil {
		writeRepoError(w, err)
		return
	}
	rec.Repo = normalizeRepo(rec.Repo)
	httpx.WriteJSON(w, http.StatusOK, rec)
}

func (s *Service) handlePublish(w http.ResponseWriter, r *http.Request) {
	s.transition(w, r, StatusStaged, StatusPublished)
}

func (s *Service) handleRetire(w http.ResponseWriter, r *http.Request) {
	s.transition(w, r, StatusPublished, StatusRetired)
}

// transition 校验并执行一次生命周期流转：只有 from 状态才允许转到 to。
func (s *Service) transition(w http.ResponseWriter, r *http.Request, from, to Status) {
	id := r.PathValue("id")
	rec, err := s.repo.Get(id)
	if err != nil {
		writeRepoError(w, err)
		return
	}
	if rec.Status != from {
		writeError(w, http.StatusConflict, "conflict",
			fmt.Sprintf("版本 %s 不处于 %s 状态（当前: %s）", rec.Version, from, rec.Status))
		return
	}
	rec.Repo = normalizeRepo(rec.Repo)
	rec.Status = to
	rec.UpdatedAt = s.now()
	updated, err := s.repo.Update(id, rec)
	if err != nil {
		writeRepoError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

// normalizeRepo 归一化存量发布记录：缺少 repo 时按 DefaultRepo 读取。
func normalizeRepo(repo string) string {
	if trimmed := strings.TrimSpace(repo); trimmed != "" {
		return trimmed
	}
	return DefaultRepo
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	httpx.WriteError(w, httpx.Nested, status, code, message)
}

func writeRepoError(w http.ResponseWriter, err error) {
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "发布记录不存在")
		return
	}
	writeInternalError(w, err)
}

func writeInternalError(w http.ResponseWriter, err error) {
	writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
}
