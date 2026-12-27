// Command server 是 qtcloud-devops 的 provider 服务端入口。
//
// 装配只剩四步：读配置 → 建存储 → 装配路由与 CORS → 优雅启停。
// 发布记录（/releases）与契约（/contract）由 provider 自己持久化、下发
// （quanttide-core storage：file 给本地与 CI，oss 给生产），不调用 CLI；
// 规范骨架（server.App / httpx / config）来自 quanttide-core-toolkit。
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"
	_ "github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage/oss"

	"github.com/quanttide/qtcloud-devops/provider/internal/config"
	"github.com/quanttide/qtcloud-devops/provider/internal/handler"
	"github.com/quanttide/qtcloud-devops/provider/internal/version"
)

func main() {
	cfg := config.Load()

	st, err := storage.New(storage.Config{
		Driver:          cfg.StorageDriver,
		Path:            cfg.StoragePath,
		Endpoint:        cfg.OSSEndpoint,
		AccessKeyID:     cfg.OSSAccessKeyID,
		AccessKeySecret: cfg.OSSAccessKeySecret,
	})
	if err != nil {
		log.Fatalf("存储初始化失败：%v", err)
	}
	defer func() { _ = st.Close() }()

	for _, warning := range cfg.Warnings() {
		log.Printf("配置警告：%s", warning)
	}

	app := handler.NewApp(cfg, st)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("qtcloud-devops provider %s 启动，监听 %s", version.Version, cfg.ListenAddr)
	if err := app.Run(ctx, cfg.ListenAddr); err != nil {
		log.Fatal(err)
	}
}
