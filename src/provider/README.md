# provider

qtcloud-devops 的服务端（provider）：按 `quanttide-core-toolkit` 的 provider 规范骨架，
用 HTTP 暴露并持久化**发布记录（release）**、下发**契约（contract）**。

## 定位

数据面服务：发布记录由 provider 自己持有（`quanttide-core` 的 `storage` 持久化，
`releases` 集合）；契约正本在云端 OSS（`qtcloud-devops-provider` 桶的 `contract.yaml`），
由 provider 读取并解析下发，**不调用 CLI**。HTTP 骨架（路由、健康检查、优雅启停、CORS、响应封装、
环境变量读取）来自 `github.com/quanttide/quanttide-core-toolkit/packages/go`：

- `server.App` —— `Mount` / `Healthz` / `Run`（优雅启停、超时）
- `httpx` —— `WriteJSON` / `WriteError` / `CORS`
- `config` —— 环境变量读取
- `storage` —— 持久层（默认 `file` 驱动；`oss` 驱动按需引入）

> 既有 `GET /scan` 仍按原实现转发 `qtcloud-devops code status`；发布记录与契约不依赖 CLI。

```
studio Web 端 ──HTTP──▶ provider（/releases 发布记录、/contract 契约、/scan）
```

## 运行

```bash
cd src/provider
go run ./cmd/server
# 环境变量：
#   QDEV_OPS_ADDR              监听地址（默认 :8080）
#   QDEV_OPS_STORAGE_DRIVER    持久化驱动（默认 file；oss 给生产）
#   QDEV_OPS_STORAGE_PATH       数据目录（默认 data；记录落在 <path>/releases/<id>.json；oss 时为桶名）
#   QDEV_OPS_CONTRACT_KEY      契约对象键（默认 contract.yaml）
#   QTCLOUD_OSS_ENDPOINT       OSS 接入点（默认 oss-cn-hangzhou.aliyuncs.com）
#   QTCLOUD_OSS_ACCESS_KEY_ID / QTCLOUD_OSS_ACCESS_KEY_SECRET  OSS 凭证（oss 驱动必填）
#   QDEV_OPS_ROOT              既有 scan 端点的扫描目标；为空自动探测聚合仓库根
#   QDEV_OPS_CLI_BIN           既有 scan 端点的显式 CLI 路径；为空按候选顺序探测
#   QDEV_OPS_ALLOWED_ORIGINS   浏览器跨源白名单（逗号分隔）；为空时放行任意来源
```

生产走 OSS 驱动：

```bash
QDEV_OPS_STORAGE_DRIVER=oss QDEV_OPS_STORAGE_PATH=qtcloud-devops-provider \
QTCLOUD_OSS_ACCESS_KEY_ID=... QTCLOUD_OSS_ACCESS_KEY_SECRET=... \
go run ./cmd/server
```

## API

路径直挂，**不带 `/api` 前缀**（生态约定，对齐各 provider）。

| 端点 | 说明 |
|------|------|
| `GET /healthz` | 健康检查（`{"status":"ok","version":"..."}`） |
| `GET /releases` | 列出发布记录；可选 `?scope=cli&status=published` 过滤 |
| `POST /releases` | 记录一条发布：`{version, notes?, status?}`；`status` 省略为 `staged`，正式版可直发 `published` |
| `GET /releases/{id}` | 单条发布记录 |
| `POST /releases/{id}/publish` | 流转 `staged → published` |
| `POST /releases/{id}/retire` | 流转 `published → retired` |
| `GET /contract` | 下发契约 JSON（YAML 的 `scopes` 映射转为带 `name` 的有序数组）；不存在 404，读取/解析失败 502 |
| `GET /scan` | 既有：返回子模块状态 JSON；CLI 不可用/调用失败返回 502 |

发布记录结构与状态机见 [docs/release.md](docs/release.md)；契约来源与 JSON 形状见
[docs/contract.md](docs/contract.md)。

## 目录

```
src/provider/
├── cmd/server/main.go       装配：读配置 → 建存储 → NewApp → Run
└── internal/
    ├── config/config.go     环境变量（core config）
    ├── version/version.go   版本常量
    ├── handler/router.go    NewApp：server.App + CORS + /healthz + 各资源路由
    ├── release/             发布记录（model / service / tests）
    ├── contract/            契约下发（model / service / tests）
    └── scan/                scan 端点（既有）
```

## 测试

```bash
go vet ./...
go test ./...
```
