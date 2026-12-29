---
name: qtcloud-devops
description: 量潮 DevOps 全生命周期入口（认证、构建、测试、发布、部署、规划一体）。当用户说"devops"、"认证"、"登录"、"auth"、"身份"、"构建"、"build"、"编译"、"测试"、"跑测试"、"覆盖率"、"coverage"、"test"、"CI 失败"、"规划"、"进度"、"plan"、"ROADMAP"、"部署"、"上线"、"起站"、"新域名"、"CDN"、"OSS 桶"、"deploy"、"站体检"、"查看站点状况"、"发布"、"评审"、"CI/CD"、"流水线"时使用。
---

# qtcloud-devops — 量潮 DevOps 全生命周期

> DevOps 全生命周期入口：生命周期 **build → test → release → deploy**，外加 provider 版本规划（plan）与开发阶段状态（develop）。
> 本技能以 `status`（看数据）和 `audit`（做评价）为主；`plan` 的写入子命令（init / add / update / done / reopen / remove / clean / delete）仅在用户明确要求修改规划时使用。
> **写操作前先登录**：经 provider 的写操作（如 `plan` 写命令）需要 qtcloud-auth 令牌，先执行 `qtcloud-devops auth login`（或设置 `QTCLOUD_DEVOPS_TOKEN`）；读操作保持公开。

## 流程

```
status（看数据）→ audit（对照标准做评价）→ 按生命周期执行（构建 / 测试 / 发布 / 部署 / 规划）
```

## 命令总表

| 命令 | 用途 |
|------|------|
| `qtcloud-devops status` | 聚合概览：contract → doctor → build → test → release |
| `qtcloud-devops audit` | 概览审计：聚合 build / test / release 审计 |
| `qtcloud-devops doctor status` | 环境诊断：检查 git/gh/cargo/python 等工具链 |
| `qtcloud-devops contract status` | 查看契约配置与状态（配置 `QTCLOUD_DEVOPS_API_BASE_URL` 时走 provider `GET /contract`，未配置时按仓库结构自动推断）；在线时同步 registry `Scope.package` 与本地清单包名 |
| `qtcloud-devops develop status` | 查看开发阶段状态（scope、配置版本、工作区） |
| `qtcloud-devops auth <login\|status\|logout>` | 身份认证：qtcloud-auth 设备码登录 / 查看身份与令牌有效期 / 退出（不打印令牌明文） |
| `qtcloud-devops plan <status\|show\|export\|import\|init\|add\|update\|done\|reopen\|remove\|clean\|delete>` | 版本规划（provider plan API，默认线上网关；读公开，写需登录；`export` / `import` 读写 ROADMAP / TODO Markdown 需登录、DeepSeek 按次计费；读请求 502/503/504 自动重试） |
| `qtcloud-devops build status` | 查看构建状态（编译、依赖、版本一致性） |
| `qtcloud-devops build clean` | 清理构建产物（target/、dist/ 等） |
| `qtcloud-devops build audit [--summary]` | 构建审计：检查编译器配置、CI 工作流、依赖声明；`--summary` 按 scope 聚合 `cargo check` 警告 |
| `qtcloud-devops build report --file <json>` | 上报构建制品（artifact）到 provider，成功后自动上报阶段完成 revision |
| `qtcloud-devops test status` | 查看测试状态（通过数、失败数、覆盖率） |
| `qtcloud-devops test clean` | 清理本地测试产物（覆盖率报告等） |
| `qtcloud-devops test audit` | 质量审计：扫描测试覆盖率、错误变体覆盖、门禁达标情况（有令牌时自动上报 `POST /audits`） |
| `qtcloud-devops test report --file <json>` | 上报用例能力清单快照（use-case）到 provider，成功后自动上报阶段完成 revision |
| `qtcloud-devops release status` | 查看发布状态（tag、CHANGELOG、GitHub Release） |
| `qtcloud-devops release audit [--scope <scope>]` | 发布合规审计：遍历历史 tag/Release/CHANGELOG 对账 |
| `qtcloud-devops release publish` | 发布版本：校验 CHANGELOG → 创建 tag → 推送远端 → 创建 GitHub Release |
| `qtcloud-devops deploy init --scope <scope> --domain <域名>` | 一键生成/升级部署能力（workflow + terraform） |
| `qtcloud-devops deploy status [--scope <scope>]` | 部署就绪度六项检查 |
| `qtcloud-devops deploy audit [--scope <scope>]` | 部署配置一致性/漂移审计 |

