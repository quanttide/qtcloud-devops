# 开发阶段教程（develop）

在 develop（编码）阶段：

- 用 `qtcloud-devops develop status` 查看仓库的开发状态（scope / 配置版本 / 工作区）；
- 用 provider 的 revision 登记回答「这一版做到哪、关联了哪些 scope 的版本对位」。

> CLI 默认连线上网关 `https://api.quanttide.com/qtcloud-devops`（`/qtcloud-devops/*` 转发到 provider 根路径，不带 `/api` 前缀）；`QTCLOUD_DEVOPS_API_BASE_URL` 可指向本地 provider（如 `http://localhost:8080`）。
> revision 与 Git / GitHub 解绑：不登记 commit / branch / ref，只记录上报方提供的登记内容。

## develop status — 查看开发阶段状态

```bash
qtcloud-devops develop status
```

输出示例：

```
开发状态
----------------------------------------
  [cli] src/cli
    语言:       rust / cargo
    配置版本:   0.12.0-alpha.5
----------------------------------------
  工作区:       ✅ 干净
```

- scope 来自 `contract::load`：配置了 `QTCLOUD_DEVOPS_API_BASE_URL` 时读 provider `GET /contract`（失败回退本地缓存 / 仓库结构自动推断），未配置时按仓库结构自动推断。
- `配置版本` 取 scope 目录清单文件（`Cargo.toml` / `pyproject.toml` / `package.json` / `pubspec.yaml`）中的版本号；无则显示 `—`。
- 工作区状态需要 git 仓库；非 git 目录显示 `非 git 仓库（跳过工作区检查）`。
- 目录不存在的 scope 只输出一行：`  [name]     ⚠ 目录不存在: dir`。
- 完整输出与选项见 [develop CLI 参考](../api-references/cli/develop.md)。

## revision 登记

v0.12.0-beta.4 起，`build` / `test` 阶段复用 CLI 上报 provider：`build report --file <json>` 上报 artifact、`test report --file <json>` 上报 use-case，阶段完成自动上报 revision（失败仅告警）；`build audit` / `test audit` 在有登录令牌时自动上报审计结果（`POST /audits`）。

当前版本（v0.12.0-beta.1）CLI 尚未提供 revision 子命令；过渡期用 provider API 上报 / 读取 / 删除，完整字段、校验与请求示例见 [代码修订 API 参考](../api-references/provider/revision.md)。

- 前置：版本须已在 registry 登记（流程见 [版本规划教程](plan.md) 的「前置」一节），未登记返回 404。
- 上报：`PUT /repos/{repo}/scopes/{scope}/versions/{version}/revision` 为幂等 upsert（不存在创建 201，存在整份替换 200）；请求体即整份登记 `{notes?, scopes?, reported_by?}`，未提供的可选字段按清空处理。provider 开启写鉴权时 `reported_by` 由登录令牌身份推导，忽略请求体自声明值（见 [认证教程](auth.md)）。
- 读取：`GET .../versions/{version}/revision`（单个版本，未登记 404）、`GET .../scopes/{scope}/revisions`（scope 下所有版本，按 `version` 升序）；删除为 `DELETE .../revision`（204）。
- 一个版本只保留一个当前 Revision；`reported_at` / `updated_at` 由服务端每次 `PUT` 刷新。
- `scopes` 为相关 scope 的版本对位（如 `[{"scope":"provider","version":"v0.1.0"}]`），同一 Revision 内 `scope` 唯一；与 Git / GitHub 解绑，不接受 commit / branch / ref 等字段。
- 预发布版本（如 `v0.15.0-rc.1`）走同一接口，`prerelease` 只读返回 `true`。

## 与规划的关系

Plan 是意图（要交付什么），Revision 是编码阶段登记（做到哪），两者相互独立、不驱动对方状态：可以先建 [plan](plan.md) 再上报 revision，也可以单独上报。预发布版本与正式版走同一套口径。

## 跨仓库依赖

依赖登记另行上报 dependency（`PUT /repos/{repo}/scopes/{scope}/versions/{version}/dependencies`，`type` 为 `code` / `api`）：CLI 侧 `qtcloud-devops deps report/status/check` 规划于 v0.12.0-beta.9 ～ v0.12.0-beta.10；此前过渡期见 [依赖关系 API 参考](../api-references/provider/dependency.md)。
