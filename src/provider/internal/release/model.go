// Package release 记录发布信息：发布记录的结构、生命周期与持久化。
//
// 结构与 CLI 的 release 设计对齐：
//   - 一条记录对应一个带 scope 前缀的版本标签（`cli/v0.12.0-alpha.4` 或根 scope 的 `v1.0.0`）；
//   - 生命周期状态机：Staged（已标记，等待验证）→ Published（已上线）→ Retired（已退役，终态）；
//   - 标准字段：id（UUID）、created_at、updated_at；
//   - 版本标签格式与预发布判断复用 CLI 的口径（validate_version / is_prerelease）。
//
// provider 自己持有发布记录（quanttide-core storage 的 releases 集合），不调用 CLI。
package release

import (
	"strings"
	"time"
	"unicode"
)

// Status 是发布记录的生命周期状态。
type Status string

const (
	// StatusStaged 已标记版本（等待验证），对应 CLI 的预发布 stage。
	StatusStaged Status = "staged"
	// StatusPublished 已正式上线（标签推送 + GitHub Release）。
	StatusPublished Status = "published"
	// StatusRetired 已退役，终态不可逆。
	StatusRetired Status = "retired"
)

// RootScope 是根 scope 的展示名，对齐 CLI release status 的输出。
const RootScope = "(root)"

// Valid 判断状态是否为合法枚举值。
func (s Status) Valid() bool {
	switch s {
	case StatusStaged, StatusPublished, StatusRetired:
		return true
	}
	return false
}

// Release 是一条发布记录（持久化实体）。
type Release struct {
	ID         string    `json:"id"`              // UUID，全局唯一（由 repo.Collection 分配）
	Scope      string    `json:"scope"`           // 契约 scope 名；根 scope 为 "(root)"
	Version    string    `json:"version"`         // 版本标签：cli/v0.12.0-alpha.4 或 v1.0.0
	Prerelease bool      `json:"prerelease"`      // 是否预发布（-alpha/-beta/-rc 后缀）
	Status     Status    `json:"status"`          // staged / published / retired
	Notes      string    `json:"notes,omitempty"` // 发布说明（CHANGELOG 版本段）
	CreatedAt  time.Time `json:"created_at"`      // 创建时间，不可变
	UpdatedAt  time.Time `json:"updated_at"`      // 最后状态变更时间
}

// ValidateVersion 校验版本标签格式，规则对齐 CLI 的 contract::validate_version：
// 可选的 `scope/` 前缀 + `vX.Y.Z` + 可选的 `-prerelease` 后缀。
func ValidateVersion(version string) bool {
	if version == "" {
		return false
	}
	ver := version
	if pos := strings.Index(version, "/"); pos >= 0 {
		if !validScope(version[:pos]) {
			return false
		}
		ver = version[pos+1:]
	}
	withoutV, ok := strings.CutPrefix(ver, "v")
	if !ok {
		return false
	}
	semver := withoutV
	if dash := strings.Index(withoutV, "-"); dash >= 0 {
		pre := withoutV[dash+1:]
		if pre == "" || strings.HasPrefix(pre, ".") {
			return false
		}
		semver = withoutV[:dash]
	}
	parts := strings.Split(semver, ".")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if part == "" || !asciiDigits(part) {
			return false
		}
	}
	return true
}

// validScope 校验 scope 名：字母、数字、下划线、点、连字符。
func validScope(scope string) bool {
	if scope == "" {
		return false
	}
	for _, r := range scope {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '.' || r == '-') {
			return false
		}
	}
	return true
}

func asciiDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ScopeOf 从版本标签提取 scope 名；无 scope 前缀时为 "(root)"。
func ScopeOf(version string) string {
	if pos := strings.Index(version, "/"); pos > 0 {
		return version[:pos]
	}
	return RootScope
}

// IsPrerelease 判断版本标签是否为预发布版，对齐 CLI 的 is_prerelease：
// 取 scope 后的版本段，带 `-` 后缀即预发布（版本格式先经 ValidateVersion 校验）。
func IsPrerelease(version string) bool {
	bare := version
	if i := strings.LastIndex(version, "/"); i >= 0 {
		bare = version[i+1:]
	}
	bare = strings.TrimPrefix(bare, "v")
	return strings.Contains(bare, "-")
}
