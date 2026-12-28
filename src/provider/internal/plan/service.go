package plan

import (
	"context"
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
	"github.com/quanttide/qtcloud-devops/provider/internal/llm"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/routes"
	"github.com/quanttide/qtcloud-devops/provider/internal/usecase"
)

// LLMClient 是 ROADMAP/TODO Markdown 导出/导入使用的 LLM 客户端接口。
type LLMClient interface {
	Configured() bool
	Complete(ctx context.Context, messages []llm.Message, opts llm.Options) (string, error)
}

// Options 是 plan 服务的可选依赖：LLM 客户端与按路由鉴权校验器。
type Options struct {
	LLM      LLMClient
	Verifier auth.Verifier
}

// Service 是版本规划的读写服务。
type Service struct {
	plans     *repo.Collection[Plan]
	registry  *registry.Service
	useCases  *usecase.Service
	llmClient LLMClient
	verifier  auth.Verifier
	now       func() time.Time
}

// NewService 构造服务，规划存于 storage 的 plans 集合；options 提供 LLM 与鉴权校验器。
func NewService(st storage.Storage, options ...Options) *Service {
	var opt Options
	if len(options) > 0 {
		opt = options[0]
	}
	return &Service{
		plans:     repo.NewCollection[Plan](st, Collection),
		registry:  registry.NewService(st),
		useCases:  usecase.NewService(st),
		llmClient: opt.LLM,
		verifier:  opt.Verifier,
		now:       func() time.Time { return time.Now().UTC() },
	}
}

