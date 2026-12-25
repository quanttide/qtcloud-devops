package plan

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// ═══════════════════════════════════════════════════════════════════════
// 纯函数：分类校验、进度计算、响应形状
// ═══════════════════════════════════════════════════════════════════════

func TestValidCategory(t *testing.T) {
	for _, c := range []string{"added", "changed", "fixed", "removed", "deprecated", "security"} {
		if !ValidCategory(c) {
			t.Errorf("ValidCategory(%q) = false, 期望 true", c)
		}
	}
	for _, c := range []string{"", "Added", "FEAT", "chore", "added "} {
		if ValidCategory(c) {
			t.Errorf("ValidCategory(%q) = true, 期望 false", c)
		}
	}
}

func TestComputeProgress(t *testing.T) {
	cases := []struct {
		name  string
		items []PlanItem
		want  Progress
	}{
		{"空 plan", nil, Progress{Done: 0, Total: 0}},
		{"全未完成", []PlanItem{{Title: "a"}, {Title: "b"}}, Progress{Done: 0, Total: 2}},
		{"混合", []PlanItem{{Title: "a", Done: true}, {Title: "b"}}, Progress{Done: 1, Total: 2}},
		{"全完成", []PlanItem{{Done: true}, {Done: true}}, Progress{Done: 2, Total: 2}},
	}
	for _, tc := range cases {
		if got := computeProgress(tc.items); got != tc.want {
			t.Errorf("%s: computeProgress = %+v, 期望 %+v", tc.name, got, tc.want)
		}
	}
}

func TestResponseNormalizesItemsAndProgress(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	p := &Plan{
		ID:        "p1",
		Repo:      "qtcloud-devops",
		Scope:     "cli",
		Version:   "v0.14.0",
		Items:     nil,
		CreatedAt: now,
		UpdatedAt: now,
	}
	raw, err := json.Marshal(p.response())
	if err != nil {
		t.Fatalf("编码响应失败: %v", err)
	}
	if !strings.Contains(string(raw), `"items":[]`) {
		t.Errorf("空 items 应编码为 []，得到 %s", raw)
	}
	if !strings.Contains(string(raw), `"progress":{"done":0,"total":0}`) {
		t.Errorf("应带 progress 0/0，得到 %s", raw)
	}
	if strings.Contains(string(raw), `"id":"p1"`) == false {
		t.Errorf("应保留标准字段，得到 %s", raw)
	}
}
