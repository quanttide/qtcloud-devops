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
	warnings := cfg.Warnings()
	if len(warnings) != 1 || !strings.Contains(warnings[0], "QDEV_OPS_AUTH_ENABLED") {
		t.Errorf("鉴权未启用应有启动告警，得到 %v", warnings)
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
	if warnings := cfg.Warnings(); len(warnings) != 0 {
		t.Errorf("鉴权配置齐全时不应告警，得到 %v", warnings)
	}
}

func TestWarningsForMissingAuthIssuer(t *testing.T) {
	cfg := &Config{AuthEnabled: true}
	warnings := cfg.Warnings()
	if len(warnings) != 1 || !strings.Contains(warnings[0], "QDEV_OPS_AUTH_ISSUER") {
		t.Errorf("缺 AuthIssuer 应有告警，得到 %v", warnings)
	}
}
