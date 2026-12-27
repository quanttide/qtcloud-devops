# 认证（auth）CLI 参考

`qtcloud-devops auth` 对接 qtcloud-auth 的 OAuth 2.0 设备授权（RFC 8628）与个人令牌（PAT），管理 CLI 的登录态。

## 命令总览

| 命令 | 说明 |
|------|------|
| `auth login [--name <name>]` | 设备码登录：展示确认页与短码，换得登录态令牌 → 创建 PAT → 缓存到本地凭据文件 |
| `auth status` | 展示当前身份、令牌来源、令牌前缀与有效期（不打印令牌明文） |
| `auth logout` | 在身份云撤销本地 PAT 并清除本地凭据 |

## 凭证解析

优先级：`QTCLOUD_DEVOPS_TOKEN` 环境变量 → 本地凭据文件（默认 `~/.config/quanttide/credentials.json`，权限 0600；`QTCLOUD_CREDENTIALS` 可改路径），文件按身份云地址分节，与 `qtcloud-auth` CLI 共用同一文件。

`ProviderClient` 自动附带 `Authorization: Bearer <token>`；未解析到令牌时不带认证头（读端点仍可用，写端点由 provider 拒绝）。

## auth login

```bash
qtcloud-devops auth login [--name <name>]
```

- 设备授权：`POST {auth_base}/oauth/device_authorization`，表单 `client_id=qtcloud-devops-cli`、`scope=openid records:write`；打印 `verification_uri`、`user_code`（及 `verification_uri_complete`）。
- 轮询：`POST {auth_base}/oauth/token`，`grant_type=urn:ietf:params:oauth:grant-type:device_code`、`device_code`、`client_id=qtcloud-devops-cli`；处理 `authorization_pending` / `slow_down`，短码过期报错退出。
- 创建长期令牌：`POST {auth_base}/tokens`（`Authorization: Bearer <登录态令牌>`，JSON `{name, expires_in_days: 0}`），把 PAT 写入本地凭据文件。
- 输出确认页、短码、保存路径、身份（`GET /userinfo`）与令牌前缀；不打印令牌明文。
- `--name` 默认 `qtcloud-devops cli @ <主机名>`。

退出码：`0` 登录成功；`1` 身份云错误、短码过期、凭据写入失败等（输出同理不包含令牌）。

## auth status

```bash
qtcloud-devops auth status
```

- 调用 `GET {auth_base}/userinfo` 校验令牌并展示身份（`preferred_username` → `username` → `name` → `subject`）、账号 ID、邮箱与角色；
- 调用 `GET {auth_base}/tokens` 按令牌前缀匹配当前令牌，展示 `expires_at`（为空显示「永不过期」，查不到显示「未知」）；
- 未登录返回非 0 退出码并提示 `qtcloud-devops auth login`；令牌无效 / 过期 / 撤销时同样提示重新登录；
- 只打印令牌前缀（`qtpat_` + 8 位），不打印令牌明文。

## auth logout

```bash
qtcloud-devops auth logout
```

- 若本地凭据存在：调用 `GET {auth_base}/tokens` 按前缀找到对应 PAT，逐个 `DELETE {auth_base}/tokens/{id}` 撤销，再删除本地凭据；撤销请求失败时只提示、仍删除本地记录。
- 本地无凭据：输出「这台机器上没有 … 的登录记录」并成功退出；若设置了 `QTCLOUD_DEVOPS_TOKEN`，提示该环境变量仍生效。
- 退出码：`0` 已退出（或本来未登录、环境变量令牌提示）；`1` 凭据文件读写失败。

## 认证错误与提示

| 场景 | CLI 行为 |
|------|----------|
| 写命令未登录 / 令牌无效（provider 返回 401） | 文本模式输出 provider 错误并追加「请先执行 `qtcloud-devops auth login`」；`--json` 原样输出 provider 错误体；非 0 退出；写请求不自动重试 |
| provider 返回 403 | 同 401 追加登录指引（无权限时需更换具备权限的账号） |
| 读命令未登录 | 按 provider 公开读策略正常工作（GET 自动重试 502/503/504） |
| 身份云 502 / 503 / 504 | 自动重试 3 次 × 3 秒（冷启动），重试耗尽后报错 |
| 身份云业务错误 | 输出身份云返回的错误码与说明（`token_expired` / `token_revoked` / `account_disabled` 等） |

## 环境变量

| 变量 | 说明 |
|------|------|
| `QTCLOUD_DEVOPS_TOKEN` | 访问令牌（PAT），优先级高于本地凭据 |
| `QTCLOUD_AUTH_BASE_URL` | 身份云基址，默认 `https://api.quanttide.com/qtcloud-auth` |
| `QTCLOUD_CREDENTIALS` | 凭据文件路径覆盖，默认 `~/.config/quanttide/credentials.json` |
| `QTCLOUD_DEVOPS_API_BASE_URL` | provider 基址，默认 `https://api.quanttide.com/qtcloud-devops` |