`status` / `audit` / `doctor status` / `deploy status` 为读操作（`contract status` 在线时会同步 package）；`clean`、`report`、各 `publish` / `init` 为写入操作。

## status — 看数据

> status 是 CLI 命令，聚合展示当下的原始数据，不做评价。

| 命令 | 用途 |
|------|------|
| `qtcloud-devops status` | 聚合概览：contract → doctor → build → test → release |
| `qtcloud-devops doctor status` | 系统诊断：检查 git/gh/cargo/python 等工具链 |
| `qtcloud-devops build status` | 查看构建状态 |
| `qtcloud-devops test status` | 查看测试状态和覆盖率 |
| `qtcloud-devops release status` | 查看发布状态（tag、CHANGELOG、GitHub Release） |

## audit — 做评价

> audit 是对照以下标准做评审，输出 ✅/❌。

### 指标基线

| 指标 | 合格 | 优秀 |
|------|------|------|
| 测试通过率 | 100% | 100% |
| 行覆盖率 | ≥ 80% | ≥ 95% |
| 编译 warning | 0 | 0 |
| clippy warnings | pre-existing 可接受 | 0 新增 |

### 必查项

- **gix-first**：是否有新增的 `std::process::Command::new("git")`？读操作必须用 gix
- **重复检测**：新函数是否与 `crate::contract` / `crate::source` / `crate::stage` 已有 API 重复？（如 `normalize_version`、`detect_language`）
- **依赖审查**：是否有不必要的新依赖？是否可用已有依赖替代？
- **path/registry**：本地 path 依赖是否已切回 crates.io registry？
- **错误处理**：使用自定义错误类型而非 `String`？实现了 `Display` + `Error` + `From`？
- **测试分层**：纯逻辑→单元测试，I/O 边界→集成测试（`tempfile`），异常路径全覆盖
- **CHANGELOG**：breaking change 必须标注并写明迁移路径

### 问题分级

| 级别 | 含义 | 处理方式 |
|------|------|---------|
| P0 | 不修不能发 | 正确性 bug、安全漏洞 |
| P1 | 建议发前修 | 架构背离、重复实现、不合理依赖 |
| P2 | 可发后修 | 代码风格、可维护性 |
| P3 | 值得记录 | 常规建议，不阻塞 |

## 认证 auth

> 写操作前先登录；读操作公开。

| 命令 | 用途 |
|------|------|
| `qtcloud-devops auth login [--name <name>]` | 设备码登录（qtcloud-auth）：展示确认页与短码，换得长期令牌并缓存到本地（0600） |
| `qtcloud-devops auth status` | 查看当前身份、令牌来源、令牌前缀与有效期（不打印令牌） |
| `qtcloud-devops auth logout` | 在身份云撤销本地令牌并清除本地凭据 |

- 令牌解析优先级：`QTCLOUD_DEVOPS_TOKEN` 环境变量 → 本地凭据文件（默认 `~/.config/quanttide/credentials.json`，与 `qtcloud-auth` CLI 共用，`QTCLOUD_CREDENTIALS` 可覆盖）。
- `QTCLOUD_DEVOPS_API_BASE_URL` 覆盖 provider 基址；`QTCLOUD_AUTH_BASE_URL` 覆盖身份云地址。
- 经 provider 的写操作（如 `plan` 写命令）未登录或令牌无效时返回 401，CLI 提示先 `auth login` 且不自动重试写入；读命令公开。
- 教程：`docs/user-guide/auth.md`；命令参考：`docs/api-references/cli/auth.md`。

