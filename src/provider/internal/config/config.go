// Package config 集中读取 provider 的环境变量配置。
//
// 持久化沿用 quanttide-core storage 的语义：QDEV_OPS_STORAGE_DRIVER 选驱动
// （默认 file），QDEV_OPS_STORAGE_PATH 是 file 驱动的数据目录、oss 驱动的桶名；
// 契约对象键由 QDEV_OPS_CONTRACT_KEY 指定（默认 contract.yaml）。
// OSS 连接信息沿用组织统一前缀 QTCLOUD_OSS_*。
package config

import (
	"strings"
	"time"

	coreconfig "github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/config"
)

// Config 是服务端全部配置。
type Config struct {
	// ListenAddr 监听地址，形如 ":8080"（QDEV_OPS_ADDR）。
	ListenAddr string

	// 发布记录持久化：file（默认）| oss（QDEV_OPS_STORAGE_DRIVER / QDEV_OPS_STORAGE_PATH）。
	StorageDriver string
	StoragePath   string

	// 契约在持久层的对象键（QDEV_OPS_CONTRACT_KEY，默认 contract.yaml）。
	ContractKey string

	// OSS 连接信息（仅 oss 驱动需要，组织统一前缀 QTCLOUD_OSS_*）。
	OSSEndpoint        string
	OSSAccessKeyID     string
	OSSAccessKeySecret string

	// AllowedOrigins 是 CORS 白名单（逗号分隔）；为空时由 core httpx.CORS 放行任意来源。
	AllowedOrigins []string

	// 写端点鉴权：QDEV_OPS_AUTH_ENABLED（默认 false）；开启后 POST / PUT / PATCH / DELETE
	// 须携带 qtcloud-auth 令牌（Authorization: Bearer），读端点保持公开。
	AuthEnabled bool
	// 身份云地址（QDEV_OPS_AUTH_ISSUER，默认 https://api.quanttide.com/qtcloud-auth）；
	// 过渡期令牌校验走 {issuer}/userinfo（introspect/JWKS 待 qtcloud-auth provider v0.2.0）。
	AuthIssuer string
	// 令牌校验请求超时（QDEV_OPS_AUTH_TIMEOUT，默认 10s）。
	AuthTimeout time.Duration
	// 令牌校验结果缓存时长（QDEV_OPS_AUTH_CACHE_TTL，默认 5m）；<=0 关闭缓存。
	AuthCacheTTL time.Duration

	// 写端点幂等键去重窗口（QDEV_OPS_IDEMPOTENCY_TTL，默认 24h）；<=0 关闭幂等。
	// 开启后写请求带 Idempotency-Key 头时按幂等键去重与重放（见 docs/idempotency.md）。
	IdempotencyTTL time.Duration

	// LLM（DeepSeek）接入：ROADMAP/TODO Markdown 导出/导入。
	// 配置沿用 quanttide-agent 惯例：LLM_API_KEY（回退 DEEPSEEK_API_KEY）、
	// LLM_BASE_URL（默认 https://api.deepseek.com）、LLM_MODEL（默认 deepseek-v4-flash）；
	// QDEV_OPS_LLM_TIMEOUT 为单次调用超时（默认 30s）。未配置密钥时启动告警、相关端点返回 503。
	LLMAPIKey  string
	LLMBaseURL string
	LLMModel   string
	LLMTimeout time.Duration
}

// Warnings 返回启动期配置告警（如鉴权配置缺失、LLM 未配置），由 main 打印。
func (c *Config) Warnings() []string {
	warnings := make([]string, 0, 3)
	if !c.AuthEnabled {
		warnings = append(warnings, "写端点鉴权未启用（QDEV_OPS_AUTH_ENABLED 未开启）：匿名请求可写")
	}
	if c.AuthEnabled && c.AuthIssuer == "" {
		warnings = append(warnings, "写端点鉴权已启用但未配置身份云地址（QDEV_OPS_AUTH_ISSUER）：写端点将无法校验令牌")
	}
	if strings.TrimSpace(c.LLMAPIKey) == "" {
		warnings = append(warnings, "LLM 未配置（LLM_API_KEY / DEEPSEEK_API_KEY 未设置）：ROADMAP/TODO Markdown 接口将返回 503 llm_unavailable")
	}
	return warnings
}

// Load 从环境变量加载配置，缺失时使用默认值。
func Load() *Config {
	env := coreconfig.OS()
	llmAPIKey := env.String("LLM_API_KEY", "")
	if llmAPIKey == "" {
		llmAPIKey = env.String("DEEPSEEK_API_KEY", "")
	}
	return &Config{
		ListenAddr:         env.String("QDEV_OPS_ADDR", ":8080"),
		StorageDriver:      env.String("QDEV_OPS_STORAGE_DRIVER", "file"),
		StoragePath:        env.String("QDEV_OPS_STORAGE_PATH", "data"),
		ContractKey:        env.String("QDEV_OPS_CONTRACT_KEY", "contract.yaml"),
		OSSEndpoint:        env.String("QTCLOUD_OSS_ENDPOINT", "oss-cn-hangzhou.aliyuncs.com"),
		OSSAccessKeyID:     env.String("QTCLOUD_OSS_ACCESS_KEY_ID", ""),
		OSSAccessKeySecret: env.String("QTCLOUD_OSS_ACCESS_KEY_SECRET", ""),
		AllowedOrigins:     splitComma(env.String("QDEV_OPS_ALLOWED_ORIGINS", "")),
		AuthEnabled:        env.Bool("QDEV_OPS_AUTH_ENABLED", false),
		AuthIssuer:         env.BaseURL("QDEV_OPS_AUTH_ISSUER", "https://api.quanttide.com/qtcloud-auth"),
		AuthTimeout:        env.Duration("QDEV_OPS_AUTH_TIMEOUT", 10*time.Second),
		AuthCacheTTL:       env.Duration("QDEV_OPS_AUTH_CACHE_TTL", 5*time.Minute),
		IdempotencyTTL:     env.Duration("QDEV_OPS_IDEMPOTENCY_TTL", 24*time.Hour),
		LLMAPIKey:          llmAPIKey,
		LLMBaseURL:         env.BaseURL("LLM_BASE_URL", "https://api.deepseek.com"),
		LLMModel:           env.String("LLM_MODEL", "deepseek-v4-flash"),
		LLMTimeout:         env.Duration("QDEV_OPS_LLM_TIMEOUT", 30*time.Second),
	}
}

// splitComma 拆分逗号分隔的配置项，忽略空项。
func splitComma(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
