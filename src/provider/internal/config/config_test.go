package config

import (
	"reflect"
	"testing"
)

var envKeys = []string{
	"QDEV_OPS_ADDR",
	"QDEV_OPS_STORAGE_DRIVER",
	"QDEV_OPS_STORAGE_PATH",
	"QDEV_OPS_ROOT",
	"QDEV_OPS_CLI_BIN",
	"QDEV_OPS_ALLOWED_ORIGINS",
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
	if cfg.Root != "" || cfg.CLIBin != "" || len(cfg.AllowedOrigins) != 0 {
		t.Errorf("scan/CORS 默认应为空: %+v", cfg)
	}
}

func TestLoadEnvOverrides(t *testing.T) {
	t.Setenv("QDEV_OPS_ADDR", ":9000")
	t.Setenv("QDEV_OPS_STORAGE_DRIVER", "oss")
	t.Setenv("QDEV_OPS_STORAGE_PATH", "/data")
	t.Setenv("QDEV_OPS_ROOT", "/repo")
	t.Setenv("QDEV_OPS_CLI_BIN", "/bin/qtcloud-devops")
	t.Setenv("QDEV_OPS_ALLOWED_ORIGINS", "https://a.example.com, https://b.example.com ,")

	cfg := Load()
	if cfg.ListenAddr != ":9000" || cfg.StorageDriver != "oss" || cfg.StoragePath != "/data" {
		t.Errorf("监听/存储配置 = %+v", cfg)
	}
	if cfg.Root != "/repo" || cfg.CLIBin != "/bin/qtcloud-devops" {
		t.Errorf("scan 配置 = %q/%q", cfg.Root, cfg.CLIBin)
	}
	wantOrigins := []string{"https://a.example.com", "https://b.example.com"}
	if !reflect.DeepEqual(cfg.AllowedOrigins, wantOrigins) {
		t.Errorf("AllowedOrigins = %v, 期望 %v", cfg.AllowedOrigins, wantOrigins)
	}
}
