package plan

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/httpx"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/llm"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/versiontag"
)

// markdownImportRequest 是 PUT .../roadmap 与 PUT .../todo 的请求体。
type markdownImportRequest struct {
	Markdown string `json:"markdown"`
}

// importOutput / importVersion / importItem 是 LLM 解析 Markdown 后约定的 JSON 输出结构。
// 必填字段用指针接收，以便区分「字段缺失」（502 llm_error）与「值为空/非法」（400 invalid_request）。
type importOutput struct {
	Versions *[]importVersion `json:"versions"`
}

type importVersion struct {
	Version *string       `json:"version"`
	Items   *[]importItem `json:"items"`
}

type importItem struct {
	Title       *string  `json:"title"`
	Category    *string  `json:"category"`
	Done        *bool    `json:"done"`
	UseCaseKeys []string `json:"use_case_keys"`
}

// parsedImportItem / parsedImportVersion 是通过校验、可直接落库的规划数据。
type parsedImportItem struct {
	Title       string
	Category    string
	Done        bool
	UseCaseKeys []string
}

type parsedImportVersion struct {
	Version string
	Items   []parsedImportItem
}

// buildImportMessages 构造 Markdown 读取（语义解析）用的对话消息。
func buildImportMessages(docTitle, markdown string) []llm.Message {
	purpose := "ROADMAP（scope 下正式版本的计划集合）"
	if docTitle == "TODO" {
		purpose = "TODO（某个正式版本下预发布版本的计划集合）"
	}
	system := "你是量潮 DevOps 的版本规划 Markdown 解析器。请把给定 Markdown 语义解析为我们的结构化 plan 并输出 JSON，只输出 JSON，不要代码块围栏，不要额外解释。"
	user := fmt.Sprintf(`请把以下 %s 文档解析为我们的 plan 格式，返回 JSON 对象：
{
  "versions": [
    {
      "version": "vX.Y.Z",
      "items": [
        {"title": "...", "category": "added", "done": false, "use_case_keys": ["..."]}
      ]
    }
  ]
}

解析规则：
- 每个 Markdown 版本标题对应一个 version，version 保留标题中的版本号（含 v 前缀）；不得改写、合并、遗漏或编造版本
- 每个条目解析为 title（保留原文，去掉 checkbox 前缀与行尾 use_case_keys 注释）；done：- [x] / - [X] 为 true，- [ ] 为 false
- 标题行尾如有 <!-- use_case_keys: k1, k2 --> 注释，把 k1、k2 提取到 use_case_keys 数组，title 不包含该注释；没有则省略或空数组
- category 仅可为 added / changed / fixed / removed / deprecated / security；无法判断时用空字符串
- 每个版本至少有一个条目；不要编造条目

Markdown 原文：
%s`, purpose, markdown)
	return []llm.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}
}

