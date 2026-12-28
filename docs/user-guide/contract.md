# 契约（contract）教程

契约是量潮 DevOps 云的规则正本：规定仓库有哪些 scope、每个阶段跑什么命令与阈值、版本号从哪里读、载体平台与制品库是什么。provider 读取并下发契约，用户通过 `qtcloud-devops` CLI 接入并读取（`qtcloud-devops contract status`），CLI / CI / studio 按契约对齐行为；契约本身不是版本登记（不带 `id`、`repo`、`version`）。

## 四维结构

| 维度 | 字段 | 说明 |
|------|------|------|
| 时序（stages） | `build` / `test` / `release` | 各阶段命令、覆盖率阈值、changelog 名、发布前动作、发布触发条件（`release.trigger`） |
| 载体（platform） | `source_control` / `pipeline` / `artifact_registry` | 源码托管 / CI / 制品库 |
| 事实源（sources） | `version` / `release` | 版本号来源（`type` 与可选的 `path`）；发布事实源（`release.type`: `tag` / `release`） |
| 上下文（scopes） | `scopes` | scope 边界：目录、语言、构建工具、发布覆盖（含 `trigger`）、`ci_workflow` 等 |

## 获取契约

通过 `qtcloud-devops` CLI 读取（配置了 `QTCLOUD_DEVOPS_API_BASE_URL` 时在线请求 provider `GET /contract`，失败回退本地缓存 / 自动推断）：

```bash
# 默认连线上网关
qtcloud-devops contract status

# 本地 provider 联调（cd src/provider && go run ./cmd/server）
QTCLOUD_DEVOPS_API_BASE_URL=http://localhost:8080 qtcloud-devops contract status
```

- `qtcloud-devops contract status` 的「来源」行展示本次使用的来源：`provider GET /contract（在线）` / `本地缓存（provider 不可达）` / `按仓库结构自动推断`（未配置 `QTCLOUD_DEVOPS_API_BASE_URL` 时不访问网络，直接按仓库结构自动推断）；`Stages.release` 行展示 `trigger`（缺省 `published`），`Sources` 行展示 `release`（缺省 `tag`）；在线读取时还会对比 registry `Scope.package` 与本地清单包名，不一致时 `PATCH /repos/{repo}/scopes/{scope}` 同步（失败仅告警）。
- 底层接口为 `GET /contract`（线上网关 `https://api.quanttide.com/qtcloud-devops/contract`，`/qtcloud-devops/*` 转发到 provider 根路径）；CLI 内部调用它，接口设计见 `src/provider/docs/contract.md`。
- 正本在云端 OSS：桶 `qtcloud-devops-provider`，对象键 `contract.yaml`（由 `QDEV_OPS_CONTRACT_KEY` 指定）。
  本地 / CI 用 `file` 驱动时读取 `<QDEV_OPS_STORAGE_PATH>/contract.yaml`（默认 `data/contract.yaml`）。
- provider 每次请求都从 `quanttide-core` 的 `storage` 重读契约，所以改动契约不需要重启或发镜像版本。
- YAML 的 `scopes` 是「名称 → 配置」映射；响应中转为有序数组（保留声明顺序），每项带 `name`；未声明 `scopes` 时返回 `[]`。

## YAML 示例

```yaml
stages:
  build:
    command: cargo build --release
  test:
    command: cargo test
    threshold: 80
  release:
    changelog: CHANGELOG.md
    pre_publish:
      - cargo publish
    trigger:
      status: staged

platform:
  source_control: github
  pipeline: github_actions
  artifact_registry: crates

sources:
  version:
    type: cargo
  release:
    type: release

scopes:
  cli:
    dir: src/cli
    language: rust
    build_tool: cargo
    registry: crates
    test_threshold: 90
    ci_workflow: release-cli
```

## 响应示例

```json
{
  "stages": {
    "build": {"command": "cargo build --release"},
    "test": {"command": "cargo test", "threshold": 80},
    "release": {"changelog": "CHANGELOG.md", "pre_publish": ["cargo publish"], "trigger": {"status": "staged"}}
  },
  "platform": {
    "source_control": "github",
    "pipeline": "github_actions",
    "artifact_registry": "crates"
  },
  "sources": {
    "version": {"type": "cargo"},
    "release": {"type": "release"}
  },
  "scopes": [
    {
      "name": "cli",
      "dir": "src/cli",
      "language": "rust",
      "build_tool": "cargo",
      "registry": "crates",
      "test_threshold": 90,
      "ci_workflow": "release-cli"
    }
  ]
}
```

## 字段说明

### stages（全局阶段）

| 字段 | 说明 |
|------|------|
| `build.command` | 构建命令（如 `cargo build --release`） |
| `test.command` | 测试命令（如 `cargo test`） |
| `test.threshold` | 覆盖率阈值（百分比）；scope 可用 `test_threshold` 覆盖 |
| `release.changelog` | CHANGELOG 文件路径（默认 `CHANGELOG.md`） |
| `release.pre_publish` | 发布前动作命令列表（如 `cargo publish`） |
| `release.trigger.status` | 发布记录处于指定状态时触发 CI（`staged` / `published`；缺省由消费方解释） |

### platform（载体）

| 字段 | 取值（消费方口径） |
|------|--------------------|
| `source_control` | `github` / `gitlab` / `gitee` |
| `pipeline` | `github_actions` / `gitlab_ci` / `jenkins` |
| `artifact_registry` | `crates` / `pypi` / `pubdev` / `npm` / `github_releases` / `docker` / `none` |

