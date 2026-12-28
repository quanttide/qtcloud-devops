package plan

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/httpx"

	"github.com/quanttide/qtcloud-devops/provider/internal/auth"
	"github.com/quanttide/qtcloud-devops/provider/internal/llm"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/versiontag"
)

// exportVersion / exportItem 是喂给 LLM 的紧凑规划数据（只保留文档需要的字段）。
type exportVersion struct {
	Version string       `json:"version"`
	Items   []exportItem `json:"items"`
}

type exportItem struct {
	Title       string   `json:"title"`
	Category    string   `json:"category,omitempty"`
	Done        bool     `json:"done"`
	UseCaseKeys []string `json:"use_case_keys,omitempty"`
}

// buildExportMessages 构造 ROADMAP / TODO 导出用的对话消息。
func buildExportMessages(docTitle string, plans []PlanResponse) []llm.Message {
	versions := make([]exportVersion, 0, len(plans))
	for _, p := range plans {
		items := make([]exportItem, 0, len(p.Items))
		for _, it := range p.Items {
			items = append(items, exportItem{
				Title:       it.Title,
				Category:    it.Category,
				Done:        it.Done,
				UseCaseKeys: it.UseCaseKeys,
			})
		}
		versions = append(versions, exportVersion{Version: p.Version, Items: items})
	}
	data, _ := json.MarshalIndent(versions, "", "  ")

	purpose := "该 scope 下正式版本的规划集合"
	if docTitle == "TODO" {
		purpose = "某个正式版本下预发布版本的规划集合"
	}
	system := "你是量潮 DevOps 的版本规划文档生成器。严格按给定规划数据生成 Markdown 文档，只输出 Markdown 正文，不要代码块围栏，不要额外解释。"
	user := fmt.Sprintf(`请根据以下版本规划数据生成 %s 文档（%s）。

格式要求：
- 一级标题固定为 "# %s"
- 每个版本一节：## [<version>]，version 字符串原样使用（保留 v 前缀）
- 按 category 分组输出二级标题：### Added / ### Changed / ### Fixed / ### Removed / ### Deprecated / ### Security；category 为空的条目放在 ### Uncategorized
- 每条条目一行：未完成写 "- [ ] <title>"，已完成写 "- [x] <title>"
- 条目有 use_case_keys 时，在标题后追加注释： <!-- use_case_keys: key1, key2 -->
- 条目 title 原样保留；不得改写、增删或编造条目；版本顺序与数据一致

规划数据：
%s`, docTitle, purpose, docTitle, data)
	return []llm.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}
}

// cleanMarkdownOutput 清理 LLM 输出：去首尾空白、剥离最外层代码块围栏，并保证末尾换行。
func cleanMarkdownOutput(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if i := strings.Index(s, "\n"); i >= 0 {
			s = strings.TrimSpace(s[i+1:])
		}
		s = strings.TrimSpace(strings.TrimSuffix(s, "```"))
	}
	if s == "" {
		return ""
	}
	return s + "\n"
}

// ensureAuth 对 LLM 端点做鉴权：校验器为 nil（鉴权未启用）或无 verifier 时放行；
// 请求上下文已有身份（写方法已由全局中间件鉴权）时直接复用。
func (s *Service) ensureAuth(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	if s.verifier == nil {
		return r, true
	}
	if _, ok := auth.IdentityFrom(r); ok {
		return r, true
	}
	return auth.EnsureAuth(s.verifier, w, r)
}

// listScopePlans 读取某 (repo, scope) 下全部 plan。
func (s *Service) listScopePlans(repoName, scopeName string) ([]*Plan, error) {
	all, err := s.plans.List()
	if err != nil {
		return nil, err
	}
	out := make([]*Plan, 0)
	for _, p := range all {
		if p.Repo == repoName && p.Scope == scopeName {
			out = append(out, p)
		}
	}
	return out, nil
}

// completeLLM 调用 LLM；未配置写 503 llm_unavailable，调用失败写 502 llm_error。
func (s *Service) completeLLM(w http.ResponseWriter, r *http.Request, messages []llm.Message, opts llm.Options) (string, bool) {
	if s.llmClient == nil || !s.llmClient.Configured() {
		writeError(w, http.StatusServiceUnavailable, "llm_unavailable",
			"LLM 未配置（LLM_API_KEY / DEEPSEEK_API_KEY 未设置）")
		return "", false
	}
	out, err := s.llmClient.Complete(r.Context(), messages, opts)
	if err != nil {
		writeError(w, http.StatusBadGateway, "llm_error", fmt.Sprintf("LLM 调用失败: %v", err))
		return "", false
	}
	return out, true
}

// writeMarkdown 按 ?format=json 与否写出 Markdown 正文或 {"markdown":"..."}。
func writeMarkdown(w http.ResponseWriter, r *http.Request, markdown string) {
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "json") {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"markdown": markdown})
		return
	}
	httpx.WriteRaw(w, http.StatusOK, "text/markdown; charset=utf-8", []byte(markdown))
}

// handleRoadmapExport 导出 scope 下正式版本（prerelease=false）规划的 ROADMAP Markdown。
func (s *Service) handleRoadmapExport(w http.ResponseWriter, r *http.Request) {
	r, ok := s.ensureAuth(w, r)
	if !ok {
		return
	}
	repoName, scopeName, ok := s.resolveScope(w, r)
	if !ok {
		return
	}
	all, err := s.listScopePlans(repoName, scopeName)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	stable := make([]*Plan, 0, len(all))
	for _, p := range all {
		if !registry.IsPrerelease(p.Version) {
			stable = append(stable, p)
		}
	}
	slices.SortFunc(stable, func(a, b *Plan) int { return versiontag.Compare(b.Version, a.Version) })
	if len(stable) == 0 {
		writeMarkdown(w, r, "# ROADMAP\n")
		return
	}
	responses := make([]PlanResponse, 0, len(stable))
	for _, p := range stable {
		responses = append(responses, p.response())
	}
	out, ok := s.completeLLM(w, r, buildExportMessages("ROADMAP", responses), llm.Options{MaxTokens: 4096})
	if !ok {
		return
	}
	markdown := cleanMarkdownOutput(out)
	if markdown == "" {
		writeError(w, http.StatusBadGateway, "llm_error", "LLM 返回空内容")
		return
	}
	writeMarkdown(w, r, markdown)
}

// handleTodoExport 导出某正式版下预发布版本规划的 TODO Markdown。
func (s *Service) handleTodoExport(w http.ResponseWriter, r *http.Request) {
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
	all, err := s.listScopePlans(repoName, scopeName)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	prereleases := make([]*Plan, 0)
	for _, p := range all {
		if strings.HasPrefix(p.Version, version+"-") && registry.IsPrerelease(p.Version) {
			prereleases = append(prereleases, p)
		}
	}
	slices.SortFunc(prereleases, func(a, b *Plan) int { return versiontag.Compare(a.Version, b.Version) })
	if len(prereleases) == 0 {
		writeMarkdown(w, r, "# TODO\n")
		return
	}
	responses := make([]PlanResponse, 0, len(prereleases))
	for _, p := range prereleases {
		responses = append(responses, p.response())
	}
	out, ok := s.completeLLM(w, r, buildExportMessages("TODO", responses), llm.Options{MaxTokens: 4096})
	if !ok {
		return
	}
	markdown := cleanMarkdownOutput(out)
	if markdown == "" {
		writeError(w, http.StatusBadGateway, "llm_error", "LLM 返回空内容")
		return
	}
	writeMarkdown(w, r, markdown)
}
