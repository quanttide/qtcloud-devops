// Package versiontag 解析与校验版本标签：带可选 scope 前缀的语义化版本
// （如 cli/v0.12.0-alpha.4 与仓库默认 scope 的 v1.0.0）。
//
// 口径与 CLI 的 contract::validate_version / is_prerelease 一致。
package versiontag

import (
	"strings"
	"unicode"
)

// Validate 校验版本标签格式：可选的 `scope/` 前缀 + `vX.Y.Z` + 可选的
// `-prerelease` 后缀（非空且不以点开头）。
func Validate(version string) bool {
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

// IsPrerelease 判断版本标签是否为预发布版：取 scope 后的版本段，带 `-` 后缀即预发布
// （版本格式先经 Validate 校验）。
func IsPrerelease(version string) bool {
	bare := version
	if i := strings.LastIndex(version, "/"); i >= 0 {
		bare = version[i+1:]
	}
	bare = strings.TrimPrefix(bare, "v")
	return strings.Contains(bare, "-")
}

// ScopeOf 提取版本标签的 scope：有 `scope/` 前缀时取前缀；无前缀时归属 defaultScope
// （仓库默认 scope，由 registry 的 Repo.default_scope 提供，不再硬编码 root）。
func ScopeOf(version, defaultScope string) string {
	if pos := strings.Index(version, "/"); pos > 0 {
		return version[:pos]
	}
	return defaultScope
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
