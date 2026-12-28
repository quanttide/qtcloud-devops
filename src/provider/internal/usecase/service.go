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
	"github.com/quanttide/qtcloud-devops/provider/internal/versiontag"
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
//	GET    /repos/{repo}/scopes/{scope}/use-cases/catalog            跨版本能力全貌（按 key 聚合）
//	GET    /repos/{repo}/scopes/{scope}/versions/{version}/use-case 读取版本 use case
//	PUT    /repos/{repo}/scopes/{scope}/versions/{version}/use-case 上报 / 覆盖登记（幂等 upsert）
//	DELETE /repos/{repo}/scopes/{scope}/versions/{version}/use-case 删除版本 use case
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-repo-scope-use-cases", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/use-cases", Handler: s.handleList},
		{Name: "qtcloud-devops-repo-scope-use-case-catalog", Method: "GET", Path: "/repos/{repo}/scopes/{scope}/use-cases/catalog", Handler: s.handleCatalog},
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

// handleCatalog 返回 scope 能力全貌：按 key 聚合各版本 use case 的能力清单。
func (s *Service) handleCatalog(w http.ResponseWriter, r *http.Request) {
	repoName, scopeName, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	all, err := s.useCases.List()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	scoped := make([]*UseCase, 0)
	for _, tc := range all {
		if tc.Repo == repoName && tc.Scope == scopeName {
			scoped = append(scoped, tc)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, buildCatalog(repoName, scopeName, scoped))
}

// buildCatalog 按 key 聚合跨版本能力清单：
//   - versions：已登记 use case 的版本（按版本语义化升序）
//   - capabilities：从最新版本向旧版本扫描，按 key 首次出现的顺序排列（保留最新快照的优先级）
//   - latest_version / status / evidence / order：取自最新覆盖版本
//   - missing_versions：该版本有 use case 快照但未包含该 key（缺项 = 该版本未验证）
//   - warnings：同 key 跨版本的 title / group / criteria 不一致
func buildCatalog(repoName, scopeName string, useCases []*UseCase) CatalogResponse {
	ordered := slices.Clone(useCases)
	slices.SortFunc(ordered, func(a, b *UseCase) int { return versiontag.Compare(a.Version, b.Version) })
	versions := make([]string, 0, len(ordered))
	for _, tc := range ordered {
		versions = append(versions, tc.Version)
	}

	type occurrence struct {
		version string
		order   int
		item    UseCaseItem
	}
	byKey := make(map[string][]occurrence)
	for _, tc := range ordered {
		for i, c := range tc.Cases {
			byKey[c.Key] = append(byKey[c.Key], occurrence{version: tc.Version, order: i, item: c})
		}
	}

	// 能力顺序：从最新版本向旧版本扫描，key 首次出现即定序（最新快照的优先级优先）。
	ranked := make([]string, 0, len(byKey))
	seen := make(map[string]struct{}, len(byKey))
	for i := len(ordered) - 1; i >= 0; i-- {
		for _, c := range ordered[i].Cases {
			if _, ok := seen[c.Key]; ok {
				continue
			}
			seen[c.Key] = struct{}{}
			ranked = append(ranked, c.Key)
		}
	}

	capabilities := make([]CatalogCapability, 0, len(ranked))
	warnings := make([]string, 0)
	for _, key := range ranked {
		occ := byKey[key]
		latest := occ[len(occ)-1] // 按版本升序遍历，最后一条即最新覆盖记录
		covered := make([]string, 0, len(occ))
		for _, o := range occ {
			covered = append(covered, o.version)
		}
		missing := make([]string, 0)
		for _, v := range versions {
			if !slices.Contains(covered, v) {
				missing = append(missing, v)
			}
		}
		capabilities = append(capabilities, CatalogCapability{
			Key:             key,
			Title:           latest.item.Title,
			Group:           latest.item.Group,
			Criteria:        latest.item.Criteria,
			Order:           latest.order,
			LatestVersion:   latest.version,
			Status:          latest.item.Status,
			Evidence:        latest.item.Evidence,
			Versions:        covered,
			MissingVersions: missing,
		})
		for _, o := range occ[:len(occ)-1] {
			if o.item.Title != latest.item.Title {
				warnings = append(warnings,
					fmt.Sprintf("能力 %s：版本 %s 的 title 与最新覆盖版本 %s 不一致", key, o.version, latest.version))
			}
			if o.item.Group != latest.item.Group {
				warnings = append(warnings,
					fmt.Sprintf("能力 %s：版本 %s 的 group 与最新覆盖版本 %s 不一致", key, o.version, latest.version))
			}
			if !criteriaEqual(o.item.Criteria, latest.item.Criteria) {
				warnings = append(warnings,
					fmt.Sprintf("能力 %s：版本 %s 的 criteria 与最新覆盖版本 %s 不一致", key, o.version, latest.version))
			}
		}
	}

	summary := CatalogSummary{Total: len(capabilities), Versions: len(versions)}
	for _, c := range capabilities {
		switch c.Status {
		case StatusPlanned:
			summary.Planned++
		case StatusPassed:
			summary.Passed++
		case StatusFailed:
			summary.Failed++
		case StatusSkipped:
			summary.Skipped++
		}
	}
	return CatalogResponse{
		Repo:         repoName,
		Scope:        scopeName,
		Versions:     versions,
		Capabilities: capabilities,
		Summary:      summary,
		Warnings:     warnings,
	}
}

// criteriaEqual 比较两份判定规则是否一致（nil 表示未声明）。
func criteriaEqual(a, b *Criteria) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return slices.Equal(a.Given, b.Given) && slices.Equal(a.When, b.When) && slices.Equal(a.Then, b.Then)
}

