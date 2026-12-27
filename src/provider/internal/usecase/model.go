// Package usecase 提供用例（use case）登记：每个 (repo, scope, version)
// 记录该版本在 test 阶段的用例清单、验证结论与证据引用。
//
// 数据由 provider 自己持有（quanttide-core storage 的 use_cases 集合），不调用 CLI；
// 与 Git / GitHub 解绑：不登记 commit，不记录 branch / ref 等版本控制概念；
// 版本必须先存在于 registry，usecase 不创建版本。
package usecase

import "time"

// Collection 是用例登记在 storage 中的集合名（键：use_cases/<id>.json）。
const Collection = "use_cases"

// UseCase 是一个版本在 test 阶段的用例登记（持久化实体）。唯一键 (repo, scope, version)。
type UseCase struct {
	ID         string        `json:"id"`                    // UUID，由 repo.Collection 分配
	Repo       string        `json:"repo"`                  // 仓库名（registry repo.name）
	Scope      string        `json:"scope"`                 // scope 名（registry scope.name）
	Version    string        `json:"version"`               // registry 版本号，不带 scope 前缀
	Prerelease bool          `json:"prerelease"`            // 只读；由 version 推导，口径同 registry.IsPrerelease
	Cases      []UseCaseItem `json:"cases"`                 // 用例清单；恒为数组
	ReportedBy string        `json:"reported_by,omitempty"` // 上报来源（ci / agent 等）
	ReportedAt time.Time     `json:"reported_at"`           // 最后一次上报时间
	CreatedAt  time.Time     `json:"created_at"`            // 首次创建时间，不可变
	UpdatedAt  time.Time     `json:"updated_at"`            // 最后修改时间
}

// UseCaseItem 是一条用例；跨次上报用 key 对应同一用例。
type UseCaseItem struct {
	Key      string `json:"key"`                // 用例标识；trim 后非空且在同一 UseCase 内唯一
	Title    string `json:"title"`              // 用例描述；trim 后非空
	Status   string `json:"status"`             // 验证结论：planned / passed / failed / skipped
	Evidence string `json:"evidence,omitempty"` // 验证证据引用；不做格式限制
}

// 用例状态枚举（小写）。
const (
	StatusPlanned = "planned"
	StatusPassed  = "passed"
	StatusFailed  = "failed"
	StatusSkipped = "skipped"
)

// ValidStatus 判断状态是否为合法枚举值（空值不在此判断，由调用方决定是否允许）。
func ValidStatus(status string) bool {
	switch status {
	case StatusPlanned, StatusPassed, StatusFailed, StatusSkipped:
		return true
	}
	return false
}

// Summary 是只读计算的用例状态计数（仅响应返回，不持久化）。
type Summary struct {
	Total   int `json:"total"`
	Planned int `json:"planned"`
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
}

// UseCaseResponse 是 use case 的对外响应形状：UseCase 字段 + 只读 summary。
type UseCaseResponse struct {
	ID         string        `json:"id"`
	Repo       string        `json:"repo"`
	Scope      string        `json:"scope"`
	Version    string        `json:"version"`
	Prerelease bool          `json:"prerelease"`
	Cases      []UseCaseItem `json:"cases"`
	Summary    Summary       `json:"summary"`
	ReportedBy string        `json:"reported_by,omitempty"`
	ReportedAt time.Time     `json:"reported_at"`
	CreatedAt  time.Time     `json:"created_at"`
	UpdatedAt  time.Time     `json:"updated_at"`
}

// computeSummary 计算用例状态计数：total = len(cases)，各状态分别计数。
func computeSummary(cases []UseCaseItem) Summary {
	s := Summary{Total: len(cases)}
	for _, c := range cases {
		switch c.Status {
		case StatusPlanned:
			s.Planned++
		case StatusPassed:
			s.Passed++
		case StatusFailed:
			s.Failed++
		case StatusSkipped:
			s.Skipped++
		}
	}
	return s
}

// response 组装对外响应：补齐空 cases 为 [] 并附加只读 summary。
func (t *UseCase) response() UseCaseResponse {
	cases := t.Cases
	if cases == nil {
		cases = []UseCaseItem{}
	}
	return UseCaseResponse{
		ID:         t.ID,
		Repo:       t.Repo,
		Scope:      t.Scope,
		Version:    t.Version,
		Prerelease: t.Prerelease,
		Cases:      cases,
		Summary:    computeSummary(cases),
		ReportedBy: t.ReportedBy,
		ReportedAt: t.ReportedAt,
		CreatedAt:  t.CreatedAt,
		UpdatedAt:  t.UpdatedAt,
	}
}

// Response 返回对外响应形状（含只读 summary），供账本等聚合视图复用。
func (t *UseCase) Response() UseCaseResponse { return t.response() }
