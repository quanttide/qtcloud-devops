package config

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

var envKeys = []string{
	"QDEV_OPS_ADDR",
	"QDEV_OPS_STORAGE_DRIVER",
	"QDEV_OPS_STORAGE_PATH",
	"QDEV_OPS_ALLOWED_ORIGINS",
	"QDEV_OPS_AUTH_ENABLED",
	"QDEV_OPS_AUTH_ISSUER",
	"QDEV_OPS_AUTH_TIMEOUT",
	"QDEV_OPS_AUTH_CACHE_TTL",
	"QDEV_OPS_IDEMPOTENCY_TTL",
	"LLM_API_KEY",
	"DEEPSEEK_API_KEY",
	"LLM_BASE_URL",
	"LLM_MODEL",
	"QDEV_OPS_LLM_TIMEOUT",
}

func TestLoadDefaults(t *testing.T) {
	for _, k := range envKeys {
		t.Setenv(k, "")
	}
	cfg := Load()
	if cfg.ListenAddr != ":8080" {
		t.Errorf("ListenAddr = %q, 期望 :8080", cfg.ListenAddr)
	}
	if cfg.StorageDriver != "file" || cfg.StoragePath != "data" {
		t.Errorf("存储配置 = %q/%q, 期望 file/data", cfg.StorageDriver, cfg.StoragePath)
	}
	if len(cfg.AllowedOrigins) != 0 {
		t.Errorf("CORS 默认应为空: %+v", cfg)
	}
	if cfg.AuthEnabled {
		t.Error("AuthEnabled 默认应为 false")
	}
	if cfg.AuthIssuer != "https://api.quanttide.com/qtcloud-auth" {
		t.Errorf("AuthIssuer = %q", cfg.AuthIssuer)
	}
	if cfg.AuthTimeout != 10*time.Second || cfg.AuthCacheTTL != 5*time.Minute {
		t.Errorf("Auth 默认时长 = %v / %v", cfg.AuthTimeout, cfg.AuthCacheTTL)
	}
	if cfg.LLMAPIKey != "" {
		t.Errorf("LLMAPIKey 默认应为空，得到 %q", cfg.LLMAPIKey)
	}
	if cfg.LLMBaseURL != "https://api.deepseek.com" || cfg.LLMModel != "deepseek-v4-flash" {
		t.Errorf("LLM 默认配置 = %q / %q", cfg.LLMBaseURL, cfg.LLMModel)
	}
	if cfg.LLMTimeout != 30*time.Second {
		t.Errorf("LLMTimeout 默认 = %v，期望 30s", cfg.LLMTimeout)
	}
	warnings := cfg.Warnings()
	if len(warnings) != 2 || !strings.Contains(warnings[0], "QDEV_OPS_AUTH_ENABLED") ||
		!strings.Contains(warnings[1], "LLM_API_KEY") {
		t.Errorf("鉴权未启用与 LLM 未配置应有启动告警，得到 %v", warnings)
	}
}

func TestLoadEnvOverrides(t *testing.T) {
	t.Setenv("QDEV_OPS_ADDR", ":9000")
	t.Setenv("QDEV_OPS_STORAGE_DRIVER", "oss")
	t.Setenv("QDEV_OPS_STORAGE_PATH", "/data")
	t.Setenv("QDEV_OPS_ALLOWED_ORIGINS", "https://a.example.com, https://b.example.com ,")
	t.Setenv("QDEV_OPS_AUTH_ENABLED", "true")
	t.Setenv("QDEV_OPS_AUTH_ISSUER", "https://auth.example.com/")
	t.Setenv("QDEV_OPS_AUTH_TIMEOUT", "2s")
	t.Setenv("QDEV_OPS_AUTH_CACHE_TTL", "30s")
	t.Setenv("LLM_API_KEY", "sk-test")
	t.Setenv("LLM_BASE_URL", "https://llm.example.com/")
	t.Setenv("LLM_MODEL", "custom-model")
	t.Setenv("QDEV_OPS_LLM_TIMEOUT", "7s")

	cfg := Load()
	if cfg.ListenAddr != ":9000" || cfg.StorageDriver != "oss" || cfg.StoragePath != "/data" {
		t.Errorf("监听/存储配置 = %+v", cfg)
	}

	wantOrigins := []string{"https://a.example.com", "https://b.example.com"}
	if !reflect.DeepEqual(cfg.AllowedOrigins, wantOrigins) {
		t.Errorf("AllowedOrigins = %v, 期望 %v", cfg.AllowedOrigins, wantOrigins)
	}
	if !cfg.AuthEnabled || cfg.AuthIssuer != "https://auth.example.com" {
		t.Errorf("Auth 配置 = %+v", cfg)
	}
	if cfg.AuthTimeout != 2*time.Second || cfg.AuthCacheTTL != 30*time.Second {
		t.Errorf("Auth 时长 = %v / %v", cfg.AuthTimeout, cfg.AuthCacheTTL)
	}
	if cfg.LLMAPIKey != "sk-test" || cfg.LLMBaseURL != "https://llm.example.com" || cfg.LLMModel != "custom-model" {
		t.Errorf("LLM 配置 = %q / %q / %q", cfg.LLMAPIKey, cfg.LLMBaseURL, cfg.LLMModel)
	}
	if cfg.LLMTimeout != 7*time.Second {
		t.Errorf("LLMTimeout = %v，期望 7s", cfg.LLMTimeout)
	}
	if warnings := cfg.Warnings(); len(warnings) != 0 {
		t.Errorf("鉴权与 LLM 配置齐全时不应告警，得到 %v", warnings)
	}
}

func TestLoadDeepSeekKeyFallback(t *testing.T) {
	for _, k := range envKeys {
		t.Setenv(k, "")
	}
	t.Setenv("DEEPSEEK_API_KEY", "ds-key")
	cfg := Load()
	if cfg.LLMAPIKey != "ds-key" {
		t.Errorf("LLM_API_KEY 为空时应回退 DEEPSEEK_API_KEY，得到 %q", cfg.LLMAPIKey)
	}
}

func TestWarningsForMissingAuthIssuer(t *testing.T) {
	cfg := &Config{AuthEnabled: true, LLMAPIKey: "sk-test"}
	warnings := cfg.Warnings()
	if len(warnings) != 1 || !strings.Contains(warnings[0], "QDEV_OPS_AUTH_ISSUER") {
		t.Errorf("缺 AuthIssuer 应有告警，得到 %v", warnings)
	}
}

func TestWarningsForMissingLLMKey(t *testing.T) {
	cfg := &Config{AuthEnabled: true, AuthIssuer: "https://auth.example.com"}
	warnings := cfg.Warnings()
	if len(warnings) != 1 || !strings.Contains(warnings[0], "LLM_API_KEY") {
		t.Errorf("缺 LLM_API_KEY 应有告警，得到 %v", warnings)
	}
}
