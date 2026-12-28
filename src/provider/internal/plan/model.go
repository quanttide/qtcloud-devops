// Package plan 提供版本规划（plan）：每个 (repo, scope, version) 一份规划，
// 记录该版本要交付的条目（PlanItem）以及完成状态。
//
// 数据由 provider 自己持有（quanttide-core storage 的 plans 集合），不调用 CLI；
// 版本必须先存在于 registry，plan 不创建版本；路由直挂，不带 /api 前缀。
package plan

import "time"

// Collection 是版本规划在 storage 中的集合名（键：plans/<id>.json）。
const Collection = "plans"

// Plan 是一个版本的规划（持久化实体）。唯一键 (repo, scope, version)。
type Plan struct {
	ID         string     `json:"id"`                    // UUID，由 repo.Collection 分配
	Repo       string     `json:"repo"`                  // 仓库名（registry repo.name）
	Scope      string     `json:"scope"`                 // scope 名（registry scope.name）
	Version    string     `json:"version"`               // registry 版本号，不带 scope 前缀（如 v0.14.0 / v0.14.0-rc.1）
	Prerelease bool       `json:"prerelease"`            // 只读；由 version 推导，口径同 registry.IsPrerelease
	Items      []PlanItem `json:"items"`                 // 规划条目；可为空数组
	ReportedBy string     `json:"reported_by,omitempty"` // 最后写入身份（由鉴权令牌推导；未鉴权时为空）
	CreatedAt  time.Time  `json:"created_at"`            // 创建时间，不可变
	UpdatedAt  time.Time  `json:"updated_at"`            // 任何条目变更都会刷新
}

// PlanItem 是一个规划条目；ID 在同一 plan 内唯一。
type PlanItem struct {
	ID          string    `json:"id"`                      // 条目 ID（服务端生成）
	Title       string    `json:"title"`                   // 条目描述；trim 后非空
	Category    string    `json:"category,omitempty"`      // CHANGELOG 分类；可省略
	UseCaseKeys []string  `json:"use_case_keys,omitempty"` // 可选；引用的能力标识（同 scope 已登记的 use-case key）
	Done        bool      `json:"done"`                    // 是否完成
	CreatedAt   time.Time `json:"created_at"`              // 创建时间，不可变
	UpdatedAt   time.Time `json:"updated_at"`              // 最后修改时间
}

// Progress 是只读计算的完成度（仅响应返回，不持久化）。
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// PlanResponse 是 plan 的对外响应形状：Plan 字段 + 只读 progress。
type PlanResponse struct {
	ID         string     `json:"id"`
	Repo       string     `json:"repo"`
	Scope      string     `json:"scope"`
	Version    string     `json:"version"`
	Prerelease bool       `json:"prerelease"`
	Items      []PlanItem `json:"items"`
	Progress   Progress   `json:"progress"`
	ReportedBy string     `json:"reported_by,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// CHANGELOG 分类的合法枚举值（小写）。
const (
	CategoryAdded      = "added"
	CategoryChanged    = "changed"
	CategoryFixed      = "fixed"
	CategoryRemoved    = "removed"
	CategoryDeprecated = "deprecated"
	CategorySecurity   = "security"
)

// ValidCategory 判断分类是否为合法枚举值（空值不在此判断，由调用方决定是否允许）。
func ValidCategory(category string) bool {
	switch category {
	case CategoryAdded, CategoryChanged, CategoryFixed,
		CategoryRemoved, CategoryDeprecated, CategorySecurity:
		return true
	}
	return false
}

// computeProgress 计算条目完成度：done = done=true 的数量，total = len(items)。
func computeProgress(items []PlanItem) Progress {
	p := Progress{Total: len(items)}
	for _, it := range items {
		if it.Done {
			p.Done++
		}
	}
	return p
}

// response 组装对外响应：补齐空 items 为 [] 并附加只读 progress。
func (p *Plan) response() PlanResponse {
	items := p.Items
	if items == nil {
		items = []PlanItem{}
	}
	return PlanResponse{
		ID:         p.ID,
		Repo:       p.Repo,
		Scope:      p.Scope,
		Version:    p.Version,
		Prerelease: p.Prerelease,
		Items:      items,
		Progress:   computeProgress(items),
		ReportedBy: p.ReportedBy,
		CreatedAt:  p.CreatedAt,
		UpdatedAt:  p.UpdatedAt,
	}
}

// Response 返回对外响应形状（含只读 progress），供账本等聚合视图复用。
func (p *Plan) Response() PlanResponse { return p.response() }
