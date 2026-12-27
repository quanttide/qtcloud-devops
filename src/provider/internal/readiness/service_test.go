package readiness

import (
	"testing"

	"github.com/quanttide/qtcloud-devops/provider/internal/plan"
)

func TestPlanDone(t *testing.T) {
	cases := []struct {
		name string
		p    *plan.Plan
		want bool
	}{
		{"nil", nil, false},
		{"空 plan", &plan.Plan{Items: []plan.PlanItem{}}, true},
		{"全未完成", &plan.Plan{Items: []plan.PlanItem{{Title: "a"}}}, false},
		{"混合", &plan.Plan{Items: []plan.PlanItem{{Title: "a", Done: true}, {Title: "b"}}}, false},
		{"全完成", &plan.Plan{Items: []plan.PlanItem{{Done: true}, {Done: true}}}, true},
	}
	for _, c := range cases {
		if got := PlanDone(c.p); got != c.want {
			t.Errorf("%s: PlanDone = %v, 期望 %v", c.name, got, c.want)
		}
	}
}