## 规划（provider plan API）

> 规划正本在 provider 的版本规划 API（plan），以版本为锚点（`(repo, scope, version)` 唯一键）。
> 本地 `ROADMAP.md` / `TODO.md` 文件方案已废弃，本地规划命令（`plan doctor` / `plan audit` /
> `plan todo-from-audit` / `plan roadmap-from-audit` / `plan status` / `plan clean`）已随本地规划文件下线。

- CLI 侧已提供 `qtcloud-devops plan`（v0.12.0-beta.1 起，`status / show / init / add / update / done / reopen / remove / clean / delete`；`export` 自 v0.12.0-beta.6 起，`import` 自 v0.12.0-beta.7 起）；默认基址为线上网关，`QTCLOUD_DEVOPS_API_BASE_URL` 可覆盖，网关 / FC 冷启动的 `502` / `503` / `504` 自动重试。
- 写命令（`init / add / update / done / reopen / remove / clean / delete`）需要登录（`qtcloud-devops auth login` 或 `QTCLOUD_DEVOPS_TOKEN`）；`status` / `show` 为公开读；`plan export` / `plan import`（DeepSeek 导出 / 导入，按次计费）也需登录；`export` 的 `-v` 传正式版导出该版本 TODO、省略导出 ROADMAP，`-o` 写文件、`--json` 取 `{"markdown":"..."}`；`import --file <md|->` 读取 Markdown 并调 `PUT`（`-v` 传正式版导入 TODO，省略导入 ROADMAP），`--json` 原样输出 `PlanResponse[]`。
- 设计：`docs/api-references/provider/plan.md`（provider）、`docs/api-references/cli/plan.md`（CLI 对接设计）
- 教程：`docs/user-guide/plan.md`

| 操作 | 接口 |
|------|------|
| 列出 scope 下所有 plan | `GET /repos/{repo}/scopes/{scope}/plans` |
| 查看版本 plan | `GET /repos/{repo}/scopes/{scope}/versions/{version}/plan` |
| 导出 ROADMAP Markdown（需登录，DeepSeek） | `GET /repos/{repo}/scopes/{scope}/roadmap` |
| 导出 TODO Markdown（需登录，DeepSeek） | `GET /repos/{repo}/scopes/{scope}/versions/{version}/todo` |
| 导入 ROADMAP Markdown（需登录，DeepSeek） | `PUT /repos/{repo}/scopes/{scope}/roadmap` |
| 导入 TODO Markdown（需登录，DeepSeek） | `PUT /repos/{repo}/scopes/{scope}/versions/{version}/todo` |
| 创建版本 plan | `POST /repos/{repo}/scopes/{scope}/versions/{version}/plan` |
| 新增条目 | `POST .../plan/items` |
| 修改条目 | `PATCH .../plan/items/{item_id}`（`title` / `category` / `done`） |
| 删除条目 | `DELETE .../plan/items/{item_id}` |
| 清理已完成条目 | `POST .../plan/clean` |
| 删除版本 plan | `DELETE .../plan` |

- 版本必须先登记在 registry（repo → scope → version），plan 不创建版本。
- `category` 取值：`added` / `changed` / `fixed` / `removed` / `deprecated` / `security`。

## 开发 develop

| 命令 | 用途 |
|------|------|
| `qtcloud-devops develop status` | 查看开发阶段状态（scope、配置版本、工作区） |

编码阶段命令统一为 `develop`（原 `code status` 子模块视图与 `code audit` 已下线）；`deps` / `consistency` 架构健康深化见 `v0.12.1`。

## 构建 build

