# 发布教程

用 `qtcloud-devops release` 查看发布状态、发布版本与做发布合规审计。发布事实源由契约 `sources.release.type` 决定：`tag`（默认，git tag + GitHub Release 为正本）或 `release`（provider 发布记录 + 版本账本为正本）。

> 写操作（`release publish`）需要登录：`qtcloud-devops auth login`（或 CI 设置 `QTCLOUD_DEVOPS_TOKEN`，见 [认证教程](auth.md)）。`release status` / `release audit` 为公开读。
> provider 默认基址为线上网关，可用 `QTCLOUD_DEVOPS_API_BASE_URL` 覆盖；契约来源与读取规则见 [契约教程](contract.md)。

## 查看发布状态

```bash
qtcloud-devops release status            # 按契约事实源显示（tag：本地状态；release：provider 账本）
qtcloud-devops release status --remote   # 强制读 provider 账本（GET .../versions/{version}/ledger）
```

`--remote`（或契约 `sources.release.type: release`）按 scope 取当前版本（优先本地最新 tag，其次配置文件版本号）查询账本，输出：

- 发布记录状态（`staged` / `published` / `yanked`，无记录显示 `—`）
- 发布就绪 `readiness`（未就绪列出缺少项）
- 计划进度（`done/total`）
- 账本四件套：`plan` / `revision` / `artifact` / `use-case` 是否已登记

## 发布合规审计

```bash
qtcloud-devops release audit                  # 按契约事实源审计
qtcloud-devops release audit --scope cli      # 仅审计指定 scope
qtcloud-devops release audit --remote         # 强制读 provider 发布合规审计（GET /release-audits）
```

本地（`tag` 正本）审计规则：版本格式、Release 对账（`gh` 可用时）、tag ↔ CHANGELOG、Release body 与 CHANGELOG 同步、配置版本与最新 tag 一致、包元数据完整性：

| 语言 | 必需字段 |
|------|----------|
| Rust（`Cargo.toml`） | `description` / `license` / `repository` |
| Python（`pyproject.toml`） | `description` / `readme` |
| Dart（`pubspec.yaml`） | `description` / `homepage` |

远程（`release` 正本或 `--remote`）直接展示 provider `/release-audits` 的七项检查：`plan` / `revision` / `artifact` / `use_case` / `audit_test` / `audit_build` / `release_status`。

## 发布版本

1. 更新版本号与 CHANGELOG（`Cargo.toml` / `pyproject.toml` 与 scope 的 `CHANGELOG.md`）。CHANGELOG 版本段缺失时，发布流程会优先取 provider 账本的 revision `notes`，或按 plan 条目 `category` 分组生成，再回退 git log + LLM。
2. 提交本地改动并推送（`tag` 事实源需先推 main）。
3. 执行发布：

```bash
qtcloud-devops release publish -v cli/v0.12.0-beta.5 -y
qtcloud-devops release publish -v cli/v0.12.0-beta.5 --dry-run   # 仅预览
qtcloud-devops release publish -v cli/v0.12.0-beta.5 --force     # 强制重新发布（仅 tag 事实源）
```

`release publish` 按契约 `sources.release.type` 分流：

### tag 事实源（默认）

校验 CHANGELOG → 更新配置版本 / CHANGELOG 并提交 → 创建并推送 git tag → 创建 GitHub Release（预发布加 `--prerelease`）。

### release 事实源

发布前先校验 provider 账本 `readiness`（plan 存在且全部条目完成 + revision / artifact / use-case 已登记），未就绪直接阻断并列出缺失项。通过后：

1. 更新配置 / CHANGELOG 并提交；
2. `POST /releases` 登记发布记录（`staged`，含 repo / scope / version / 说明 / `reported_by`）；
3. `gh workflow run <scopes[].ci_workflow> --repo <owner/repo> -f version=<完整版本>` 触发 CI（如 `release-cli.yml` 的 `workflow_dispatch` 输入 `version`）。

登记与触发失败都只告警，不阻断发布命令完成。

## 校验与发布收口

- 发布前可用 `release audit` 自查；账本就绪与发布记录状态用 `release status --remote` 查看。
- 发布后确认：`tag` 事实源检查 tag 与 GitHub Release；`release` 事实源由 CI 发布并回写 provider，`release` 记录变为 `published`。
