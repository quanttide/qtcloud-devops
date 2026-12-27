// Package drift 提供 contract ↔ registry 漂移检测视图：对照契约的 scope 定义与
// registry 已登记的 scope，返回缺失 / 多余 / 字段不一致的漂移项。
//
// 对照字段限定为 dir / language / ci_workflow（契约未声明的字段不构成期望）。
package drift

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/httpx"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/contract"
	"github.com/quanttide/qtcloud-devops/provider/internal/registry"
	"github.com/quanttide/qtcloud-devops/provider/internal/routes"
)

// Mismatch 是一个字段漂移项：同一 scope 在契约与 registry 的取值不一致。
type Mismatch struct {
	Scope    string `json:"scope"`
	Field    string `json:"field"`
	Contract string `json:"contract"`
	Registry string `json:"registry"`
}

// Report 是漂移检测报告。
type Report struct {
	Repo       string     `json:"repo"`
	InSync     bool       `json:"in_sync"`
	Missing    []string   `json:"missing"`    // 契约有、registry 未登记
	Extra      []string   `json:"extra"`      // registry 已登记、契约无定义
	Mismatched []Mismatch `json:"mismatched"` // 字段取值不一致
}

// Service 是漂移检测视图服务（只读）。
type Service struct {
	registry *registry.Service
	contract *contract.Service
}

// NewService 构造漂移检测服务；contractKey 为空时用契约默认键。
func NewService(st storage.Storage, contractKey string) *Service {
	return &Service{
		registry: registry.NewService(st),
		contract: contract.NewService(st, contractKey),
	}
}

// Routes 返回漂移检测路由表：
//
//	GET /repos/{repo}/scopes/drift
func (s *Service) Routes() []routes.Route {
	return []routes.Route{
		{Name: "qtcloud-devops-repo-scopes-drift", Method: "GET", Path: "/repos/{repo}/scopes/drift", Handler: s.handleGet},
	}
}

// Register 在 mux 上挂载漂移检测路由（路径直挂，不带 /api 前缀）。
func (s *Service) Register(mux *http.ServeMux) {
	routes.Register(mux, s.Routes())
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	repoName := r.PathValue("repo")
	if _, err := s.registry.FindRepo(repoName); err != nil {
		writeStorageError(w, err, "仓库不存在")
		return
	}
	c, err := s.contract.Load()
	if err != nil {
		msg := err.Error()
		if errors.Is(err, storage.ErrNotFound) {
			msg = "契约不存在"
		}
		writeError(w, http.StatusBadGateway, "contract_unavailable", msg)
		return
	}
	scopes, err := s.registry.ListScopes(repoName)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, Compare(repoName, c.Scopes, scopes))
}

// Compare 对照契约 scope 定义与 registry 已登记 scope，输出漂移报告（纯函数）。
func Compare(repoName string, contractScopes []contract.Scope, registryScopes []*registry.Scope) Report {
	contractByName := make(map[string]contract.Scope, len(contractScopes))
	for _, sc := range contractScopes {
		contractByName[sc.Name] = sc
	}
	registryByName := make(map[string]*registry.Scope, len(registryScopes))
	for _, sc := range registryScopes {
		registryByName[sc.Name] = sc
	}

	report := Report{
		Repo:       repoName,
		Missing:    []string{},
		Extra:      []string{},
		Mismatched: []Mismatch{},
	}
	for name := range contractByName {
		if _, ok := registryByName[name]; !ok {
			report.Missing = append(report.Missing, name)
		}
	}
	for name := range registryByName {
		if _, ok := contractByName[name]; !ok {
			report.Extra = append(report.Extra, name)
		}
	}
	slices.Sort(report.Missing)
	slices.Sort(report.Extra)

	for name, cs := range contractByName {
		rs, ok := registryByName[name]
		if !ok {
			continue
		}
		compareField := func(field, contractVal, registryVal string) {
			// 契约未声明（空值）的字段不构成期望，不参与比对。
			if strings.TrimSpace(contractVal) == "" {
				return
			}
			if contractVal != registryVal {
				report.Mismatched = append(report.Mismatched, Mismatch{
					Scope: name, Field: field, Contract: contractVal, Registry: registryVal,
				})
			}
		}
		compareField("dir", cs.Dir, rs.Dir)
		compareField("language", cs.Language, rs.Language)
		compareField("ci_workflow", cs.CIWorkflow, rs.CIWorkflow)
	}
	slices.SortFunc(report.Mismatched, func(a, b Mismatch) int {
		if c := strings.Compare(a.Scope, b.Scope); c != 0 {
			return c
		}
		return fieldOrder(a.Field) - fieldOrder(b.Field)
	})
	report.InSync = len(report.Missing) == 0 && len(report.Extra) == 0 && len(report.Mismatched) == 0
	return report
}

// fieldOrder 固定漂移项排序：dir → language → ci_workflow。
func fieldOrder(field string) int {
	switch field {
	case "dir":
		return 0
	case "language":
		return 1
	case "ci_workflow":
		return 2
	default:
		return 3
	}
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
