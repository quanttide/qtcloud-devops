// Package artifact 提供构建制品（artifact）登记：每个 (repo, scope, version)
// 记录该版本在 build 阶段的制品清单及元数据。
//
// 数据由 provider 自己持有（quanttide-core storage 的 artifacts 集合），不调用 CLI；
// 与 Git / GitHub 解绑：不登记 commit，不记录 branch / ref 等版本控制概念；
// 只存元数据不存二进制；版本必须先存在于 registry，artifact 不创建版本。
package artifact

import "time"

// Collection 是构建制品登记在 storage 中的集合名（键：artifacts/<id>.json）。
const Collection = "artifacts"

// Artifact 是一个版本在 build 阶段的制品登记（持久化实体）。唯一键 (repo, scope, version)。
type Artifact struct {
	ID         string    `json:"id"`                    // UUID，由 repo.Collection 分配
	Repo       string    `json:"repo"`                  // 仓库名（registry repo.name）
	Scope      string    `json:"scope"`                 // scope 名（registry scope.name）
	Version    string    `json:"version"`               // registry 版本号，不带 scope 前缀
	Prerelease bool      `json:"prerelease"`            // 只读；由 version 推导，口径同 registry.IsPrerelease
	Artifacts  []Item    `json:"artifacts"`             // 制品清单；恒为数组
	ReportedBy string    `json:"reported_by,omitempty"` // 上报来源（ci / agent 等）
	ReportedAt time.Time `json:"reported_at"`           // 最后一次上报时间
	CreatedAt  time.Time `json:"created_at"`            // 首次创建时间，不可变
	UpdatedAt  time.Time `json:"updated_at"`            // 最后修改时间
}

// Item 是一条制品元数据：不存二进制本体，location 只记引用。
type Item struct {
	Name     string `json:"name"`               // 制品名；trim 后非空且在同一 Artifact 内唯一
	Kind     string `json:"kind,omitempty"`     // 制品类型；不做枚举限制
	Digest   string `json:"digest"`             // 内容摘要；trim 后非空
	Location string `json:"location,omitempty"` // 制品位置引用；不存本体
	Size     *int64 `json:"size,omitempty"`     // 制品字节数；提供时 ≥ 0
}
