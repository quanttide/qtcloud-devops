# 认证教程

用 `qtcloud-devops auth` 通过 qtcloud-auth 设备授权（RFC 8628）登录，换取长期令牌并缓存到本地。provider 的读端点保持公开，**写端点（`POST` / `PUT` / `PATCH` / `DELETE`）需要携带 `Authorization: Bearer <token>`**；CLI 会自动附带令牌，无需手工拼请求头。

> 身份云默认地址为 API 网关的 `https://api.quanttide.com/qtcloud-auth`，可用 `QTCLOUD_AUTH_BASE_URL` 覆盖（与 `qtcloud-auth` CLI 同名变量）。

## 登录

```bash
qtcloud-devops auth login
```

1. CLI 向 qtcloud-auth 申请设备码（`POST /oauth/device_authorization`，`client_id=qtcloud-devops-cli`、`scope=openid records:write`），打印确认页地址与短码；
2. 在浏览器打开确认页，输入短码并确认；
3. CLI 轮询 `POST /oauth/token`，确认后换得登录态令牌，再调用 `POST /tokens` 换取长期令牌（PAT）；
4. 把 PAT 写入本地凭据文件（权限 0600），并打印身份与令牌前缀（**不打印令牌明文**）。

```text
在浏览器打开：https://<确认页地址>
输入短码：BCDF-GHJK
或直接打开：https://<确认页地址>?user_code=BCDFGHJK
短码 10 分钟内有效；确认后这里会自动继续。

已登录，令牌保存在 ~/.config/quanttide/credentials.json
身份：alice（Alice）
令牌前缀：qtpat_12345678
```

- `--name <name>` 指定令牌名（默认 `qtcloud-devops cli @ <主机名>`），便于在身份云上辨认这台机器 / 用途。
- 登录创建的长期令牌默认不过期（`expires_in_days: 0`）；可随时用 `auth logout` 在服务端撤销并清除本地记录。

## 查看状态

```bash
qtcloud-devops auth status
```

```text
登录状态
----------------------------------------
  认证服务:  https://api.quanttide.com/qtcloud-auth
  令牌来源:  本地凭据（/home/<user>/.config/quanttide/credentials.json）
  令牌前缀:  qtpat_12345678
  身份:      alice（Alice）
  账号 ID:   00000000-0000-4000-8000-000000000001
  邮箱:      alice@example.com
  角色:      admin
  有效期:    永不过期
```

- 身份来自 qtcloud-auth `GET /userinfo`；有效期来自 `GET /tokens`（按令牌前缀匹配当前令牌，不展示其他令牌）。
- 只显示令牌前缀，不打印令牌明文；未登录或令牌失效时返回非 0 退出码并提示重新执行 `auth login`。

## 退出

```bash
qtcloud-devops auth logout
```

先向身份云撤销本地记录对应的 PAT（`GET /tokens` + `DELETE /tokens/{id}`），再删除本地凭据；撤销失败也会删除本地记录（不留死令牌）。再次执行写命令会被 provider 拒绝。

## 凭证解析顺序

1. **`QTCLOUD_DEVOPS_TOKEN`** 环境变量（优先级最高，适合 CI）；
2. **本地凭据文件**（默认 `~/.config/quanttide/credentials.json`，权限 0600；`QTCLOUD_CREDENTIALS` 可改路径），按身份云地址分节，与 `qtcloud-auth` CLI 共用；
3. 都没有时视为未登录：读端点照常可用，写端点由 provider 返回 401，CLI 提示先执行 `auth login`。

| 环境变量 | 说明 |
|----------|------|
| `QTCLOUD_DEVOPS_TOKEN` | 访问令牌（PAT）；设置后优先于本地凭据 |
| `QTCLOUD_DEVOPS_API_BASE_URL` | provider 基址；默认 `https://api.quanttide.com/qtcloud-devops`，本地联调可设 `http://localhost:8080` |
| `QTCLOUD_AUTH_BASE_URL` | qtcloud-auth 基址；默认 `https://api.quanttide.com/qtcloud-auth`（与 `qtcloud-auth` CLI 同名变量） |
| `QTCLOUD_CREDENTIALS` | 凭据文件路径覆盖；默认 `~/.config/quanttide/credentials.json` |

> 环境变量令牌优先于本地凭据：`auth logout` 只清除本地凭据，若 `QTCLOUD_DEVOPS_TOKEN` 仍设置，写操作仍会使用该环境变量令牌（CLI 会提示）。

## provider 鉴权语义

provider 开启写端点鉴权（`QDEV_OPS_AUTH_ENABLED=true`）后：

| 场景 | HTTP 状态 | 错误体（嵌套形状） |
|------|-----------|--------------------|
| 写请求缺少 Bearer 令牌 | `401` | `{"error":{"code":"unauthorized","message":"缺少访问令牌"}}` |
| 令牌无效 / 过期 / 已撤销 | `401` | `{"error":{"code":"invalid_token","message":"..."}}`（附 `WWW-Authenticate: Bearer error="invalid_token"`） |
| 令牌有效但无权限 | `403` | `{"error":{"code":"forbidden","message":"..."}}` |
| 身份云不可用 | `503` | `{"error":{"code":"auth_unavailable","message":"..."}}` |

- 只拦截写方法；`GET` / `HEAD` / `OPTIONS` 与 `GET /healthz`、`GET /contract` 保持公开。
- 文本模式下 CLI 对 401 / 403 追加登录指引（`请先执行 qtcloud-devops auth login`）；`--json` 原样保留 provider 错误体。
- 写请求不自动重试；读请求遇到网关 / FC 冷启动的 502 / 503 / 504 会自动重试。
- 鉴权开启时，provider 会把写操作的 `reported_by`（plan / artifact / revision / use-case）由令牌身份推导（`preferred_username` → `username` → `name` → `sub`），不再采用请求体自声明值。provider 侧配置与错误体说明见 `src/provider/docs/auth.md`。

## 常见问题

- **提示「还没登录」**：执行 `qtcloud-devops auth login`，或在 CI 设置 `QTCLOUD_DEVOPS_TOKEN`。
- **提示令牌无效或过期**：重新 `auth login`；若令牌来自环境变量，更新 `QTCLOUD_DEVOPS_TOKEN`。
- **`auth logout` 后仍能写**：检查 shell 里是否还设置了 `QTCLOUD_DEVOPS_TOKEN`。
- **身份云冷启动**：网关返回 502 / 503 / 504 时，CLI 自动重试 3 次 × 3 秒；重试耗尽后提示稍后再试。
