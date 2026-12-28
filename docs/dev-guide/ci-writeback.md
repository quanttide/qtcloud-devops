# CI 回写 provider（deploy-provider）

面向 provider 维护者：发版部署完成后由 CI 把本次发布的事实回写 provider，不再手工从 CI 日志抄 ACR digest 再逐条 curl。

## 1. 在发布链路中的位置

`.github/workflows/deploy-provider.yml`（`provider/**` tag 触发）：

```
quality-gate（go vet / go test）
→ version-gate（tag / version.go / CHANGELOG 三处对齐）
→ build-image（构建推 ACR；步骤 id=build，job 输出 digest）
→ deploy（Terraform apply → Verify healthz（记录 PROVIDER_URL）→ Provider Writeback）
```

回写步骤在 `/healthz` 验证之后执行；镜像 digest 来自 `docker/build-push-action` 的 `steps.build.outputs.digest`，
镜像全名来自上一步写入 `GITHUB_ENV` 的 `TF_VAR_image`（`<registry>/quanttide/qtcloud-devops-provider:<版本>-<短 commit>`）。

## 2. 回写脚本

`scripts/ci/provider-writeback.sh`（在仓库根目录执行）：

| 环境变量 | 必填 | 说明 |
|----------|------|------|
| `PROVIDER_URL` | 是 | provider 直连地址（workflow 取 `terraform output -raw provider_http_url`） |
| `ACCESS_TOKEN` | 是 | qtcloud-auth 令牌（写鉴权 Bearer） |
| `VERSION` | 是 | 不带 scope 前缀的版本号，如 `v0.1.0-beta.5` |
| `IMAGE` | artifact 用 | 镜像全名（ACR 不可变 tag） |
| `DIGEST` | artifact 用 | 镜像 digest（`sha256:...`） |
| `RUN_URL` | 否 | CI 运行地址；用于 use-case 缺省 `evidence` |
| `REPO` / `SCOPE` | 否 | 默认 `qtcloud-devops` / `provider` |
| `ARTIFACT_NAME` / `ARTIFACT_KIND` | 否 | 默认 `qtcloud-devops-provider` / `container-image` |
| `CHANGELOG_FILE` | 否 | 默认 `src/provider/CHANGELOG.md` |
| `USE_CASE_FILE` | 否 | 默认 `src/provider/use-cases.json` |
| `IDEMPOTENCY_SCOPE` | 否 | 幂等键隔离段（默认 `local`；CI 传 `<run_id>-<run_attempt>`） |
| `DRY_RUN=1` | 否 | 只打印请求，不发网络 |

写入顺序与口径：

1. **artifact** `PUT .../repos/qtcloud-devops/scopes/provider/versions/{version}/artifact`：
   `{artifacts: [{name, kind, digest, location}], reported_by: "ci"}`；非 2xx 直接失败（退出 1）。
2. **revision** `PUT .../revision`：`notes` 取 `src/provider/CHANGELOG.md` 中 `## [<版本，不带 v>]` 段落正文（去掉标题行）；
   找不到该段时打 `::warning::` 跳过。非 2xx 失败。
3. **use-case** `PUT .../use-case`：读 `src/provider/use-cases.json`（能力快照，等价于 PUT 请求体）；
   条目缺 `evidence` 且提供 `RUN_URL` 时补为 CI 运行地址；`reported_by` 置 `ci`。文件缺失 / 非法时打 warning 跳过。非 2xx 失败。
4. **release**：
   - `GET /releases?repo=...&scope=provider` 找 `provider/<version>` 记录；
   - 不存在则 `POST /releases` 建 `staged`（`notes` 同上，`reported_by=ci`）；
   - 已是 `published` → 跳过；`yanked` → warning；`staged` → `POST /releases/{id}/publish`；
   - publish 返回 409（账本四件套不全）或其它非 200 → 打 `::warning::`，**不阻断**已完成部署的工作流；
     补齐账本后重新调用 `POST /releases/{id}/publish` 即可。

幂等：`POST /releases` 与 `POST /releases/{id}/publish` 带
`Idempotency-Key: provider-writeback:<version>:<IDEMPOTENCY_SCOPE>:<op>`（见 [写端点幂等设计](../../src/provider/docs/idempotency.md)）；
`PUT` 本身是幂等 upsert，不带幂等键（避免仓库文件变更后同键重放旧响应）。

## 3. 鉴权与缺口

- 写端点鉴权（生产 `QDEV_OPS_AUTH_ENABLED=true`）要求 Bearer 令牌：workflow 用 secret `QTCLOUD_DEVOPS_TOKEN`
  （qtcloud-auth 令牌，org 或 repo 级）。**缺失时该步骤跳过并打 `::warning::`**（`deploy` 本身不受影响），
  补齐 secret 后下一次 provider 发版自动开始回写。
- 过渡期脚本直连 provider API（不是产品入口）：待 CLI v0.12.0-beta.4 的 `build` / `test` 上报与
  v0.12.0-beta.5 的 `release publish` 写 provider 账本落地后，回写脚本可改为调用 CLI（缺口已记在 cli plan）。

## 4. 能力快照文件

`src/provider/use-cases.json` 是 provider scope 的能力清单快照（跨版本稳定 `key` 点分命名空间），
每次发版由 CI 随 deploy 一起上报，形成 `GET .../use-cases/catalog` 的最新状态与证据：

- 格式即 `PUT .../use-case` 的请求体：`{cases: [{key, title, group, status, criteria: {given?, when?, then}, evidence?}]}`；
- 新增 / 修改能力：改这个文件并随当次版本提交；`key` 不轻易改名（改名会被 catalog 当作新能力）；
- 同 `key` 跨版本 `title` / `group` / `criteria` 不一致会在 catalog 的 `warnings` 中提示——改描述时同步理解这是预期变更或修正。

## 5. 本地试跑

```bash
# 只看请求（不写线上）
DRY_RUN=1 PROVIDER_URL=https://example.invalid ACCESS_TOKEN=dummy VERSION=v0.1.0-beta.5 \
IMAGE=registry.example/q/qtcloud-devops-provider:v0.1.0-beta.5-abc1234 DIGEST=sha256:deadbeef \
RUN_URL=https://github.com/quanttide/qtcloud-devops/actions/runs/1 \
bash scripts/ci/provider-writeback.sh

# 指向本地 provider（file 存储、鉴权关闭）验证端到端
cd src/provider && QDEV_OPS_ADDR=127.0.0.1:18080 QDEV_OPS_STORAGE_PATH=/tmp/qdev-data go run ./cmd/server
# 另开终端：登记 repo / scope / version 与空 plan 后
PROVIDER_URL=http://127.0.0.1:18080 ACCESS_TOKEN=dummy VERSION=v0.1.0-beta.5 \
IMAGE=... DIGEST=sha256:deadbeef bash scripts/ci/provider-writeback.sh
```
