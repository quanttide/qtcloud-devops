// Package config 集中读取 provider 的环境变量配置。
//
// 持久化沿用 quanttide-core storage 的语义：QDEV_OPS_STORAGE_DRIVER 选驱动
// （默认 file），QDEV_OPS_STORAGE_PATH 是 file 驱动的数据目录、oss 驱动的桶名；
// 契约对象键由 QDEV_OPS_CONTRACT_KEY 指定（默认 contract.yaml）。
// OSS 连接信息沿用组织统一前缀 QTCLOUD_OSS_*。
package config

import (
	"strings"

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

	// scan 端点的扫描目标与显式 CLI 路径（既有端点；省略时自动探测）。
	Root   string
	CLIBin string

	// AllowedOrigins 是 CORS 白名单（逗号分隔）；为空时由 core httpx.CORS 放行任意来源。
	AllowedOrigins []string
}

// Load 从环境变量加载配置，缺失时使用默认值。
func Load() *Config {
	env := coreconfig.OS()
	return &Config{
		ListenAddr:         env.String("QDEV_OPS_ADDR", ":8080"),
		StorageDriver:      env.String("QDEV_OPS_STORAGE_DRIVER", "file"),
		StoragePath:        env.String("QDEV_OPS_STORAGE_PATH", "data"),
		ContractKey:        env.String("QDEV_OPS_CONTRACT_KEY", "contract.yaml"),
		OSSEndpoint:        env.String("QTCLOUD_OSS_ENDPOINT", "oss-cn-hangzhou.aliyuncs.com"),
		OSSAccessKeyID:     env.String("QTCLOUD_OSS_ACCESS_KEY_ID", ""),
		OSSAccessKeySecret: env.String("QTCLOUD_OSS_ACCESS_KEY_SECRET", ""),
		Root:               env.String("QDEV_OPS_ROOT", ""),
		CLIBin:             env.String("QDEV_OPS_CLI_BIN", ""),
		AllowedOrigins:     splitComma(env.String("QDEV_OPS_ALLOWED_ORIGINS", "")),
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
