# qtcloud 仓怎么发版

qtcloud 有六个 scope，tag 同时是部署触发器。这张表是映射的正本（仓内曾有的 `.quanttide/devops/contract.yaml` 已删）。

## tag 与部署

| tag 形式 | 触发 |
|----------|------|
| `lite/v*`、`v*.*.*` | `deploy-lite.yml`：构建 Taro 并上传小程序体验版，另可 `workflow_dispatch` 手工填版本号 |
| `studio/**` | `deploy-studio.yml`：构建上传 OSS 并刷新 CDN |
| `site/**` | `deploy-site.yml`：门户部署 |
| `docs/**` | `deploy-docs.yml`：构建 MyST 文档站并发布 |
| `cli/*` | `release-cli.yml`：校验版本与 CHANGELOG、fmt/test/clippy，构建多平台二进制并发 Release |
| `provider/**` | `deploy-provider.yml`：go vet + test 后上 FC |

发布前确认该 tag 触发的部署就是本次想要的结果；不需要触发部署的改动别打 tag。

## 规则

- **先更新 CHANGELOG.md（在 scope 子目录，如 `src/lite/CHANGELOG.md`），提交推送，再发布**
- 发布前工作区干净（`git status` 无未提交变更）
- 版本号以 CHANGELOG 条目为准；CLI 只自动同步 `Cargo.toml` / `pyproject.toml`，`package.json` / `pubspec.yaml` 需手动对齐
- scope 子目录没有 `CHANGELOG.md` 的先创建并写入 `## [X.Y.Z]` 条目再发布
- **GitHub Release 正文的取法随 CLI 版本**：0.11 一律取**根目录** `CHANGELOG.md`（scope 发布要在根也写同号条目，否则 notes 为空）；仓内 Unreleased 已改成取 **scope 自己的** `CHANGELOG.md`、缺失时才回退仓根。按你手上 CLI 版本对一下 `qtcloud-devops --version`，拿不准就在两处都写同号条目。
- **CLI 只推送 tag，不推送分支**：自动产生的版本提交留在本地分支，需另行 `git push` 同步，否则下次拉取出现分叉

## 预检查

```bash
qtcloud-devops release audit --scope <scope>   # 七项：版本号格式、配置文件一致性、CHANGELOG、工作区、标签冲突、远程可达性、GitHub Release
qtcloud-devops release audit                    # 根级发布或看全局
```

七项全过才继续。常见失败项与处置：

| 错误 | 原因 | 处置 |
|------|------|------|
| CHANGELOG.md 不存在 | scope 子目录没有 CHANGELOG | 创建并写 `## [X.Y.Z]` 条目后再发布 |
| CHANGELOG.md 未找到版本记录 | 忘写条目或版本号不匹配 | 补条目（去 `v` 前缀） |
| 配置文件版本不一致 | `package.json` / `pubspec.yaml` 与目标版本不符 | 手动对齐并提交 |
| 标签已存在 | 重复发布 | audit 判不通过；`publish` 会复用旧 tag，确认后 `-f` 强制重建 |
| Release notes 为空 | 根 CHANGELOG 无对应条目 | 要带说明就在根 CHANGELOG 补一条 |
| LLM 未配置提示 | `LLM_API_KEY` 未设置 | 按规则先手写 CHANGELOG，不依赖自动生成 |

## 发布与核对

```bash
qtcloud-devops release publish -v <scope>/vX.Y.Z --dry-run   # 预览，不做任何事
qtcloud-devops release publish -v <scope>/vX.Y.Z             # 正式发布（-y 跳过确认）

gh release view <scope>/vX.Y.Z --repo quanttide/qtcloud       # 发布后核对
git status                                                    # "chore: prepare release" 之类的新提交要 git push 同步
```

需强制重发（删旧 tag 与 Release 后重建）：`qtcloud-devops release publish -v <scope>/vX.Y.Z -f`。

## 发布前检查清单

- [ ] 预检查（`release audit`）全部通过
- [ ] CHANGELOG 条目已提交推送
- [ ] 工作区干净
- [ ] 已确认该 tag 触发的部署行为符合预期
- [ ] 已向用户确认发布
