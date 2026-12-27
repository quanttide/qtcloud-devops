// Package deployment 提供部署登记：每个 (repo, scope, version) 记录该版本在
// deploy 阶段部署到的目标、环境、状态、入口与证据引用。
//
// 数据由 provider 自己持有（quanttide-core storage 的 deployments 集合），不调用 CLI；
// 与 Git / GitHub 解绑：不登记 commit，不记录 branch / ref 等版本控制概念；
// 版本必须先存在于 registry，deployment 不创建版本。
package deployment

import "time"

// Collection 是部署登记在 storage 中的集合名（键：deployments/<id>.json）。
const Collection = "deployments"

// Deployment 是一个版本在 deploy 阶段的部署登记（持久化实体）。唯一键 (repo, scope, version)。
type Deployment struct {
	ID         string             `json:"id"`                   // UUID，由 repo.Collection 分配
	Repo       string             `json:"repo"`                 // 仓库名（registry repo.name）
	Scope      string             `json:"scope"`                // scope 名（registry scope.name）
	Version    string             `json:"version"`              // registry 版本号，不带 scope 前缀
	Prerelease bool               `json:"prerelease"`           // 由 version 推导，口径同 registry.IsPrerelease
	Targets    []DeploymentTarget `json:"targets"`              // 部署目标清单；响应恒为数组
	CreatedBy  string             `json:"created_by,omitempty"` // 首次上报来源（创建时取自 updated_by，不可变）
	CreatedAt  time.Time          `json:"created_at"`           // 首次创建时间，不可变
	UpdatedBy  string             `json:"updated_by,omitempty"` // 最后一次上报来源
	UpdatedAt  time.Time          `json:"updated_at"`           // 最后一次上报时间（每次 PUT 刷新）
}

// DeploymentTarget 是一个部署目标：同一 Deployment 内 name 唯一。
type DeploymentTarget struct {
	Name        string     `json:"name"`                  // 目标名；trim 后非空且在同一 Deployment 内唯一
	Environment string     `json:"environment,omitempty"` // 环境（如 production / staging）；不做枚举限制
	Kind        string     `json:"kind,omitempty"`        // 部署形态（如 static-site / container / package / docs）；不做枚举限制
	Status      string     `json:"status"`                // 部署状态：pending / deployed / failed / retired
	Endpoint    string     `json:"endpoint,omitempty"`    // 部署生效后的访问入口
	Artifact    string     `json:"artifact,omitempty"`    // 部署所用制品引用（Artifact 的 name / digest）
	Evidence    string     `json:"evidence,omitempty"`    // 部署结果证据引用
	DeployedAt  *time.Time `json:"deployed_at,omitempty"` // 该目标完成部署的时间（上报方提供，UTC）
}

// 部署状态枚举（小写）。
const (
	StatusPending  = "pending"
	StatusDeployed = "deployed"
	StatusFailed   = "failed"
	StatusRetired  = "retired"
)

// ValidStatus 判断部署状态是否为合法枚举值（空值不在此判断，由调用方决定是否允许）。
func ValidStatus(status string) bool {
	switch status {
	case StatusPending, StatusDeployed, StatusFailed, StatusRetired:
		return true
	}
	return false
}

// Summary 是只读计算的部署状态计数（仅响应返回，不持久化）。
type Summary struct {
	Total    int `json:"total"`
	Pending  int `json:"pending"`
	Deployed int `json:"deployed"`
	Failed   int `json:"failed"`
	Retired  int `json:"retired"`
}

// DeploymentResponse 是 deployment 的对外响应形状：Deployment 字段 + 只读 summary。
type DeploymentResponse struct {
	ID         string             `json:"id"`
	Repo       string             `json:"repo"`
	Scope      string             `json:"scope"`
	Version    string             `json:"version"`
	Prerelease bool               `json:"prerelease"`
	Targets    []DeploymentTarget `json:"targets"`
	Summary    Summary            `json:"summary"`
	CreatedBy  string             `json:"created_by,omitempty"`
	CreatedAt  time.Time          `json:"created_at"`
	UpdatedBy  string             `json:"updated_by,omitempty"`
	UpdatedAt  time.Time          `json:"updated_at"`
}

// response 组装对外响应：补齐空 targets 为 [] 并附加只读 summary。
func (d *Deployment) response() DeploymentResponse {
	targets := d.Targets
	if targets == nil {
		targets = []DeploymentTarget{}
	}
	return DeploymentResponse{
		ID:         d.ID,
		Repo:       d.Repo,
		Scope:      d.Scope,
		Version:    d.Version,
		Prerelease: d.Prerelease,
		Targets:    targets,
		Summary:    computeSummary(targets),
		CreatedBy:  d.CreatedBy,
		CreatedAt:  d.CreatedAt,
		UpdatedBy:  d.UpdatedBy,
		UpdatedAt:  d.UpdatedAt,
	}
}

// Response 返回对外响应形状（含只读 summary），供云视图等聚合视图复用。
func (d *Deployment) Response() DeploymentResponse { return d.response() }

// computeSummary 计算部署状态计数：total = len(targets)，各状态分别计数。
func computeSummary(targets []DeploymentTarget) Summary {
	s := Summary{Total: len(targets)}
	for _, t := range targets {
		switch t.Status {
		case StatusPending:
			s.Pending++
		case StatusDeployed:
			s.Deployed++
		case StatusFailed:
			s.Failed++
		case StatusRetired:
			s.Retired++
		}
	}
	return s
}
