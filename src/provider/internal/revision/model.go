// Package revision 提供代码修订（revision）登记：每个 (repo, scope, version)
// 记录该版本在 develop 阶段的修订说明与相关 scope 的版本对位。
//
// 数据由 provider 自己持有（quanttide-core storage 的 revisions 集合），不调用 CLI；
// 与 Git / GitHub 解绑：不登记 commit，不记录 branch / ref 等版本控制概念；
// 版本必须先存在于 registry，revision 不创建版本。
package revision

import "time"

// Collection 是修订登记在 storage 中的集合名（键：revisions/<id>.json）。
const Collection = "revisions"

// Revision 是一个版本在 develop 阶段的修订登记（持久化实体）。唯一键 (repo, scope, version)。
type Revision struct {
	ID         string     `json:"id"`                    // UUID，由 repo.Collection 分配
	Repo       string     `json:"repo"`                  // 仓库名（registry repo.name）
	Scope      string     `json:"scope"`                 // scope 名（registry scope.name）
	Version    string     `json:"version"`               // registry 版本号，不带 scope 前缀
	Prerelease bool       `json:"prerelease"`            // 只读；由 version 推导，口径同 registry.IsPrerelease
	Notes      string     `json:"notes,omitempty"`       // 本次修订说明
	Scopes     []ScopeRef `json:"scopes"`                // 相关 scope 的版本对位；恒为数组
	ReportedBy string     `json:"reported_by,omitempty"` // 上报来源（cli / ci / agent 等）
	ReportedAt time.Time  `json:"reported_at"`           // 最后一次上报时间
	CreatedAt  time.Time  `json:"created_at"`            // 首次创建时间，不可变
	UpdatedAt  time.Time  `json:"updated_at"`            // 最后修改时间
}

// ScopeRef 是相关 scope 的版本对位条目。
type ScopeRef struct {
	Scope   string `json:"scope"`             // scope 名；trim 后非空且符合 registry.ValidName
	Version string `json:"version,omitempty"` // 该 scope 的 registry 版本号；可省略
}
