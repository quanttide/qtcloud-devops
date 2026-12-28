// Package idempotency 为 provider 的写端点提供幂等键（Idempotency-Key）去重。
//
// 客户端（CLI / CI / agent）在写请求（POST / PUT / PATCH / DELETE）上带
// `Idempotency-Key` 头时，中间件按 (幂等键) 记录第一次请求的响应；去重窗口内
// 同键同请求重放原响应（不重复执行处理函数），同键不同请求返回 409。
//
// 记录存于 storage 的 idempotency 集合，键为幂等键的 SHA-256（十六进制），
// 过期记录在下一次同键请求时覆盖，不做后台清理。
package idempotency

import "time"

// Collection 是幂等记录在 storage 中的集合名（键：idempotency/<sha256(key)>.json）。
const Collection = "idempotency"

// Header 是客户端传入的幂等键请求头。
const Header = "Idempotency-Key"

// ReplayHeader 是重放响应时标记「命中幂等记录」的响应头。
const ReplayHeader = "Idempotent-Replayed"

// State 是幂等记录的处理状态。
type State string

const (
	// StatePending 请求正在处理（已占位、尚未写入响应）。
	StatePending State = "pending"
	// StateCompleted 请求已处理完成，响应已记录供重放。
	StateCompleted State = "completed"
)

// Record 是一条幂等请求记录（持久化实体）。ID = sha256(原始幂等键)。
type Record struct {
	ID          string    `json:"id"`                     // sha256(幂等键) 十六进制，小写
	Key         string    `json:"key"`                    // 原始幂等键（trim 后），仅用于排障
	Method      string    `json:"method"`                 // 请求方法
	Path        string    `json:"path"`                   // 请求路径（不含查询串）
	RequestHash string    `json:"request_hash"`           // sha256(method\npath\nbody) 十六进制
	State       State     `json:"state"`                  // pending / completed
	Status      int       `json:"status,omitempty"`       // 首次响应的状态码（completed 时有效）
	ContentType string    `json:"content_type,omitempty"` // 首次响应的 Content-Type
	Body        string    `json:"body,omitempty"`         // 首次响应的响应体（原样字符串）
	CreatedAt   time.Time `json:"created_at"`             // 首次占位时间
	UpdatedAt   time.Time `json:"updated_at"`             // 最后一次写入时间
	ExpiresAt   time.Time `json:"expires_at"`             // 去重窗口截止时间（UTC）；到期后视为不存在
}
