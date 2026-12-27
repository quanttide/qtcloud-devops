# 审计报告与发布合规审计（audit）设计

> provider 只存储与聚合 test / build 审计报告，**不重算、不调用 CLI**；
> 发布合规审计云视图对照已上报的账本、审计与发布记录生成检查项。路由直挂，不带 `/api` 前缀。

## 1. 审计报告（POST /audits + GET /audits）

一条报告属于 `(repo, scope, version?, kind)`；`kind` 为 `test` 或 `build`，`version` 可选（提供时须已在 registry 登记）。

记录字段：`id`、`repo`、`scope`、`version?`、`prerelease`、`kind`、`passed`、`items[]`（`{name, passed, detail?}`）、`reported_by?`、`created_at`、`updated_at`。

`POST /audits` 请求体：`{repo?, scope, version?, kind, passed?, items?, reported_by?}`。

- `repo` 缺省 `qtcloud-devops`，须已登记；`scope` 必填且须已登记；`version` 提供时按 registry 版本号校验（不带 scope 前缀）并须已登记。
- `kind` 仅接受 `test` / `build`，非法值 `400 invalid_request`。
- `items[].name` trim 后非空且同一报告内唯一；`passed` 省略时按 items 聚合（非空且全部通过 → `true`，否则 `false`）。
- 鉴权开启时 `reported_by` 由令牌身份推导；鉴权关闭时采用请求体值。每次 `POST` 新建一条报告（不做去重，幂等支持见后续版本）。

`GET /audits?repo=&scope=&version=&kind=` 返回聚合：`{total, passed, failed, reports: [...]}`，`reports` 新的在前；`kind` 非法值 `400`。

## 2. 发布合规审计云视图（GET /release-audits）

`GET /release-audits?repo=&scope=`（均可选）逐条发布记录输出合规视图（按 repo、scope、版本升序）：

```json
{
  "repo": "qtcloud-devops",
  "scope": "cli",
  "version": "cli/v0.14.0",
  "prerelease": false,
  "release_status": "published",
  "checks": [
    {"name": "plan", "passed": true, "detail": "plan 已完成"},
    {"name": "revision", "passed": true, "detail": "revision 已登记"},
    {"name": "artifact", "passed": true, "detail": "artifact 已登记"},
    {"name": "use_case", "passed": true, "detail": "use_case 已登记"},
    {"name": "audit_test", "passed": true, "detail": "test 审计已通过"},
    {"name": "audit_build", "passed": true, "detail": "build 审计已通过"},
    {"name": "release_status", "passed": true, "detail": "已发布（published）"}
  ],
  "passed": true
}
```

- `plan` / `revision` / `artifact` / `use_case`：与账本 `readiness` 同源，逐项给出通过与否。
- `audit_test` / `audit_build`：同一 `(repo, scope, 裸版本, kind)` 取最新一条报告（`created_at` 最大），存在且 `passed=true` 才通过；缺失或未通过均判失败。
- `release_status`：仅 `published` 通过（`staged` / `yanked` 均不通过）。
- `passed`：七项检查全部通过时为 `true`。
