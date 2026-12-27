// Package readiness 判定一个版本的发布就绪：账本四件套是否齐全。
//
// 四件套 = plan（存在且全部条目完成）+ revision / artifact / use-case（已登记）。
// 供 release 的 published 前置校验与 ledger 聚合视图共用，判定规则只在这一处。
package readiness

import (
	"errors"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"

	"github.com/quanttide/qtcloud-devops/provider/internal/artifact"
	"github.com/quanttide/qtcloud-devops/provider/internal/plan"
	"github.com/quanttide/qtcloud-devops/provider/internal/revision"
	"github.com/quanttide/qtcloud-devops/provider/internal/usecase"
)

// 四件套名称（固定顺序）。
const (
	PartPlan     = "plan"
	PartRevision = "revision"
	PartArtifact = "artifact"
	PartUseCase  = "use_case"
)

// Service 是发布就绪判定服务。
type Service struct {
	plans     *plan.Service
	revisions *revision.Service
	artifacts *artifact.Service
	useCases  *usecase.Service
}

// NewService 构造判定服务（各子服务只读 storage 集合）。
func NewService(st storage.Storage) *Service {
	return &Service{
		plans:     plan.NewService(st),
		revisions: revision.NewService(st),
		artifacts: artifact.NewService(st),
		useCases:  usecase.NewService(st),
	}
}

// Result 是发布就绪判定：Ready 为 true 时 Missing 恒为空数组。
type Result struct {
	Ready   bool     `json:"ready"`
	Missing []string `json:"missing"`
}

// Check 按 (repo, scope, version) 检查四件套：plan 存在且全部条目 done（空 plan 视为无未完成条目）、
// revision / artifact / use_case 已登记。Missing 按固定顺序列出未满足项。
func (s *Service) Check(repoName, scopeName, version string) (Result, error) {
	missing := make([]string, 0, 4)

	p, err := s.plans.Find(repoName, scopeName, version)
	if err != nil {
		if !errors.Is(err, storage.ErrNotFound) {
			return Result{}, err
		}
		missing = append(missing, PartPlan)
	} else if !PlanDone(p) {
		missing = append(missing, PartPlan)
	}

	if _, err := s.revisions.Find(repoName, scopeName, version); err != nil {
		if !errors.Is(err, storage.ErrNotFound) {
			return Result{}, err
		}
		missing = append(missing, PartRevision)
	}
	if _, err := s.artifacts.Find(repoName, scopeName, version); err != nil {
		if !errors.Is(err, storage.ErrNotFound) {
			return Result{}, err
		}
		missing = append(missing, PartArtifact)
	}
	if _, err := s.useCases.Find(repoName, scopeName, version); err != nil {
		if !errors.Is(err, storage.ErrNotFound) {
			return Result{}, err
		}
		missing = append(missing, PartUseCase)
	}

	return Result{Ready: len(missing) == 0, Missing: missing}, nil
}

// PlanDone 判断 plan 是否完成：所有条目 done=true；空 plan 视为没有未完成条目。
func PlanDone(p *plan.Plan) bool {
	if p == nil {
		return false
	}
	for _, it := range p.Items {
		if !it.Done {
			return false
		}
	}
	return true
}