| 命令 | 用途 |
|------|------|
| `qtcloud-devops build status` | 查看构建状态（编译、依赖、版本一致性） |
| `qtcloud-devops build clean` | 清理构建产物（target/、dist/ 等） |
| `qtcloud-devops build audit [--summary]` | 构建审计：检查编译器配置、CI 工作流、依赖声明；`--summary` 按 scope 聚合 `cargo check` 警告 |
| `qtcloud-devops build report --file <json>` | 上报 artifact 元数据（请求体同 `PUT .../artifact`：`artifacts: [{name, kind, digest, location, size}]`），成功后自动上报阶段完成 revision（失败仅告警） |

`build audit` / `build report` 在有 qtcloud-auth 令牌时会自动上报 provider（`POST /audits` / `PUT .../artifact` + `PUT .../revision`），失败仅告警；`build status` / `build audit` 读操作，`build clean` / `build report` 写操作。

## 测试 test

### 1. 诊断环境

```bash
qtcloud-devops doctor status
```

确认项目用到的语言对应的工具链全部可用（git、gh、cargo、python、go、flutter、node 等按需显示）。

### 2. 运行测试

手动执行对应语言的测试和覆盖率命令：

| 语言 | 测试命令 | 覆盖率命令 |
|------|---------|-----------|
| Rust | `cargo test` | `cargo llvm-cov --lcov` |
| Python | `python -m pytest` | `coverage xml` |
| Go | `go test ./...` | `go tool cover` |
| Dart/Flutter | `flutter test` | `flutter test --coverage` |
| TypeScript | `npm test` | `npx nyc --reporter=lcov` |

覆盖率报告生成后，`test status` 即可读取并显示百分比。

### 3. 审计测试质量

```bash
qtcloud-devops test audit
```

对照契约质量门禁检查：函数覆盖率、错误变体覆盖、门禁达标情况。输出 ✅/❌；有令牌时自动把审计报告上报 provider（`POST /audits`，失败仅告警）。

需要人工维护能力快照时用 `qtcloud-devops test report -v <版本> --file use-cases.json`（请求体同 `PUT .../use-case`：`cases: [{key, title, group, status, criteria, evidence}]`），成功后自动上报阶段完成 revision。

### 4. 检查结果

```bash
qtcloud-devops test status
```

确认以下全部通过：

- 测试全部通过（0 failed）
- 覆盖率 ≥ 80%（默认阈值，可在契约中调整）
- 构建通过（`cargo check` / `uv check` / `go vet` 等）

### 5. 写入复盘

如果 CI 失败或测试发现问题，将失败原因、修复方式、后续预防措施写入 `data/report/`。

### 覆盖率阈值

默认 80%，定义在 `default_threshold()` 中。可在契约按 scope 覆盖：

```yaml
stages:
  test:
    threshold: 90

scopes:
  cli:
    test_threshold: 85  # scope 级覆盖
```

`test status` 输出中会显示阈值和是否达标：

```text
覆盖率: 88.3% ✅（阈值 80%）
```

### 测试方法论

#### 分层测试

```
CLI 集成测试（tests/cli.rs）     — 通过真实二进制运行
库集成测试（tests/release.rs）   — 调用库函数 API
单元测试（src/**/mod.rs）        — 纯函数和格式化分支
```

#### 可测试性

输出函数使用 `_to(writer)` 模式，不直接 `println!`：

```rust
// 可测试
pub fn status_to(writer: &mut impl Write) -> io::Result<()> {
    writeln!(writer, "结果: {}", data)?;
}
```

#### 覆盖率目标

| 区间 | 策略 |
|------|------|
| < 80% | 补基本测试 |
| 80-90% | 重构提可测试性（println → writeln） |
| 90-95% | 加集成测试覆盖 main.rs 和 I/O |
| > 95% | 接受，不继续投入 |

### 常见问题

#### 覆盖率低于阈值

```bash
# 本地生成覆盖率报告查看详情
cargo llvm-cov --lcov --output-path target/coverage/lcov.info
# 检查哪些模块未覆盖
# 补测试后重新运行测试和覆盖率
cargo test && cargo llvm-cov --lcov
qtcloud-devops test status
```

#### 测试失败

测试失败时先修复再重新运行。`cargo test` 失败会中断，不会生成覆盖率报告。