### sources（事实源）

| 字段 | 说明 |
|------|------|
| `version.type` | 版本号来源：`cargo` / `pyproject` / `tag_only` / `pubspec` / `package_json` / `auto`（默认） |
| `version.path` | 可选；版本配置文件的相对路径 |
| `release.type` | 发布事实源：`tag`（Git tag，默认）/ `release`（provider 发布记录） |

### scopes（边界）

YAML 中每个键名即为 `scopes[].name`（与 registry 的 scope 名一致，如 `cli`、`provider`、`root`）。

| 字段 | 说明 |
|------|------|
| `name` | 只读；YAML 映射的键名，响应中标出 |
| `dir` | 该 scope 的目录（目录匹配用，`root` 为 `.`） |
| `language` | `rust` / `python` / `go` / `dart` / `typescript` |
| `framework` | 可选；框架名（自由文本） |
| `build_tool` | `cargo` / `uv` / `go` / `flutter` / `npm` |
| `registry` | 发布目标注册源（取值同 `platform.artifact_registry`） |
| `release` | 可选；覆盖全局 `stages.release`（`changelog` / `pre_publish` / `trigger`） |
| `test_threshold` | 可选；覆盖全局 `stages.test.threshold` |
| `ci_workflow` | 可选；该 scope 的 CI workflow 名（如 `release-cli`）；省略时按 `build-{scope}` 推导 |

覆盖语义为**浅覆盖**：scope 每个字段有值用 scope 的，没有则用全局，不做深度合并（如只覆盖 `changelog` 时 `pre_publish` / `trigger` 仍走全局）。默认值由消费方（CLI）补齐：`stages.test.threshold` 默认 `80`，`stages.release.changelog` 默认 `CHANGELOG.md`，`stages.release.trigger.status` 默认 `published`（scope 级 `release.trigger` 可覆盖），`sources.release.type` 默认 `tag`；provider 不补默认值，但会校验枚举值（`sources.release.type` / `release.trigger.status`，非法返回 502）并把未知 YAML 键收进 `warnings`。

## 更新契约

- 线上：上传替换 OSS 桶 `qtcloud-devops-provider` 的对象 `contract.yaml`（改契约 = 传对象，不发镜像版本）。
- 本地 / CI：直接编辑 `<QDEV_OPS_STORAGE_PATH>/contract.yaml`（默认 `data/contract.yaml`），下一次 `GET /contract` 立即生效。

```bash
# 更新后用 CLI 回读确认（配置 QTCLOUD_DEVOPS_API_BASE_URL 时在线读取）
qtcloud-devops contract status
```

> 契约没有单独的写接口：写契约即替换存储对象（OSS 上传 / 本地文件）；CLI 不提供写契约命令。

## 错误与校验

provider `GET /contract` 的错误：

| HTTP | code | 场景 |
|------|------|------|
| 404 | `not_found` | 契约对象不存在 |
| 502 | `contract_unavailable` | 存储读取失败、YAML 解析失败（如 `scopes` 不是映射）或枚举值非法 |

- CLI 侧：在线读取失败（含上述错误与网络错误、`GET` 重试耗尽）回退本地缓存，再失败按仓库结构自动推断；`contract status` 的「来源」行标明实际来源。
- 契约字段以 provider 的下发结构为准：未在下发结构中的 YAML 键会被收集到响应 `warnings`（点分路径，如 `stages.test.threshhold`），不会生效；出现未知键时响应附带 `warnings` 数组，如 `{"warnings":["scopes.cli.relase"]}`。
- `sources.release.type` 与 `release.trigger.status`（含 scope 级）只接受枚举值或空值，非法返回 502 `contract_unavailable`。
- 契约不校验业务一致性：scope 名是否已在 registry 登记、release 记录的版本是否存在，均由消费方各自前置校验。

## 消费方（当前落地状态）

- provider：只负责读取与下发 `GET /contract`，不消费契约内容、不调 CLI。
- CLI：配置了 `QTCLOUD_DEVOPS_API_BASE_URL` 时，`contract::load` 优先请求 provider `GET /contract`（在线）；失败回退本地缓存（`$XDG_CACHE_HOME/qtcloud-devops/contract.json`，可用 `QTCLOUD_DEVOPS_CACHE_DIR` 覆盖目录），再失败按仓库结构自动推断；未配置时直接按仓库结构自动推断（不访问网络）。`qtcloud-devops contract status` 的「来源」行展示本次使用的来源；`ci_workflow`、`test_threshold`、`release.*`、`sources.release` 等字段已按上述口径被 CLI 使用；契约模型补默认值并提供查询方法 `scopes_by_language()` / `shared_dependencies()` / `version_consistency()`；`contract status` 同步 registry `Scope.package` 与本地清单包名（`Cargo.toml` / `pyproject.toml` / `go.mod` / `pubspec.yaml` / `package.json`）。
- `Scope.package` 同步范围：契约中能从本地清单读到包名的 scope（`name` 与 registry 一致时比对；不一致 `PATCH` 更新 `package`；registry 未登记跳过）；`package` 唯一性由 provider 按 `language` 校验（同语言冲突返回 409，CLI 只告警）。
- CI：仓库 `.github/workflows` 目前尚未读取契约，触发条件仍是 tag（`cli/*`、`provider/**` 等）与路径过滤。

## 相关

- 契约接口设计：`src/provider/docs/contract.md`
- 契约数据模型与默认值：`src/cli/docs/contract/config.md`
- 阶段流程总览：[DevOps 流程](index.md)