// Routes 返回版本规划路由表（ApiName / 方法 / 路径 / 查询参数 / 处理函数，与 GET /routes 同源）：
//
//	GET    /repos/{repo}/scopes/{scope}/plans                                   列出 scope 下所有版本的 plan
//	GET    /repos/{repo}/scopes/{scope}/versions/{version}/plan                 读取版本 plan
//	POST   /repos/{repo}/scopes/{scope}/versions/{version}/plan                 创建版本 plan
//	DELETE /repos/{repo}/scopes/{scope}/versions/{version}/plan                 删除版本 plan
//	POST   /repos/{repo}/scopes/{scope}/versions/{version}/plan/items           新增条目
//	PATCH  /repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id} 修改条目
//	DELETE /repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id} 删除条目
//	POST   /repos/{repo}/scopes/{scope}/versions/{version}/plan/clean           清理已完成条目
//	GET    /repos/{repo}/scopes/{scope}/roadmap                                导出 ROADMAP Markdown（正式版本计划）
//	PUT    /repos/{repo}/scopes/{scope}/roadmap                                读取 ROADMAP Markdown（LLM 解析并导入正式版本计划）
//	GET    /repos/{repo}/scopes/{scope}/versions/{version}/todo               导出 TODO Markdown（该正式版下预发布版本计划）
//	PUT    /repos/{repo}/scopes/{scope}/versions/{version}/todo               读取 TODO Markdown（LLM 解析并导入该正式版下预发布版本计划）
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-repo-scope-plans", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/plans", Handler: s.handleListPlans},
		{Name: "qtcloud-devops-repo-scope-version-plan", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/plan", Handler: s.handleGetPlan},
		{Name: "qtcloud-devops-repo-scope-version-plan-post", Method: "POST", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/plan", Handler: s.handleCreatePlan},
		{Name: "qtcloud-devops-repo-scope-version-plan-delete", Method: "DELETE", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/plan", Handler: s.handleDeletePlan},
		{Name: "qtcloud-devops-repo-scope-version-plan-items-post", Method: "POST", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/plan/items", Handler: s.handleCreateItem},
		{Name: "qtcloud-devops-repo-scope-version-plan-item-patch", Method: "PATCH", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}", Handler: s.handlePatchItem},
		{Name: "qtcloud-devops-repo-scope-version-plan-item-delete", Method: "DELETE", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}", Handler: s.handleDeleteItem},
		{Name: "qtcloud-devops-repo-scope-version-plan-clean", Method: "POST", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/plan/clean", Handler: s.handleClean},
		{Name: "qtcloud-devops-repo-scope-roadmap", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/roadmap", Query: []string{"format"}, Handler: s.handleRoadmapExport},
		{Name: "qtcloud-devops-repo-scope-roadmap-put", Method: "PUT", Path: "/repos/{repo}/scopes/{scope}/roadmap", Handler: s.handleRoadmapImport},
		{Name: "qtcloud-devops-repo-scope-version-todo", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/todo", Query: []string{"format"}, Handler: s.handleTodoExport},
		{Name: "qtcloud-devops-repo-scope-version-todo-put", Method: "PUT", Path: "/repos/{repo}/scopes/{scope}/versions/{version}/todo", Handler: s.handleTodoImport},
	}
}

// Register 在 mux 上挂载版本规划路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

// createPlanRequest 是 POST .../plan 的请求体。
type createPlanRequest struct {
	Items []itemInput `json:"items"`
}

// itemInput 是 POST .../plan/items 与 POST .../plan 内条目的请求体（title/category/use_case_keys/done）。
type itemInput struct {
	Title       string   `json:"title"`
	Category    string   `json:"category"`
	UseCaseKeys []string `json:"use_case_keys"`
	Done        bool     `json:"done"`
}

// patchItemRequest 是 PATCH .../plan/items/{item_id} 的请求体；字段按需提供。
type patchItemRequest struct {
	Title       *string   `json:"title"`
	Category    *string   `json:"category"`
	UseCaseKeys *[]string `json:"use_case_keys"`
	Done        *bool     `json:"done"`
}

func (s *Service) handleListPlans(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	all, err := s.plans.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	out := make([]PlanResponse, 0)
	for _, p := range all {
		if p.Repo == repoName && p.Scope == scopeName {
			out = append(out, p.response())
		}
	}
	slices.SortFunc(out, func(a, b PlanResponse) int { return strings.Compare(a.Version, b.Version) })
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Service) handleGetPlan(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	p, ok := s.requirePlan(w, repoName, scopeName, version)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p.response())
}

func (s *Service) handleCreatePlan(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	var req createPlanRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	now := s.now()
	items := make([]PlanItem, 0, len(req.Items))
	for i, in := range req.Items {
		title, category, err := normalizeItem(in.Title, in.Category)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request",
				fmt.Sprintf("第 %d 个条目: %v", i+1, err))
			return
		}
		keys, ok := s.normalizeUseCaseKeys(w, repoName, scopeName, in.UseCaseKeys)
		if !ok {
			return
		}
		items = append(items, PlanItem{
			ID:          storage.NewID(),
			Title:       title,
			Category:    category,
			UseCaseKeys: keys,
			Done:        in.Done,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
	}
	existing, err := s.findPlan(repoName, scopeName, version)
	if err == nil {
		writeError(w, http.StatusConflict, "conflict",
			fmt.Sprintf("版本 %s 的 plan 已存在（id: %s）", version, existing.ID))
		return
	}
	if !errors.Is(err, storage.ErrNotFound) {
		writeInternalError(w, err)
		return
	}
	rec := Plan{
		Repo:       repoName,
		Scope:      scopeName,
		Version:    version,
		Prerelease: registry.IsPrerelease(version),
		Items:      items,
		ReportedBy: reportedByFromRequest(r),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	created, err := s.plans.Create(&rec)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created.response())
}

func (s *Service) handleDeletePlan(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	p, ok := s.requirePlan(w, repoName, scopeName, version)
	if !ok {
		return
	}
	if err := s.plans.Delete(p.ID); err != nil {
		writeStorageError(w, err, "plan 不存在")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	p, ok := s.requirePlan(w, repoName, scopeName, version)
	if !ok {
		return
	}
	var req itemInput
	if !decodeJSON(w, r, &req) {
		return
	}
	title, category, err := normalizeItem(req.Title, req.Category)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	keys, ok := s.normalizeUseCaseKeys(w, repoName, scopeName, req.UseCaseKeys)
	if !ok {
		return
	}
	now := s.now()
	item := PlanItem{
		ID:          storage.NewID(),
		Title:       title,
		Category:    category,
		UseCaseKeys: keys,
		Done:        req.Done,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	p.Items = append(p.Items, item)
	p.UpdatedAt = now
	applyReportedBy(p, r)
	updated, err := s.plans.Update(p.ID, p)
	if err != nil {
		writeStorageError(w, err, "plan 不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, updated.response())
}

func (s *Service) handlePatchItem(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	p, ok := s.requirePlan(w, repoName, scopeName, version)
	if !ok {
		return
	}
	var req patchItemRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	itemID := r.PathValue("item_id")
	idx := slices.IndexFunc(p.Items, func(it PlanItem) bool { return it.ID == itemID })
	if idx < 0 {
		writeError(w, http.StatusNotFound, "not_found", fmt.Sprintf("条目 %s 不存在", itemID))
		return
	}
	item := p.Items[idx]
	changed := false
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			writeError(w, http.StatusBadRequest, "invalid_request", "title 不能为空")
			return
		}
		item.Title = title
		changed = true
	}
	if req.Category != nil {
		category := strings.TrimSpace(*req.Category)
		if category != "" && !ValidCategory(category) {
			writeError(w, http.StatusBadRequest, "invalid_request",
				fmt.Sprintf("category 非法: %s", category))
			return
		}
		item.Category = category
		changed = true
	}
	if req.Done != nil {
		item.Done = *req.Done
		changed = true
	}
	if req.UseCaseKeys != nil {
		keys, ok := s.normalizeUseCaseKeys(w, repoName, scopeName, *req.UseCaseKeys)
		if !ok {
			return
		}
		item.UseCaseKeys = keys
		changed = true
	}
	if !changed {
		httpx.WriteJSON(w, http.StatusOK, p.response())
		return
	}
	now := s.now()
	item.UpdatedAt = now
	p.Items[idx] = item
	p.UpdatedAt = now
	applyReportedBy(p, r)
	updated, err := s.plans.Update(p.ID, p)
	if err != nil {
		writeStorageError(w, err, "plan 不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated.response())
}

func (s *Service) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	p, ok := s.requirePlan(w, repoName, scopeName, version)
	if !ok {
		return
	}
	itemID := r.PathValue("item_id")
	idx := slices.IndexFunc(p.Items, func(it PlanItem) bool { return it.ID == itemID })
	if idx < 0 {
		writeError(w, http.StatusNotFound, "not_found", fmt.Sprintf("条目 %s 不存在", itemID))
		return
	}
	p.Items = slices.Delete(p.Items, idx, idx+1)
	if p.Items == nil {
		p.Items = []PlanItem{}
	}
	p.UpdatedAt = s.now()
	applyReportedBy(p, r)
	updated, err := s.plans.Update(p.ID, p)
	if err != nil {
		writeStorageError(w, err, "plan 不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated.response())
}

func (s *Service) handleClean(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	p, ok := s.requirePlan(w, repoName, scopeName, version)
	if !ok {
		return
	}
	kept := make([]PlanItem, 0, len(p.Items))
	for _, it := range p.Items {
		if !it.Done {
			kept = append(kept, it)
		}
	}
	// 没有已完成条目时原样返回（不刷新 updated_at）。
	if len(kept) == len(p.Items) {
		httpx.WriteJSON(w, http.StatusOK, p.response())
		return
	}
	p.Items = kept
	p.UpdatedAt = s.now()
	applyReportedBy(p, r)
	updated, err := s.plans.Update(p.ID, p)
	if err != nil {
		writeStorageError(w, err, "plan 不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated.response())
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

// Find 按 (repo, scope, version) 查找 plan；不存在返回 storage.ErrNotFound。
func (s *Service) Find(repoName, scopeName, version string) (*Plan, error) {
	return s.findPlan(repoName, scopeName, version)
}

// findPlan 按 (repo, scope, version) 查找 plan；不存在返回 storage.ErrNotFound。
func (s *Service) findPlan(repoName, scopeName, version string) (*Plan, error) {
	all, err := s.plans.List()
	if err != nil {
		return nil, err
	}
	for _, p := range all {
		if p.Repo == repoName && p.Scope == scopeName && p.Version == version {
			return p, nil
		}
	}
	return nil, storage.ErrNotFound
}

// requirePlan 读取路径对应版本的 plan；不存在时已写 404。
func (s *Service) requirePlan(w http.ResponseWriter, repoName, scopeName, version string) (*Plan, bool) {
	p, err := s.findPlan(repoName, scopeName, version)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found",
				fmt.Sprintf("版本 %s 的 plan 不存在", version))
			return nil, false
		}
		writeInternalError(w, err)
		return nil, false
	}
	return p, true
}

// reportedByFromRequest 从鉴权身份推导写入者；未鉴权时返回空串。
func reportedByFromRequest(r *http.Request) string {
	if id, ok := auth.IdentityFrom(r); ok {
		return id.ReportedBy()
	}
	return ""
}

// applyReportedBy 用当前登录身份刷新 plan 的最后写入者（无身份时保持原值）。
func applyReportedBy(p *Plan, r *http.Request) {
	if reportedBy := reportedByFromRequest(r); reportedBy != "" {
		p.ReportedBy = reportedBy
	}
}

// normalizeAndValidateUseCaseKeys 纯校验 use_case_keys：trim、拒绝空项、去重（保留首次出现顺序），
// 并校验每个 key 均为同 scope 已登记 use case 的能力（跨版本并集）。
func normalizeAndValidateUseCaseKeys(keys []string, known map[string]struct{}) ([]string, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for i, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			return nil, fmt.Errorf("use_case_keys 第 %d 项不能为空", i+1)
		}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, k)
	}
	for _, k := range out {
		if _, ok := known[k]; !ok {
			return nil, fmt.Errorf("use_case_keys 引用了未知能力: %s（同 scope 的 use case 未登记该 key）", k)
		}
	}
	return out, nil
}

// normalizeUseCaseKeys 校验并规范化 use_case_keys；输入非法写 400，存储错误写 500。
// 空输入返回 nil。
func (s *Service) normalizeUseCaseKeys(w http.ResponseWriter, repoName, scopeName string, keys []string) ([]string, bool) {
	if len(keys) == 0 {
		return nil, true
	}
	known, err := s.useCases.KnownKeys(repoName, scopeName)
	if err != nil {
		writeInternalError(w, err)
		return nil, false
	}
	out, err := normalizeAndValidateUseCaseKeys(keys, known)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return nil, false
	}
	return out, true
}

// normalizeItem 校验并规范化条目输入：title 去空白后非空，category 为空或合法枚举值。
func normalizeItem(title, category string) (string, string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", "", errors.New("title 不能为空")
	}
	category = strings.TrimSpace(category)
	if category != "" && !ValidCategory(category) {
		return "", "", fmt.Errorf("category 非法: %s", category)
	}
	return title, category, nil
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
