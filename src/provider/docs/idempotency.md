# 写端点幂等（idempotency）设计

> 约束：provider 自己持有幂等记录（`quanttide-core` storage 的 `idempotency` 集合），
> 中间件装配在 `handler.NewApp`；不新增路由，路由目录仍为 55 条。

## 1. 要解决的问题

- 网关（FC 冷启动 / 网关超时）会返回 504，但 FC 可能已经处理完成：CLI 写请求默认不自动重试（v0.12.0-beta.1 起），
  用户或脚本手工重试就可能重复写入（重复条目、重复发布记录等）。
- 网络抖动重试、agent 重复调用、用户连点提交同样会造成重复 POST。
- 幂等键把「重复的同一请求」变成「重放第一次的响应」，客户端可以安全重试。

## 2. 语义

请求头 `Idempotency-Key`（trim 后 1～255 字符）出现在**写方法**（`POST` / `PUT` / `PATCH` / `DELETE`）上时参与幂等；
读方法（`GET` / `HEAD` / `OPTIONS`）与未带该头（或仅空白）的请求不参与，行为与原来一致。

| 情形 | 行为 |
|------|------|
| 窗口内同键 + 同方法 / 路径 / 请求体 | 重放第一次响应（状态码、`Content-Type`、响应体），附响应头 `Idempotent-Replayed: true`；**不执行**处理函数 |
| 窗口内同键 + 不同方法 / 路径 / 请求体 | `409 conflict`（幂等键已用于其他请求） |
| 窗口内同键 + 首次请求仍在处理中 | `409 conflict`（请稍后重试） |
| 窗口内同键 + 窗口已过期 | 视为新请求：重新执行并覆盖记录 |
| 首次响应 5xx | **不缓存**（删除占位记录），客户端重试时重新执行 |
| 请求体超过 1 MiB | 跳过幂等（请求体原样交给下游） |

- 幂等键是**全局维度**（不按路径隔离）：同键只能对应同一个请求。客户端每次逻辑操作（如一次 `plan init`、一次发布）
  生成一个新键，在重试中复用该键。
- 重放响应不重新计算：记录的是第一次请求的真实响应（含服务端生成的 id）。
- 是否需要鉴权不变：幂等中间件在写鉴权**内层**，重放前同样先通过写鉴权（`Authorization` 仍须有效）。

## 3. 配置

| 环境变量 | 默认 | 说明 |
|----------|------|------|
| `QDEV_OPS_IDEMPOTENCY_TTL` | `24h` | 去重窗口；`<= 0` 关闭幂等中间件（测试用零值配置也视为关闭） |

## 4. 持久化记录

集合 `idempotency`，ID 为幂等键的 SHA-256（十六进制），键为 `idempotency/<sha256>.json`；**不存幂等键原文到文件名**，
记录内保留 `key` 便于排障。

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string | `sha256(幂等键)` 十六进制 |
| `key` | string | 原始幂等键（trim 后） |
| `method` | string | 请求方法 |
| `path` | string | 请求路径（不含查询串） |
| `request_hash` | string | `sha256(method\npath\nbody)`，识别同键不同请求 |
| `state` | string | `pending`（处理中占位）/ `completed`（已记录响应） |
| `status` | int | 首次响应状态码（`completed` 时有效） |
| `content_type` | string? | 首次响应的 `Content-Type` |
| `body` | string? | 首次响应体（原样字符串） |
| `created_at` / `updated_at` / `expires_at` | time | 占位时间 / 最后写入时间 / 窗口截止（UTC） |

- 不作后台清理：过期记录在下一次同键请求时覆盖。
- 只存响应与请求指纹，不存请求体内容。
- 进程崩溃留下 `pending` 记录时：窗口内同键请求返回 `409`，窗口过期后自动重新执行（无需人工清理）。

## 5. 并发边界

- 同一实例内按幂等键串行化（进程内锁表），同键请求不会并发执行。
- 跨实例（FC 多实例）为**尽力而为**：占位记录落在共享存储，极端并发下两个实例可能同时判定「无记录」并各执行一次。
  FC 冷启动 504 的常见场景（原请求已处理完成、重试在后）由 `completed` 记录覆盖，不受影响。

## 6. 装配与网关

- `handler.NewApp` 中间件顺序：`CORS` → 写鉴权（`QDEV_OPS_AUTH_ENABLED=true` 时）→ 幂等 → 路由。
  `OPTIONS` 预检由 CORS 短路，不会写幂等记录。
- CORS 白名单放行 `Idempotency-Key` 请求头（与 `Authorization` / `Content-Type` / `If-Match` 一起）。
- API 网关默认丢弃未声明的 Header：`scripts/api-gateway/deploy.sh` 把 `Idempotency-Key` 与 `Authorization` 一起声明为
  透传请求头（`Location=HEAD`）；改完脚本后需重新运行一次把网关 API 配置全量刷成最新（见 `docs/routes.md`）。

## 7. 错误码

| 场景 | 状态 | `error.code` |
|------|------|--------------|
| 幂等键超过 255 字符 / 读取请求体失败 | 400 | `invalid_request` |
| 同键不同方法 / 路径 / 请求体；同键请求处理中 | 409 | `conflict` |
| 幂等记录读取 / 写入失败 | 500 | `internal_error` |

错误体沿用 provider 嵌套形状：`{"error":{"code":"...","message":"..."}}`。

## 8. 示例

```bash
# 首次：正常执行并记录（不存在创建 201）
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan/items \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: plan-item-42' \
  -d '{"title":"plan CLI 对接云端","category":"added"}'

# 重试（网关 504 后）：重放第一次响应，不重复写入
curl -i -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan/items \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: plan-item-42' \
  -d '{"title":"plan CLI 对接云端","category":"added"}'
# => 201 + Idempotent-Replayed: true，响应体与第一次一致（同一个 id）

# 同键换了请求体：409 conflict，不再写入
curl -X POST localhost:8080/repos/qtcloud-devops/scopes/cli/versions/v0.14.0/plan/items \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: plan-item-42' \
  -d '{"title":"另一个条目"}'
```
