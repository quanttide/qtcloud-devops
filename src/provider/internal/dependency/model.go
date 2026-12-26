// Package dependency 提供跨仓库的 scope 依赖登记：每个 (repo, scope, version)
// 记录该版本依赖哪些 scope（及对位版本），由 CLI / CI 上报。
//
// 数据由 provider 自己持有（quanttide-core storage 的 dependencies 集合），
// 不解析依赖清单、不调用 CLI；只登记账本内（registry 已登记）的量潮 scope；
// 版本必须先存在于 registry，dependency 不创建版本。
package dependency

import "time"

// Collection 是依赖登记在 storage 中的集合名（键：dependencies/<id>.json）。
const Collection = "dependencies"

// Dependency 是一个版本的依赖登记（持久化实体）。唯一键 (repo, scope, version)。
type Dependency struct {
	ID         string          `json:"id"`                   // UUID，由 repo.Collection 分配
	Repo       string          `json:"repo"`                 // 仓库名（registry repo.name）
	Scope      string          `json:"scope"`                // scope 名（registry scope.name）
	Version    string          `json:"version"`              // registry 版本号，不带 scope 前缀
	Prerelease bool            `json:"prerelease"`           // 由 version 推导，口径同 registry.IsPrerelease
	Deps       []DependencyRef `json:"deps"`                 // 依赖目标清单；响应恒为数组
	CreatedBy  string          `json:"created_by,omitempty"` // 首次上报来源（创建时取自 updated_by，不可变）
	CreatedAt  time.Time       `json:"created_at"`           // 首次创建时间，不可变
	UpdatedBy  string          `json:"updated_by,omitempty"` // 最后一次上报来源
	UpdatedAt  time.Time       `json:"updated_at"`           // 最后一次上报时间（每次 PUT 刷新）
}

// DependencyRef 是一个依赖目标：同一 Dependency 内 (repo, scope, type) 唯一。
type DependencyRef struct {
	Repo    string `json:"repo"`              // 目标仓库名（registry repo.name）
	Scope   string `json:"scope"`             // 目标 scope 名（registry scope.name）
	Version string `json:"version,omitempty"` // 目标 registry 版本号，不带 scope 前缀；省略表示只声明关系、不 pin
	Type    string `json:"type"`              // 依赖类型：code（直接代码库引用）/ api（API 间接引用）
}

// 依赖类型枚举（小写）。
const (
	// TypeCode 是直接代码库引用：依赖目标包版本（清单 / lock pin）。
	TypeCode = "code"
	// TypeAPI 是 API 间接引用：依赖目标 scope 的契约 / 对位版本。
	TypeAPI = "api"
)

// ValidType 判断依赖类型是否为合法枚举值。
func ValidType(depType string) bool {
	return depType == TypeCode || depType == TypeAPI
}

// Dependent 是 dependents 反向视图条目：依赖指定 scope 的源记录（按 type 各一条边）。
type Dependent struct {
	Repo          string `json:"repo"`                     // 依赖方仓库名（源记录）
	Scope         string `json:"scope"`                    // 依赖方 scope 名（源记录）
	Version       string `json:"version"`                  // 依赖方版本号（源记录）
	Type          string `json:"type"`                     // 依赖类型：code / api
	TargetVersion string `json:"target_version,omitempty"` // 该源记录里 pin 的目标版本；未 pin 时省略
}

// response 返回对外响应副本：补齐空 deps 为 []（不改变存储实体）。
func (d *Dependency) response() *Dependency {
	out := *d
	if out.Deps == nil {
		out.Deps = []DependencyRef{}
	}
	return &out
}