#### CI 测试失败

CI 中 `test-rust` workflow 监听 `release: [published]` 事件自动触发。如果失败：

1. 本地复现：`cargo test`
2. 查看失败原因
3. 修复后 `git push`，推送会自动触发新的 CI 运行
4. CI 通过后继续发布流程

## 部署与上线 deploy

量潮各仓静态站（site / studio / docs）与服务的部署能力生成、配置审计、发版上线与体检。生命周期位置：build → test → release → **deploy**。

### deploy init — 一键生成/升级部署能力

```bash
qtcloud-devops deploy init --scope <scope> --domain <域名> [--bucket <桶>] [--repo <org/repo>] [-f] [--dry-run]
```

按契约推导部署形态（site/studio/provider/docs 与技术栈），生成两件：`.github/workflows/deploy-<scope>.yml`（根级 workflow，`-target=module.<scope}` 精确应用该 scope 的 IaC）与 `manifests/terraform/`（provider/variables/platform 薄声明，仅缺失时生成）。`--dry-run` 只预览不落盘；`-f` 覆盖已存在文件。

### deploy status — 部署就绪度

```bash
qtcloud-devops deploy status [--scope <scope>]
```

六项 OK/MISSING：workflow、terraform、SPA 回退、缓存分离、私有回源、secrets。

### deploy audit — 配置一致性/漂移

```bash
qtcloud-devops deploy audit [--scope <scope>]
```

同样六项，缺什么给修复建议。这六项是族内踩过的坑的代码化——SPA 回退缺了子路由刷新 404、缓存不分离开着旧 JS、私有回源缺了 RAM 无公共读时 CDN 拉不到源。**改完部署配置跑一次 audit，绿了再发。**

### 发版上线（改完 → 线上）

版本号、CHANGELOG、tag 本体归 `qtcloud-github-release`；本节只管从提交到线上验收。

1. **改动只落站目录**（如 `src/site/`）。验收：`git diff --cached --name-only` 只含本次意图的文件，逐路径 `git add`，不用 `git add -A`（工作区常躺着别的会话的改动）。
2. **本地双过再提交**：站目录下 `npm run test && npm run build`——Actions 只是重新构建，本地不验等于把构建错误发上线。
3. **改名类改动先 grep 残余**：`grep -rn '旧串' src/` 连测试一起查，旧串 0 残留。
4. **两层提交**：子模块 commit → 主仓指针 commit，主仓 `git status -sb` 干净。
5. **先推两个仓的 main，再打 tag**——tag 必须指向远端已有的提交。
6. **打 tag 推送**：前缀必须匹配该仓 workflow `on.push.tags` 过滤（`site/v*`、`lite/v*` 等，以目标仓 workflow 为准）；推错前缀不触发也不报错。**动手前先读目标仓 workflow 的 `on:` 段**——不是所有仓都 tag 发版（qtgame-war 是 `on.push.branches: [main]`，推 main 即上线，打 tag 无任何效果）。
7. **盯到成功**：`gh run list --repo <org>/<repo> --workflow deploy-*.yml --limit 2` 轮询到 `completed success`；tag 刚推时列表可能还没有，隔 10~20 秒再查。**多 job 的 run 逐 job 看 conclusion**：steps 里出现 `skipped`（缺该仓专属 secrets）＝那条路根本没发，run 的绿色只覆盖发出去的那条。
8. **回读线上，不看 HTML**（见下节验收）。

#### 上线验收：回读 bundle，不看首页

SPA 的 index.html 内容不随文案变，新文案在带 hash 的 JS bundle 里：

```bash
HTML=$(curl -sS --max-time 20 https://<域名>/)
JS=$(echo "$HTML" | grep -oE '[a-z]+/index-[^"]+\.js' | head -1)   # 别写 [A-Za-z0-9_]+，首字符为 - 的 Vite 哈希会整条 miss
curl -sS --max-time 30 "https://<域名>/$JS" -o /tmp/live.js
grep -qF "本次新增的文案串" /tmp/live.js && echo new:hit
grep -qF "本次删除的旧文案串" /tmp/live.js || echo old:gone
```

