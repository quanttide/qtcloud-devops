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
| `stages` | `build.command` / `test.command` / `test.threshold` / `release.changelog` / `release.pre_publish` / `release.trigger.status` |
| `platform` | `source_control` / `pipeline` / `artifact_registry` |
| `sources` | `version.type` / `version.path` / `release.type` |
| `scopes` | 数组；每项 `name` / `dir` / `language` / `framework` / `build_tool` / `registry` / `release?`（`changelog` / `pre_publish` / `trigger`）/ `test_threshold?` / `ci_workflow?` |
| `warnings?` | 仅响应返回：解析时收集的未知 YAML 键路径（点分，如 `stages.test.threshhold`）；无未知键时省略 |

### 2.1 契约扩展字段

| 字段 | 取值 | 说明 |
|------|------|------|
| `sources.release.type` | `tag` / `release` | 发布事实源：`tag`（Git tag，缺省）或 `release`（provider 发布记录） |
| `stages.release.trigger.status` | `staged` / `published` | 发布阶段触发条件：发布记录处于该状态时触发 CI |
| `scopes[].release.trigger.status` | `staged` / `published` | scope 级 `release` 沿用浅覆盖，可覆盖全局 `stages.release.trigger` |

### 2.2 校验与 warnings

- `sources.release.type` 与 `release.trigger.status`（含 scope 级）只接受上述枚举或空值
  （缺省由消费方解释，如 `tag`）；枚举非法视为契约不可用，`GET /contract` 返回 `502 contract_unavailable`。
- 未在契约结构中定义的 YAML 键不再静默丢弃：解析时收集为点分路径
  （如 `sources.release.extra`、`scopes.cli.relase`），在 `GET /contract` 响应的 `warnings` 数组返回；
  未知键不生效、不阻断解析。

## 3. HTTP 接口

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/contract` | 读取并解析契约，返回 JSON（含可选 `warnings`）；对象不存在 404，读取/解析失败或枚举非法 502 |

错误体统一为嵌套形状（`httpx.Nested`）：

```json
{"error":{"code":"not_found","message":"契约不存在"}}
```

错误码：`not_found`（404）、`contract_unavailable`（502，含 YAML 解析失败、`scopes` 非映射、枚举值非法）。

## 4. 配置

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `QDEV_OPS_STORAGE_DRIVER` | `file` | 持久层驱动：`file` / `oss` |
| `QDEV_OPS_STORAGE_PATH` | `data` | `file` 是本地目录；`oss` 是桶名 |
| `QDEV_OPS_CONTRACT_KEY` | `contract.yaml` | 契约对象键 |
| `QTCLOUD_OSS_ENDPOINT` | `oss-cn-hangzhou.aliyuncs.com` | 仅 `oss`：接入点 |
| `QTCLOUD_OSS_ACCESS_KEY_ID` / `QTCLOUD_OSS_ACCESS_KEY_SECRET` | — | 仅 `oss`：凭证，缺了启动失败 |
