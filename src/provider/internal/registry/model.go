// Package registry 提供仓库（repo）、scope 与版本（version）注册表：
// 仓库（如 qtcloud-devops）→ scope（如 cli）→ 版本（如 v0.12.0）。
//
// 数据由 provider 自己持有（quanttide-core storage 的 repos / scopes /
// versions 集合），不调用 CLI；供 Web 端与 CLI 查询。
package registry

import (
	"strings"
	"time"
	"unicode"

	"github.com/quanttide/qtcloud-devops/provider/internal/versiontag"
)

// 注册表在 storage 中的集合名（键：<集合>/<id>.json）。
const (
	CollectionRepos    = "repos"
	CollectionScopes   = "scopes"
	CollectionVersions = "versions"
)

// DefaultScopeName 是仓库默认 scope 的缺省值（本仓为 root）：
// 仓库记录未显式声明 default_scope（含存量记录）时按它读取。
const DefaultScopeName = "root"

// Repo 是一个仓库（如 qtcloud-devops）。
type Repo struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	DefaultScope string    `json:"default_scope"` // 仓库默认 scope：无 scope 前缀版本归属它（如 root）
	Description  string    `json:"description,omitempty"`
	URL          string    `json:"url,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Scope 是仓库下的一个 scope（如 cli、provider、studio）。
type Scope struct {
	ID         string    `json:"id"`
	Repo       string    `json:"repo"`
	Name       string    `json:"name"`
	Dir        string    `json:"dir,omitempty"`
	Language   string    `json:"language,omitempty"`
	Package    string    `json:"package,omitempty"`
	CIWorkflow string    `json:"ci_workflow,omitempty"` // 契约 ci_workflow 的登记副本，供漂移检测对照
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// ReservedScopeName 是保留 scope 名：`GET /repos/{repo}/scopes/drift` 是漂移检测路由，
// 同名 scope 会被该字面路由遮蔽，创建 scope 时拒绝。
const ReservedScopeName = "drift"

// Lifecycle 是版本的生命周期状态。
type Lifecycle string

const (
	// LifecyclePlanned 已规划（默认）：版本已登记、尚未发布。
	LifecyclePlanned Lifecycle = "planned"
	// LifecycleReleased 已发布。
	LifecycleReleased Lifecycle = "released"
	// LifecycleYanked 已撤回。
	LifecycleYanked Lifecycle = "yanked"
)

// Valid 判断生命周期是否为合法枚举值。
func (l Lifecycle) Valid() bool {
	switch l {
	case LifecyclePlanned, LifecycleReleased, LifecycleYanked:
		return true
	}
	return false
}

// Version 是某个 scope 下的一个版本（如 cli 的 v0.12.0）。
type Version struct {
	ID         string    `json:"id"`
	Repo       string    `json:"repo"`
	Scope      string    `json:"scope"`
	Version    string    `json:"version"`
	Prerelease bool      `json:"prerelease"`
	Lifecycle  Lifecycle `json:"lifecycle"` // 生命周期：planned / released / yanked
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// normalizeLifecycle 归一化存量版本记录：未记录 lifecycle 时按 planned 读取。
func normalizeLifecycle(l Lifecycle) Lifecycle {
	if strings.TrimSpace(string(l)) == "" {
		return LifecyclePlanned
	}
	return l
}

// normalizeRepo 归一化仓库记录：未声明 default_scope（含存量记录）时按 DefaultScopeName 读取。
func normalizeRepo(rec *Repo) {
	if strings.TrimSpace(rec.DefaultScope) == "" {
		rec.DefaultScope = DefaultScopeName
	}
}

// ValidName 校验仓库名 / scope 名：字母、数字、下划线、点、连字符、括号。
func ValidName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_.-()", r)) {
			return false
		}
	}
	return true
}

// ValidateVersion 校验 scope 的版本号：vX.Y.Z 语义化版本（可带预发布后缀），
// 不带 scope 前缀（scope 已在路径上单独表达）；规则复用版本标签口径。
func ValidateVersion(version string) bool {
	if strings.Contains(version, "/") {
		return false
	}
	return versiontag.Validate(version)
}

// IsPrerelease 判断版本号是否为预发布版，口径同 versiontag。
func IsPrerelease(version string) bool {
	return versiontag.IsPrerelease(version)
}
