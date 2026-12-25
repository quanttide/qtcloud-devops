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
)

// Collection 是发布记录在 storage 中的集合名（键：releases/<id>.json）。
const Collection = "releases"

// Service 是发布记录的读写与生命周期流转服务。
type Service struct {
	repo *repo.Collection[Release]
	now  func() time.Time
}

// NewService 构造服务，记录存于 storage 的 releases 集合。
func NewService(st storage.Storage) *Service {
	return &Service{
		repo: repo.NewCollection[Release](st, Collection),
		now:  func() time.Time { return time.Now().UTC() },
	}
}

// Register 在 mux 上挂载发布记录路由（路径直挂，不带 /api 前缀）：
//
//	GET  /releases                列出发布记录（?scope=&status=）
//	POST /releases                记录一条发布（默认 staged）
//	GET  /releases/{id}           单条发布记录
//	POST /releases/{id}/publish   Staged → Published
//	POST /releases/{id}/retire    Published → Retired
func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /releases", s.handleList)
	mux.HandleFunc("POST /releases", s.handleCreate)
	mux.HandleFunc("GET /releases/{id}", s.handleGet)
	mux.HandleFunc("POST /releases/{id}/publish", s.handlePublish)
	mux.HandleFunc("POST /releases/{id}/retire", s.handleRetire)
}

// createRequest 是 POST /releases 的请求体。
type createRequest struct {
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
	if !ValidateVersion(req.Version) {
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
	existing, err := s.repo.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	for _, rec := range existing {
		if rec.Version == req.Version {
			writeError(w, http.StatusConflict, "conflict",
				fmt.Sprintf("版本 %s 已存在（id: %s）", req.Version, rec.ID))
			return
		}
	}
	now := s.now()
	record := Release{
		Scope:      ScopeOf(req.Version),
		Version:    req.Version,
		Prerelease: IsPrerelease(req.Version),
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
	scope := strings.TrimSpace(r.URL.Query().Get("scope"))
	status := Status(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && !status.Valid() {
		writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("未知状态: %s", status))
		return
	}
	out := make([]*Release, 0, len(items))
	for _, rec := range items {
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
	rec.Status = to
	rec.UpdatedAt = s.now()
	updated, err := s.repo.Update(id, rec)
	if err != nil {
		writeRepoError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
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
