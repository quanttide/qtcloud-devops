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

	"github.com/quanttide/qtcloud-devops/provider/internal/release"
)

// 注册表在 storage 中的集合名（键：<集合>/<id>.json）。
const (
	CollectionRepos    = "repos"
	CollectionScopes   = "scopes"
	CollectionVersions = "versions"
)

// Repo 是一个仓库（如 qtcloud-devops）。
type Repo struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	URL         string    `json:"url,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Scope 是仓库下的一个 scope（如 cli、provider、studio）。
type Scope struct {
	ID        string    `json:"id"`
	Repo      string    `json:"repo"`
	Name      string    `json:"name"`
	Dir       string    `json:"dir,omitempty"`
	Language  string    `json:"language,omitempty"`
	Package   string    `json:"package,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Version 是某个 scope 下的一个版本（如 cli 的 v0.12.0）。
type Version struct {
	ID         string    `json:"id"`
	Repo       string    `json:"repo"`
	Scope      string    `json:"scope"`
	Version    string    `json:"version"`
	Prerelease bool      `json:"prerelease"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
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
// 不带 scope 前缀（scope 已在路径上单独表达）；规则复用 release 的版本标签口径。
func ValidateVersion(version string) bool {
	if strings.Contains(version, "/") {
		return false
	}
	return release.ValidateVersion(version)
}

// IsPrerelease 判断版本号是否为预发布版，口径同 release。
func IsPrerelease(version string) bool {
	return release.IsPrerelease(version)
}