// parseImportOutput 解码并校验 LLM 输出。
// 返回 (parsed, status, message)；status=0 表示通过；status 非 0 时调用方据此写错误响应
// （400 invalid_request 为语义/版本不可导入，502 llm_error 为输出结构不符合约定）。
func parseImportOutput(raw string, allowed []string, allowedDesc string, known map[string]struct{}) ([]parsedImportVersion, int, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, http.StatusBadGateway, "LLM 返回空内容"
	}
	var out importOutput
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, http.StatusBadGateway, fmt.Sprintf("LLM 输出不是合法 JSON: %v", err)
	}
	if out.Versions == nil {
		return nil, http.StatusBadGateway, "LLM 输出缺少 versions 字段"
	}
	rawVersions := *out.Versions
	if len(rawVersions) == 0 {
		return nil, http.StatusBadRequest, "未解析出任何版本"
	}

	allowedSet := make(map[string]struct{}, len(allowed))
	aliases := make(map[string]string, len(allowed)*2)
	for _, v := range allowed {
		allowedSet[v] = struct{}{}
		aliases[v] = v
		aliases[strings.TrimPrefix(v, "v")] = v
	}

	type pendingVersion struct {
		version string
		items   []importItem
	}
	pending := make([]pendingVersion, 0, len(rawVersions))
	seen := make(map[string]int, len(rawVersions))
	var problems []string
	for i, rv := range rawVersions {
		if rv.Version == nil {
			return nil, http.StatusBadGateway, fmt.Sprintf("LLM 输出第 %d 个版本缺少 version 字段", i+1)
		}
		rawVersion := strings.TrimSpace(*rv.Version)
		if rawVersion == "" {
			return nil, http.StatusBadRequest, fmt.Sprintf("第 %d 个版本 version 为空", i+1)
		}
		version := rawVersion
		if canonical, ok := aliases[rawVersion]; ok {
			version = canonical
		}
		if first, dup := seen[version]; dup {
			return nil, http.StatusBadRequest,
				fmt.Sprintf("版本 %s 重复（第 %d 个与第 %d 个版本）", version, first+1, i+1)
		}
		seen[version] = i
		if rv.Items == nil {
			return nil, http.StatusBadGateway, fmt.Sprintf("LLM 输出版本 %s 缺少 items 字段", version)
		}
		if len(*rv.Items) == 0 {
			return nil, http.StatusBadRequest, fmt.Sprintf("版本 %s 未解析出任何条目", version)
		}
		if _, ok := allowedSet[version]; !ok {
			problems = append(problems, version)
		}
		pending = append(pending, pendingVersion{version: version, items: *rv.Items})
	}
	if len(problems) > 0 {
		return nil, http.StatusBadRequest,
			fmt.Sprintf("Markdown 中包含不可导入的版本: %s（%s）", strings.Join(problems, ", "), allowedDesc)
	}

	parsed := make([]parsedImportVersion, 0, len(pending))
	for _, pv := range pending {
		items := make([]parsedImportItem, 0, len(pv.items))
		for j, it := range pv.items {
			if it.Title == nil {
				return nil, http.StatusBadGateway,
					fmt.Sprintf("LLM 输出版本 %s 第 %d 个条目缺少 title 字段", pv.version, j+1)
			}
			title := strings.TrimSpace(*it.Title)
			if title == "" {
				return nil, http.StatusBadRequest,
					fmt.Sprintf("版本 %s 第 %d 个条目: title 不能为空", pv.version, j+1)
			}
			category := ""
			if it.Category != nil {
				rawCategory := strings.TrimSpace(*it.Category)
				category = strings.ToLower(rawCategory)
				if category != "" && !ValidCategory(category) {
					return nil, http.StatusBadRequest,
						fmt.Sprintf("版本 %s 第 %d 个条目: category 非法: %s", pv.version, j+1, rawCategory)
				}
			}
			if it.Done == nil {
				return nil, http.StatusBadGateway,
					fmt.Sprintf("LLM 输出版本 %s 第 %d 个条目缺少 done 字段", pv.version, j+1)
			}
			keys, err := normalizeAndValidateUseCaseKeys(it.UseCaseKeys, known)
			if err != nil {
				return nil, http.StatusBadRequest,
					fmt.Sprintf("版本 %s 第 %d 个条目: %v", pv.version, j+1, err)
			}
			items = append(items, parsedImportItem{
				Title:       title,
				Category:    category,
				Done:        *it.Done,
				UseCaseKeys: keys,
			})
		}
		parsed = append(parsed, parsedImportVersion{Version: pv.version, Items: items})
	}
	return parsed, 0, ""
}

// writeImportError 按 parseImportOutput 返回的状态写 400 invalid_request 或 502 llm_error。
func writeImportError(w http.ResponseWriter, status int, message string) {
	code := "invalid_request"
	if status == http.StatusBadGateway {
		code = "llm_error"
	}
	writeError(w, status, code, message)
}

func (s *Service) knownUseCaseKeys(w http.ResponseWriter, repoName, scopeName string) (map[string]struct{}, bool) {
	known, err := s.useCases.KnownKeys(repoName, scopeName)
	if err != nil {
		writeInternalError(w, err)
		return nil, false
	}
	return known, true
}