新串命中 **且** 旧串消失才算上线；只中一条先当 CDN 没刷：隔 20~40 秒重试（实测刷新 45 秒级，一轮连发几个 alpha 时前两三次供旧 bundle 是常态）。**重试到第 4 次仍是旧哈希就不再等**，回头查 run 是否真 success、是否被 concurrency 取消。只改版本号不动文案时 bundle 哈希不变，改用 DOM 断言验收。**grep 的判据是页面真渲染出来的串**，不是长得像版本号的串——拿只写在 `package.json` 里、页面根本不显示的号去 grep 恒 0，会白等好几轮。固定名产物（Taro 的 `js/app.js`）没有哈希可借：验 `Cache-Control: no-cache` + 线上同名文件的新旧串，开真浏览器跑一遍。**别用首页标题或截图验收**——index.html 永远看不出换没换文案。

#### 版本两层，别混

产品级版本一个，落主仓根 `VERSION`（单行）+ 根 CHANGELOG 顶条，打无前缀 tag `X.Y.Z-beta.N`；各 scope 另有自己的组件号（package.json / scope CHANGELOG / `site|lite/v*` tag）。两层各走各的序列，组件号跑在产品号前面是正常形态。**号由人定**，判据是文档与测试走到哪一步（0.0.x 有设计稿不能跑 → 0.1.0-alpha 骨架冒烟 → 0.1.0-beta 分工写定全绿 → 0.1.0 端到端走通 → 1.0.0 文档与实现一致），不是代码行数。

### 起站（新域名 / 新桶，只做一次）

1. **先比对兄弟仓选路子**，用 `deploy init` 起头生成 workflow + terraform：族内两条——轻量（workflow 只构建上传，基础设施脚本入仓）与 IaC（terraform job）。不写从没 apply 过的 terraform（写了没 apply＝状态与现实漂移）；本机 `terraform init` 残留旧 state 会停在交互提示，加 `-reconfigure -input=false`；provider 被限流时按 init 生成的文件头注释走 CLI 落地并明写「线上由 CLI 创建，待 terraform import 收敛 state」。
2. **workflow 先于 tag 入库**：init 生成的 workflow 提交推到 main 之后再打 tag——tag 指向的提交不含 workflow 就不触发。secrets 用 org 级 `ALIYUN_ACCESS_KEY_ID/SECRET`，新仓直接继承，run 里 `Setup ossutil` 一步 success 即证。
3. **云侧手工**（坑库正本：`quanttide-founder-private` 的 `data/archive/hermes/skills-2026-10-27/quanttide-devops/aliyun-static-site-deploy/`，别从零试）：建桶 `ossutil mb` + `website --method put` 设 index/error 后**立刻 get 回读**（put 无输出也可能是没生效）→ CDN `AddCdnDomain`（Sources 必须 JSON 数组串）→ 私有回源三件套 → acme.sh 签证书 `--install-cert --reloadcmd` 装续期钩子（三层子域泛域名盖不住，要单域名签）→ DNS CNAME（RR 写全相对名如 `lite.founder`，`dig` 直查确认）→ 轮询 `DomainStatus=online` + `ServerCertificateStatus=on`（配置类还要轮询到 success 才算生效）。**新域名首验不等 DNS 全生效**：用 `curl --resolve <域名>:443:<边缘IP>` 钉住边缘节点直测链路，通了 tag 才是「复现」而不是「首次冒险」。

### 站体检（用户说"查看 X 的状况"）

只读盘点，报告分「健康的／断的／残留」三栏：

