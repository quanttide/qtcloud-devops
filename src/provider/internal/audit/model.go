// Package audit 提供审计报告上报与聚合（POST/GET /audits）以及发布合规审计云视图
// （GET /release-audits）。
//
// provider 只存储与聚合 test / build 审计报告，不重算、不调用 CLI；
// 发布合规视图对照账本四件套、最新审计报告与 release 状态生成合规检查项。
package audit

import "time"

// Collection 是审计报告在 storage 中的集合名（键：audits/<id>.json）。
const Collection = "audits"

// DefaultRepo 是审计报告的默认仓库（请求未提供 repo 且存量记录缺 repo 时按它读取）。
const DefaultRepo = "qtcloud-devops"

// Kind 是审计报告类型。
type Kind string

const (
	// KindTest 测试质量审计报告。
	KindTest Kind = "test"
	// KindBuild 构建审计报告。
	KindBuild Kind = "build"
)

// Valid 判断审计类型是否为合法枚举值。
func (k Kind) Valid() bool {
	switch k {
	case KindTest, KindBuild:
		return true
	}
	return false
}

// Item 是审计报告里的一条检查项。
type Item struct {
	Name   string `json:"name"`             // 检查项名；trim 后非空且同一报告内唯一
	Passed bool   `json:"passed"`           // 该项是否通过
	Detail string `json:"detail,omitempty"` // 检查说明 / 证据
}

// Report 是一条审计报告（持久化实体）。
type Report struct {
	ID         string    `json:"id"`
	Repo       string    `json:"repo"`
	Scope      string    `json:"scope"`
	Version    string    `json:"version,omitempty"`     // 可选；registry 版本号（不带 scope 前缀）
	Prerelease bool      `json:"prerelease"`            // 由 version 推导；version 为空时为 false
	Kind       Kind      `json:"kind"`                  // test / build
	Passed     bool      `json:"passed"`                // 总体结论；省略时按 items 聚合
	Items      []Item    `json:"items"`                 // 检查项；恒为数组
	ReportedBy string    `json:"reported_by,omitempty"` // 上报来源（鉴权开启时由令牌身份推导）
	CreatedAt  time.Time `json:"created_at"`            // 创建时间，不可变
	UpdatedAt  time.Time `json:"updated_at"`            // 最后修改时间
}

// ListResponse 是 GET /audits 的聚合响应：按过滤条件统计并通过数量并列出报告（新的在前）。
type ListResponse struct {
	Total   int      `json:"total"`
	Passed  int      `json:"passed"`
	Failed  int      `json:"failed"`
	Reports []Report `json:"reports"`
}

// Check 是发布合规审计的一项检查结果。
type Check struct {
	Name   string `json:"name"`   // 检查项：plan / revision / artifact / use_case / audit_test / audit_build / release_status
	Passed bool   `json:"passed"` // 是否通过
	Detail string `json:"detail"` // 说明
}

// ReleaseAudit 是一条发布记录对应的合规审计视图。
type ReleaseAudit struct {
	Repo          string  `json:"repo"`
	Scope         string  `json:"scope"`
	Version       string  `json:"version"` // release 记录中的 version 键（带 scope 前缀，或默认 scope 的裸版本）
	Prerelease    bool    `json:"prerelease"`
	ReleaseStatus string  `json:"release_status"` // staged / published / yanked
	Checks        []Check `json:"checks"`
	Passed        bool    `json:"passed"` // 全部检查项通过时为 true
}
