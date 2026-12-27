# 写端点鉴权（auth）

provider 的读端点保持公开，写端点（`POST` / `PUT` / `PATCH` / `DELETE`）可接入 qtcloud-auth 令牌校验。鉴权总开关默认关闭并打印启动告警；生产部署在 Terraform 注入开启。

## 配置（`QDEV_OPS_*`）

| 环境变量 | 默认值 | 说明 |
|----------|--------|------|
| `QDEV_OPS_AUTH_ENABLED` | `false` | 开启后写方法须携带 `Authorization: Bearer <token>`；关闭时启动日志告警（「写端点鉴权未启用」），所有写端点公开 |
| `QDEV_OPS_AUTH_ISSUER` | `https://api.quanttide.com/qtcloud-auth` | 身份云基址；令牌校验走 `{issuer}/userinfo` |
| `QDEV_OPS_AUTH_TIMEOUT` | `10s` | 令牌校验请求超时 |
| `QDEV_OPS_AUTH_CACHE_TTL` | `5m` | 校验成功结果缓存时长（按令牌哈希缓存）；`<=0` 关闭缓存 |

- 启动时 `Config.Warnings()` 检查鉴权配置：未开启或开启但基址为空时由 `main` 打印 `配置警告：...`。
- 过渡实现：qtcloud-auth provider v0.2.0 Phase 6/7 的 `/oauth/introspect` 与 JWKS / RFC 9068 访问令牌尚未发布；当前唯一可用的服务端令牌校验入口是 `GET /userinfo`（登录态 JWT 与长期令牌 PAT 同一鉴权中间件，401 区分 `token_expired` / `token_revoked` / `account_disabled` / `invalid_token`）。后续发布 introspect / JWKS 后在校验器层替换，契约与错误体不变。

## 中间件语义

路由装配在 CORS 之后挂一个全局 `RequireWriteAuth` 中间件，**只拦截写方法**：

| 方法 | 鉴权 |
|------|------|
| `GET` / `HEAD` / `OPTIONS` | 公开（含 `/healthz`、`/routes`、`/contract` 与全部读端点） |
| `POST` / `PUT` / `PATCH` / `DELETE` | 需要 Bearer 令牌 |

错误体统一为 provider 嵌套形状（`httpx.Nested`）：

| 场景 | HTTP | 错误码 | 响应头 |
|------|------|--------|--------|
| 缺少 `Authorization` / 非 Bearer | `401` | `unauthorized` | `WWW-Authenticate: Bearer` |
| 令牌无效 / 过期 / 已撤销 / 账号停用 | `401` | `invalid_token` | `WWW-Authenticate: Bearer error="invalid_token"` |
| 令牌有效但无权限 | `403` | `forbidden` | — |
| 认证服务不可用（网络错误 / 非 200 / 非法响应） | `503` | `auth_unavailable` | — |

- 校验成功时把身份（`sub` / `username` / `preferred_username` / `name` / `email` / `role`）写入请求上下文。
- 认证服务不可用时 fail-closed（503），不降级为放行；成功结果缓存减少身份云调用。
- 请求 `WWW-Authenticate` 与错误体为客户端可解析的稳定契约；CLI 在 401 / 403 文本输出追加登录指引，`--json` 保留 provider 原始错误体。

## 身份推导

写请求注入身份后，写操作落库的 `reported_by` 由令牌身份推导，**忽略请求体自声明值**：

`preferred_username` → `username` → `name` → `sub`（去空白后取第一个非空值）。

适用实体：

- plan：plan 自身记录最后写入者 `reported_by`（创建 / 新增 / 修改 / 删除条目 / clean 时刷新）。
- artifact / revision / use-case：`reported_by` 字段。
- 鉴权关闭时保留原有行为（采用请求体自声明的 `reported_by`）。

## 示例

```bash
# 公开读
curl localhost:8080/repos

# 写请求（开启鉴权后）
curl -X POST localhost:8080/releases \
  -H 'Authorization: Bearer qtpat_xxxxxxxx' \
  -H 'Content-Type: application/json' \
  -d '{"version":"cli/v0.12.0","notes":"..."}'

# 未带令牌 → 401
# {"error":{"code":"unauthorized","message":"缺少访问令牌"}}
```
