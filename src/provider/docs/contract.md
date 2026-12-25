# 契约（contract）下发设计

> 契约正本从仓库 `.quanttide/devops/contract.yaml` 迁到云端 OSS；
> provider 只做读取与下发，**不调用 CLI**；路由直挂，**不带 `/api` 前缀**。

## 1. 正本位置

- OSS：桶 `qtcloud-devops-provider`（私有），对象键 `contract.yaml`，即
  `oss://qtcloud-devops-provider/contract.yaml`。
- 本地 / CI 可用 `file` 驱动：`<QDEV_OPS_STORAGE_PATH>/<QDEV_OPS_CONTRACT_KEY>`
  （默认 `data/contract.yaml`）。
- 改契约 = 上传对象，不发镜像版本：provider 每次请求都从 `quanttide-core` 的
  `storage` 读取对象，不把契约 `go:embed` 进二进制。

读取失败与空内容分开表达：对象不存在报 `storage.ErrNotFound` → HTTP 404；
OSS 失联或 YAML 解析失败 → HTTP 502。

## 2. JSON 形状

YAML 的 `scopes` 映射（`name → 配置`）转为**有序数组**（保留声明顺序），
`Scope` 带 `name` 字段，对齐 `quanttide-devops toolkit` 的 `Contract` 序列化形状。

| 字段 | 说明 |
|------|------|
| `stages` | `build.command` / `test.command` / `test.threshold` / `release.changelog` / `release.pre_publish` |
| `platform` | `source_control` / `pipeline` / `artifact_registry` |
| `sources` | `version.type` / `version.path` |
| `scopes` | 数组；每项 `name` / `dir` / `language` / `framework` / `build_tool` / `registry` / `release?` / `test_threshold?` / `ci_workflow?` |

## 3. HTTP 接口

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/contract` | 读取并解析契约，返回 JSON；对象不存在 404，读取/解析失败 502 |

错误体统一为嵌套形状（`httpx.Nested`）：

```json
{"error":{"code":"not_found","message":"契约不存在"}}
```

错误码：`not_found`（404）、`contract_unavailable`（502）。

## 4. 配置

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `QDEV_OPS_STORAGE_DRIVER` | `file` | 持久层驱动：`file` / `oss` |
| `QDEV_OPS_STORAGE_PATH` | `data` | `file` 是本地目录；`oss` 是桶名 |
| `QDEV_OPS_CONTRACT_KEY` | `contract.yaml` | 契约对象键 |
| `QTCLOUD_OSS_ENDPOINT` | `oss-cn-hangzhou.aliyuncs.com` | 仅 `oss`：接入点 |
| `QTCLOUD_OSS_ACCESS_KEY_ID` / `QTCLOUD_OSS_ACCESS_KEY_SECRET` | — | 仅 `oss`：凭证，缺了启动失败 |
