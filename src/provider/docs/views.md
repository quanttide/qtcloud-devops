# 版本账本与云视图（views）设计

> 只读聚合视图：数据全部来自 provider 已持有的 registry / plan / revision / artifact / use-case / release / deployment / audit 记录
> （均由 CLI / CI / agent 上报），**不调用 CLI、不拉取 git、不调云厂商 API**。路由直挂，不带 `/api` 前缀。

## 1. 版本账本（ledger）与发布就绪

`GET /repos/{repo}/scopes/{scope}/versions/{version}/ledger` 一次返回该版本的五个实体（可为 null）与发布就绪判定：

```json
{
  "repo": "qtcloud-devops",
  "scope": "cli",
  "version": "v0.14.0",
  "prerelease": false,
  "plan": {"...": "...", "progress": {"done": 1, "total": 1}},
  "revision": null,
  "artifact": null,
  "use_case": null,
  "release": null,
  "readiness": {"ready": false, "missing": ["revision", "artifact", "use_case"]}
}
```

- 路径先按 `repo → scope → version` 解析 registry，任一不存在返回 `404 not_found`（账本不创建版本）。
- `release` 按 release 记录的 `version` 键查找：scope 为仓库 `default_scope` 时不带前缀（如 `v2.0.0`），否则为 `scope/version`（如 `cli/v0.14.0`）。
- `readiness` 只看账本四件套：`plan` 存在且全部条目 `done`（空 plan 视为无未完成条目）、`revision` / `artifact` / `use_case` 已登记；`release` 不计入（避免与 `published` 前置校验循环）。规则同时被 `POST /releases/{id}/publish` 与创建直发 `published` 复用，判定实现只在 `internal/readiness`。

## 2. contract ↔ registry 漂移检测（drift）

`GET /repos/{repo}/scopes/drift` 对照契约的 scope 定义与本仓库已登记的 scope，返回漂移项：

```json
{
  "repo": "qtcloud-devops",
  "in_sync": false,
  "missing": ["site"],
  "extra": ["legacy"],
  "mismatched": [
    {"scope": "cli", "field": "ci_workflow", "contract": "release-cli", "registry": "other"}
  ]
}
```

- 只比对 `dir` / `language` / `ci_workflow` 三项；契约未声明（空值）的字段不构成期望，不参与比对。
- `missing`：契约有、registry 未登记；`extra`：registry 已登记、契约无定义；`mismatched`：同名字段取值不一致（按 scope、字段固定顺序排序）。
- 契约读取失败返回 `502 contract_unavailable`（契约不存在同此错误码）；仓库不存在返回 `404 not_found`。
- registry 的 `Scope.CIWorkflow` 是该比对的数据来源；`drift` 为保留 scope 名，创建 scope 时拒绝。

## 3. scope 状态云视图（GET /scopes）

`GET /scopes?repo=`（`repo` 可选）返回 scope 状态数组（按 repo、scope 名升序）：

```json
[
  {
    "repo": "qtcloud-devops",
    "name": "cli",
    "dir": "src/cli",
    "language": "rust",
    "package": "qtcloud-devops-cli",
    "ci_workflow": "release-cli",
    "versions": {"total": 2, "planned": 1, "released": 1, "yanked": 0},
    "latest_version": "v0.14.0",
    "latest_release": {"id": "...", "version": "cli/v0.15.0", "status": "staged", "prerelease": true, "updated_at": "..."}
  }
]
```

- `versions` 是 registry 版本按 lifecycle 的计数；`latest_version` 是按语义化版本最大的已登记版本（`versiontag.Compare`），无版本时省略。
- `latest_release` 是该 scope 最近更新的发布记录（`updated_at` 最新，同刻取更高版本），无记录时为 `null`。
- `repo` 过滤不匹配时返回 `[]`（与 `/releases` 的过滤语义一致）。

## 4. deploy 就绪度 / 漂移云视图（GET /deployments）

`GET /deployments?repo=&scope=`（均可选）返回部署登记数组（按 repo、scope、版本升序），每项是 Deployment 响应 + 两个只读字段：

```json
{
  "id": "...", "repo": "qtcloud-devops", "scope": "cli", "version": "v0.13.0",
  "prerelease": false,
  "targets": [{"name": "prod", "status": "deployed"}],
  "summary": {"total": 1, "pending": 0, "deployed": 1, "failed": 0, "retired": 0},
  "ready": true,
  "drift": {"drifted": true, "expected_version": "v0.14.0"}
}
```

- `ready`（就绪）：`pending` 与 `failed` 为 0，且至少有一个 `deployed` 目标（`retired` 目标不阻碍）。
- `drift`（漂移）：与同 scope 最新已发布（`published`）release 的裸版本不一致时为 `drifted: true` 并给出 `expected_version`；该 scope 没有任何 `published` release 时无参照，按未漂移处理。
- 数据来自 `deployments` 集合与 `releases` 集合，不重算部署结果。