// replacePlans 按版本整体替换解析出的 items：已有 plan 保留 id / created_at 并替换 items；
// plan 不存在则创建；未出现在 parsed 中的版本保持不变。返回按 version 升序的更新后 Plan。
func (s *Service) replacePlans(w http.ResponseWriter, r *http.Request, repoName, scopeName string, parsed []parsedImportVersion) ([]PlanResponse, bool) {
	now := s.now()
	existing, err := s.listScopePlans(repoName, scopeName)
	if err != nil {
		writeInternalError(w, err)
		return nil, false
	}
	byVersion := make(map[string]*Plan, len(existing))
	for _, p := range existing {
		byVersion[p.Version] = p
	}

	out := make([]PlanResponse, 0, len(parsed))
	for _, pv := range parsed {
		items := make([]PlanItem, 0, len(pv.Items))
		for _, it := range pv.Items {
			items = append(items, PlanItem{
				ID:          storage.NewID(),
				Title:       it.Title,
				Category:    it.Category,
				UseCaseKeys: it.UseCaseKeys,
				Done:        it.Done,
				CreatedAt:   now,
				UpdatedAt:   now,
			})
		}
		if p, exists := byVersion[pv.Version]; exists {
			p.Items = items
			p.UpdatedAt = now
			applyReportedBy(p, r)
			updated, err := s.plans.Update(p.ID, p)
			if err != nil {
				writeStorageError(w, err, "plan 不存在")
				return nil, false
			}
			out = append(out, updated.response())
			continue
		}
		rec := Plan{
			Repo:       repoName,
			Scope:      scopeName,
			Version:    pv.Version,
			Prerelease: registry.IsPrerelease(pv.Version),
			Items:      items,
			ReportedBy: reportedByFromRequest(r),
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		created, err := s.plans.Create(&rec)
		if err != nil {
			writeInternalError(w, err)
			return nil, false
		}
		out = append(out, created.response())
	}
	slices.SortFunc(out, func(a, b PlanResponse) int { return versiontag.Compare(a.Version, b.Version) })
	return out, true
}

// handleRoadmapImport 读取 ROADMAP Markdown（LLM 语义解析）并导入 scope 下正式版本计划。
func (s *Service) handleRoadmapImport(w http.ResponseWriter, r *http.Request) {
	r, ok := s.ensureAuth(w, r)
	if !ok {
		return
	}
	repoName, scopeName, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	var req markdownImportRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Markdown) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "markdown 不能为空")
		return
	}
	versions, err := s.registry.ListVersions(repoName, scopeName)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	allowed := make([]string, 0, len(versions))
	for _, v := range versions {
		if !registry.IsPrerelease(v.Version) {
			allowed = append(allowed, v.Version)
		}
	}
	known, ok := s.knownUseCaseKeys(w, repoName, scopeName)
	if !ok {
		return
	}
	out, ok := s.completeLLM(w, r, buildImportMessages("ROADMAP", req.Markdown), llm.Options{JSON: true, MaxTokens: 4096})
	if !ok {
		return
	}
	parsed, status, msg := parseImportOutput(out, allowed, "ROADMAP 仅接受已登记正式版本", known)
	if status != 0 {
		writeImportError(w, status, msg)
		return
	}
	result, ok := s.replacePlans(w, r, repoName, scopeName, parsed)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

// handleTodoImport 读取 TODO Markdown（LLM 语义解析）并导入某正式版下的预发布版本计划。
func (s *Service) handleTodoImport(w http.ResponseWriter, r *http.Request) {
	r, ok := s.ensureAuth(w, r)
	if !ok {
		return
	}
	repoName, scopeName, version, ok := s.resolveVersion(w, r)
	if !ok {
		return
	}
	if registry.IsPrerelease(version) {
		writeError(w, http.StatusBadRequest, "invalid_request",
			fmt.Sprintf("TODO 仅支持正式版本作为基准：%s 是预发布版本", version))
		return
	}
	var req markdownImportRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Markdown) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "markdown 不能为空")
		return
	}
	versions, err := s.registry.ListVersions(repoName, scopeName)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	allowed := make([]string, 0)
	for _, v := range versions {
		if strings.HasPrefix(v.Version, version+"-") && registry.IsPrerelease(v.Version) {
			allowed = append(allowed, v.Version)
		}
	}
	known, ok := s.knownUseCaseKeys(w, repoName, scopeName)
	if !ok {
		return
	}
	out, ok := s.completeLLM(w, r, buildImportMessages("TODO", req.Markdown), llm.Options{JSON: true, MaxTokens: 4096})
	if !ok {
		return
	}
	parsed, status, msg := parseImportOutput(out, allowed,
		fmt.Sprintf("TODO 仅接受正式版 %s 下已登记预发布版本", version), known)
	if status != 0 {
		writeImportError(w, status, msg)
		return
	}
	result, ok := s.replacePlans(w, r, repoName, scopeName, parsed)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}