// KnownKeys 返回 scope 下所有版本 use case 登记过的能力 key 集合（跨版本并集），
// 供 plan 校验 use_case_keys 引用。
func (s *Service) KnownKeys(repoName, scopeName string) (map[string]struct{}, error) {
	all, err := s.useCases.List()
	if err != nil {
		return nil, err
	}
	keys := make(map[string]struct{})
	for _, tc := range all {
		if tc.Repo != repoName || tc.Scope != scopeName {
			continue
		}
		for _, c := range tc.Cases {
			keys[c.Key] = struct{}{}
		}
	}
	return keys, nil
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

// ValidKey 校验能力标识格式：点分命名空间（如 auth.login），每段以小写字母开头，
// 仅含小写字母、数字与连字符，且不以连字符结尾；总长不超过 64。
func ValidKey(key string) bool {
	if key == "" || len(key) > 64 {
		return false
	}
	for _, seg := range strings.Split(key, ".") {
		if seg == "" || seg[0] < 'a' || seg[0] > 'z' {
			return false
		}
		for i := 1; i < len(seg); i++ {
			c := seg[i]
			isLower := c >= 'a' && c <= 'z'
			isDigit := c >= '0' && c <= '9'
			if !isLower && !isDigit && c != '-' {
				return false
			}
		}
		if strings.HasSuffix(seg, "-") {
			return false
		}
	}
	return true
}

// trimEntries 去空白并校验判定规则的一段：任一条 trim 后为空即报错；全空返回 nil。
func trimEntries(entries []string, field string) ([]string, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(entries))
	for i, e := range entries {
		e = strings.TrimSpace(e)
		if e == "" {
			return nil, fmt.Errorf("criteria.%s 第 %d 条不能为空", field, i+1)
		}
		out = append(out, e)
	}
	return out, nil
}

// normalizeCriteria 校验并规范化判定规则：可选；提供时 then 至少一条。
func normalizeCriteria(c *Criteria) (*Criteria, error) {
	if c == nil {
		return nil, nil
	}
	given, err := trimEntries(c.Given, "given")
	if err != nil {
		return nil, err
	}
	when, err := trimEntries(c.When, "when")
	if err != nil {
		return nil, err
	}
	then, err := trimEntries(c.Then, "then")
	if err != nil {
		return nil, err
	}
	if len(then) == 0 {
		return nil, errors.New("criteria 至少需要一条 then")
	}
	return &Criteria{Given: given, When: when, Then: then}, nil
}

// normalizeCases 校验并规范化用例条目：key 格式合法且不重复、title 非空、group 去空白、
// criteria 合法、status 合法；保持输入顺序（顺序即优先级）。
func normalizeCases(cases []UseCaseItem) ([]UseCaseItem, error) {
	out := make([]UseCaseItem, 0, len(cases))
	seen := make(map[string]struct{}, len(cases))
	for i, c := range cases {
		key := strings.TrimSpace(c.Key)
		if key == "" {
			return nil, fmt.Errorf("第 %d 个用例: key 不能为空", i+1)
		}
		if !ValidKey(key) {
			return nil, fmt.Errorf("第 %d 个用例: key 格式非法（应为点分命名空间，如 auth.login）: %s", i+1, key)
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
		criteria, err := normalizeCriteria(c.Criteria)
		if err != nil {
			return nil, fmt.Errorf("第 %d 个用例: %v", i+1, err)
		}
		out = append(out, UseCaseItem{
			Key:      key,
			Title:    title,
			Group:    strings.TrimSpace(c.Group),
			Status:   status,
			Evidence: strings.TrimSpace(c.Evidence),
			Criteria: criteria,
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
