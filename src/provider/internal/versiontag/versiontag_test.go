package versiontag

import "testing"

func TestValidate(t *testing.T) {
	cases := map[string]bool{
		"v1.0.0":               true,
		"cli/v0.12.0-alpha.4":  true,
		"provider/v0.1.0-rc.1": true,
		"v10.20.30":            true,
		"":                     false,
		"1.0.0":                false, // 缺 v 前缀
		"v1.0":                 false, // 非三段
		"v1.0.0-":              false, // 预发布为空
		"v1.0.0-.1":            false, // 预发布点开头
		"v1.x.0":               false, // 非数字
		"cli/sub/v1.0.0":       false, // scope 不含 /
		"/v1.0.0":              false, // scope 为空
		"bad scope/v1.0.0":     false, // scope 含空格
	}
	for v, want := range cases {
		if got := Validate(v); got != want {
			t.Errorf("Validate(%q) = %v, 期望 %v", v, got, want)
		}
	}
}

func TestScopeOf(t *testing.T) {
	cases := []struct {
		version, defaultScope, want string
	}{
		{"cli/v0.12.0-alpha.4", "root", "cli"},
		{"v1.0.0", "root", "root"},
		{"v1.0.0", "trunk", "trunk"}, // 无前缀按仓库默认 scope，而非 root 硬编码
		{"studio/v0.1.0", "root", "studio"},
	}
	for _, c := range cases {
		if got := ScopeOf(c.version, c.defaultScope); got != c.want {
			t.Errorf("ScopeOf(%q, %q) = %q, 期望 %q", c.version, c.defaultScope, got, c.want)
		}
	}
}

func TestIsPrerelease(t *testing.T) {
	cases := map[string]bool{
		"v1.0.0-alpha.1":       true,
		"cli/v0.12.0-rc.2":     true,
		"provider/v0.1.0-beta": true,
		"v1.0.0":               false,
		"provider/v0.1.1":      false,
	}
	for v, want := range cases {
		if got := IsPrerelease(v); got != want {
			t.Errorf("IsPrerelease(%q) = %v, 期望 %v", v, got, want)
		}
	}
}
