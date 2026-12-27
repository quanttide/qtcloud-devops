// Package auth 提供写端点鉴权：校验 qtcloud-auth 令牌并把调用者身份注入请求上下文。
package auth

import (
	"context"
	"net/http"
	"strings"
)

// Identity 是由身份云令牌推导出的调用者身份（/userinfo claims 的子集）。
type Identity struct {
	Subject           string
	Username          string
	PreferredUsername string
	Name              string
	Email             string
	Role              string
}

// ReportedBy 返回写入 reported_by 等来源字段时使用的身份标识：
// preferred_username → username → name → sub。
func (i Identity) ReportedBy() string {
	for _, candidate := range []string{i.PreferredUsername, i.Username, i.Name, i.Subject} {
		if s := strings.TrimSpace(candidate); s != "" {
			return s
		}
	}
	return ""
}

type identityKey struct{}

// WithIdentity 把身份放入上下文（中间件与测试用）。
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, id)
}

// FromContext 从上下文取身份。
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(identityKey{}).(Identity)
	return id, ok
}

// IdentityFrom 从请求上下文取身份（写端点经中间件鉴权后必有）。
func IdentityFrom(r *http.Request) (Identity, bool) {
	if r == nil {
		return Identity{}, false
	}
	return FromContext(r.Context())
}

// ReportedByFromRequest 推导上报来源：已鉴权时取令牌身份（忽略自声明的 fallback），
// 未鉴权（鉴权未启用）时回退到请求体里的 reported_by。
func ReportedByFromRequest(r *http.Request, declared string) string {
	if id, ok := IdentityFrom(r); ok {
		if reportedBy := id.ReportedBy(); reportedBy != "" {
			return reportedBy
		}
	}
	return strings.TrimSpace(declared)
}
