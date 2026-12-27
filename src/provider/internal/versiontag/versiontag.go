// Package versiontag 解析与校验版本标签：带可选 scope 前缀的语义化版本
// （如 cli/v0.12.0-alpha.4 与仓库默认 scope 的 v1.0.0）。
//
// 口径与 CLI 的 contract::validate_version / is_prerelease 一致。
package versiontag

import (
	"strconv"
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

// Bare 去掉可选的 scope 前缀，返回版本号本体（如 cli/v0.12.0 → v0.12.0）。
func Bare(version string) string {
	if pos := strings.Index(version, "/"); pos > 0 {
		return version[pos+1:]
	}
	return version
}

// ReleaseVersion 构造 release 记录中的 version 键：scope 为仓库默认 scope 时用不带前缀的版本
// （如 v1.0.0），否则用 scope/version（如 cli/v0.12.0）。
func ReleaseVersion(scope, version, defaultScope string) string {
	if scope == "" || scope == defaultScope {
		return version
	}
	return scope + "/" + version
}

// Compare 按语义化版本比较两个版本标签（忽略 scope 前缀）：a < b 返回 -1，相等 0，a > b 返回 1。
// 非法版本退化为字典序比较，保证排序稳定。
func Compare(a, b string) int {
	an, ap, aok := parseBare(a)
	bn, bp, bok := parseBare(b)
	if !aok || !bok {
		return strings.Compare(a, b)
	}
	for i := 0; i < 3; i++ {
		if an[i] != bn[i] {
			if an[i] < bn[i] {
				return -1
			}
			return 1
		}
	}
	return comparePrerelease(ap, bp)
}

// parseBare 解析裸版本号（vX.Y.Z[-prerelease]）。
func parseBare(version string) (nums [3]int, pre string, ok bool) {
	bare := strings.TrimPrefix(Bare(version), "v")
	if dash := strings.Index(bare, "-"); dash >= 0 {
		pre = bare[dash+1:]
		bare = bare[:dash]
	}
	parts := strings.Split(bare, ".")
	if len(parts) != 3 {
		return nums, "", false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nums, "", false
		}
		nums[i] = n
	}
	return nums, pre, true
}

// comparePrerelease 比较预发布后缀：有后缀 < 无后缀（正式版）；逐段比较，数字段按数值、
// 数字段 < 非数字段、非数字段按字典序；公共前缀相同则段数多者更大。
func comparePrerelease(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		ai, aerr := strconv.Atoi(as[i])
		bi, berr := strconv.Atoi(bs[i])
		switch {
		case aerr == nil && berr == nil:
			if ai < bi {
				return -1
			}
			return 1
		case aerr == nil:
			return -1
		case berr == nil:
			return 1
		default:
			return strings.Compare(as[i], bs[i])
		}
	}
	if len(as) < len(bs) {
		return -1
	}
	return 1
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