1. **代码与线上同不同版**：本地 `git for-each-ref refs/tags/<前缀>` 对 `git ls-remote --tags`，tag 指向 HEAD 即线上即代码；最近一次 run 之后 main 若只有文档提交就不必重发。CLI 侧跑 `deploy status` 与 `deploy audit`。
2. **四件基础设施加到期日**：`ossutil stat oss://<桶>`、`DescribeCdnDomainDetail`（DomainStatus、证书状态、源站桶指对没）、`DescribeDomainCertificateInfo`（到期）、`curl -sI`（200 与 301→HTTPS）。
3. **逐 job 看有没有 skipped 的路**——有就是链路断而 run 照样绿。
4. **桶与本地产物对一遍**：`ossutil ls` 与本地 `dist*` 相减，多出来的是孤儿（上一版 chunk、测试件）。
5. **标题与站名**：`<title>` 还是占位串就单列一条；改名属发版，交回发布流程。

### 坑

- **连发两个 tag 会被 `concurrency: cancel-in-progress` 互压**：后到的 run 取消前一个，前一个 tag 的构建不出线。打完一个等 `completed success` 再打下一个；run 是 `cancelled` 时线上未必是预期版本，只能靠回读 bundle 认版。
- **deploy-site 与 deploy-studio 是两条 workflow**：换站要换 workflow 名与 tag 前缀，别拿 site 的 run 列表等 studio。
- **固定名资源不许长缓存**：产物文件名带内容 hash 可长缓存；不带（Taro `js/app.js`）上传必须 `no-cache`，否则新 index 配旧 JS、首屏跑旧逻辑而 curl 全绿。
- **回源改写会把 `/assets/` 吞成 index.html**：`back_to_origin_url_rewrite` 的 source_url 必须豁免 `assets/`（正确形态 `^/(?!index\.html$|404\.html$|assets/).*`）；`deploy audit` 的「SPA 回退」项查的正是这类配置，缺了先跑 audit。修时 `BatchSetCdnDomainConfig` 是新增不是替换，写入新规则后要 `DeleteSpecificConfig` 删旧 ConfigId。
- **公共读的顺序：先关桶级 BPA 再设 ACL**：新桶 `set-acl` 报 `Put public bucket acl is not allowed` 是 BPA 还开着，不是账号禁公共读；`ossutil set-acl ... public-read --bucket` 漏 `--bucket` 报 `set object acl invalid url`。关 BPA 后仍 403 才是真禁公共读，转私桶回源（响应头 `x-oss-cdn-auth: success` 为证）。
- **深链直开 404、正文却是首页＝族内已知形态**：OSS `error_document` 只换正文不改状态码，没被要求就别修，先一句话说明是族内现状。
- **`ossutil cp` 只增不删**：下架文件留孤儿，清法对每条 `ossutil rm -f` + `RefreshObjectCaches --ObjectType File`（取值只有 File/Directory/Regex/IgnoreParams），回读到 404。
- **他报首屏错、你复现不出＝先查他那端缓存**：服务端回读全绿只说明源站对；固定名长缓存是头号嫌疑，先把他那端弄干净再动服务端。
- **CHANGELOG 是史实不是说明书**：旧版被推翻的口径不回改，纠正写进新条目。

### 与其他技能的分工

- 版本号、CHANGELOG、tag、GitHub Release → `qtcloud-github-release`
- 站点下线、云资源拆除 → hermes 技能 `quanttide-app-endpoint-init`（「下线一个端位」，拆除顺序不可换）
- FC 服务部署（非 tag 触发）→ hermes 技能 `quanttide-fc-deploy`
- 发完三层子模块指针回读 → hermes 技能 `repo-family-push`

发布、提交、子模块、审查四条已迁 qtcloud-github 仓 `assets/skills/`：`qtcloud-github-release`、`qtcloud-github-commit`、`qtcloud-github-submodule`、`qtcloud-github-audit`。

## 路由规则

1. 匹配触发词 → 定位到对应生命周期章节（规划 / 构建 / 测试 / 发布 / 部署）执行
2. 不明确时 → 先跑 `status` 看数据，然后 `audit` 对照标准评价，再按生命周期顺序推荐下一步
3. 跨阶段任务 → 按 build → test → release → deploy 依次执行
