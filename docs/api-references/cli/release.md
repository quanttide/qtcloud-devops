# 发布管理

所有发布命令在 `release` 子命令组下。发布事实源由契约 `sources.release.type` 决定（缺省 `tag`）：`tag` 使用 git tag + GitHub Release；`release` 使用 provider 发布记录与版本账本。

## 命令

### release status

```bash
qtcloud-devops release status [--remote]
```

| 选项 | 说明 |
|------|------|
| `--remote` | 强制读 provider 账本（`GET /repos/{repo}/scopes/{scope}/versions/{version}/ledger`），忽略契约事实源 |

默认按契约 `sources.release.type`：`tag` 显示本地 tag / 未发布提交 / CHANGELOG 一致性；`release` 显示 provider 账本状态（发布记录、`readiness`、计划进度、账本四件套）。

### release audit

```bash
qtcloud-devops release audit [--scope <scope>] [--remote]
```

| 选项 | 说明 |
|------|------|
| `--scope` | 仅审计指定 scope |
| `--remote` | 强制读 provider 发布合规审计（`GET /release-audits?repo=&scope=`） |

- 本地（`tag` 正本）检查项：版本格式、Release 对账（`gh` 可用时）、tag ↔ CHANGELOG、Release body、配置版本、包元数据完整性（Rust `description`/`license`/`repository`；Python `description`/`readme`；Dart `description`/`homepage`）。
- 远程（`release` 正本）逐条展示 provider `/release-audits` 的七项检查（`plan` / `revision` / `artifact` / `use_case` / `audit_test` / `audit_build` / `release_status`）。

### release publish

```bash
qtcloud-devops release publish [-v <version>] [-y] [--force] [--dry-run] [--registry <target>]
```

| 选项 | 说明 |
|------|------|
| `-v`, `--version` | `vX.Y.Z` 或 `scope/vX.Y.Z`；省略时自动检测 |
| `-y`, `--yes` | 跳过确认 |
| `-f`, `--force` | 强制重新发布（仅 `tag` 事实源：删除旧 tag / Release 后重建） |
| `--dry-run` | 仅预览，不执行写操作 |
| `--registry` | CI 发布目标提示（`crates` / `pypi` / `pub-dev`） |

发布前门禁：`release` 事实源下校验 `GET .../ledger` 的 `readiness`（plan 完成 + revision / artifact / use-case 已登记），未就绪阻断并列出缺失项。

执行差异：

- `tag`：校验 CHANGELOG → 更新配置版本 / CHANGELOG 并提交 → 建 tag 并推送 → `gh release create`。
- `release`：更新配置 / CHANGELOG 并提交 → `POST /releases` 登记 `staged`（repo / scope / version / notes / `reported_by`）→ `gh workflow run <ci_workflow> -f version=<完整版本>`；登记 / 触发失败仅告警，不阻断。

CHANGELOG 段落来源：本地版本段优先；缺失时取 provider 账本 revision `notes`，或按 plan 条目 `category` 分组生成（`### Added` 等），最后回退 git log + LLM。

## 退出码

`0` 成功；`1` 业务 / 网络 / 审计未通过（含 provider 4xx/5xx、readiness 未就绪、账本读取失败）；参数错误由 clap 返回非 0。
