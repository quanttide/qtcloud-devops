// Package release 记录发布信息：发布记录的结构、生命周期与持久化。
//
// 结构与 CLI 的 release 设计对齐：
//   - 一条记录对应一个版本号：带 scope 前缀（`cli/v0.12.0-alpha.4`）或仓库默认 scope
//     （如 `v1.0.0`，scope 取自仓库注册表的 `default_scope`，不再硬编码 root）；
//   - 记录属于某个仓库（repo），存量记录缺省按 qtcloud-devops 读取；
//   - 生命周期状态机：Staged（已标记，等待验证）→ Published（已上线）→ Yanked（已撤回，终态）；
//   - 标准字段：id（UUID）、created_at、updated_at、reported_by；
//   - 版本号格式与预发布判断复用 versiontag 的口径。
//
// provider 自己持有发布记录（quanttide-core storage 的 releases 集合），不调用 CLI。
package release

import "time"

// DefaultRepo 是发布记录的默认仓库：创建时未提供 repo 与存量记录缺少 repo 时按它读取。
const DefaultRepo = "qtcloud-devops"

// Status 是发布记录的生命周期状态。
type Status string

const (
	// StatusStaged 已标记版本（等待验证），对应 CLI 的预发布 stage。
	StatusStaged Status = "staged"
	// StatusPublished 已正式上线。
	StatusPublished Status = "published"
	// StatusYanked 已撤回，终态不可逆。
	StatusYanked Status = "yanked"
)

// Valid 判断状态是否为合法枚举值。
func (s Status) Valid() bool {
	switch s {
	case StatusStaged, StatusPublished, StatusYanked:
		return true
	}
	return false
}

// Release 是一条发布记录（持久化实体）。
type Release struct {
	ID         string    `json:"id"`                    // UUID，全局唯一（由 repo.Collection 分配）
	Repo       string    `json:"repo"`                  // 仓库名（registry repo.name）；存量记录缺省按 DefaultRepo 读取
	Scope      string    `json:"scope"`                 // 契约 scope 名（带前缀取前缀，无前缀取仓库 default_scope）
	Version    string    `json:"version"`               // 版本号：cli/v0.12.0-alpha.4 或 v1.0.0
	Prerelease bool      `json:"prerelease"`            // 是否预发布（-alpha/-beta/-rc 后缀）
	Status     Status    `json:"status"`                // staged / published / yanked
	Notes      string    `json:"notes,omitempty"`       // 发布说明（CHANGELOG 版本段）
	ReportedBy string    `json:"reported_by,omitempty"` // 发布者 / 最后写入身份（鉴权开启时由令牌身份推导）
	CreatedAt  time.Time `json:"created_at"`            // 创建时间，不可变
	UpdatedAt  time.Time `json:"updated_at"`            // 最后状态变更时间
}
