# qtcloud-devops 基础设施（Terraform）

管理量潮 DevOps 的云上资源：

| 端位 | 资源 | 入口 | 发布触发 |
|------|------|------|----------|
| lite（八阶段规则，只读） | OSS 桶 `qtcloud-devops-lite` + CDN | `lite.devops.cloud.quanttide.com` | `lite/**` tag |
| studio（可视化客户端） | OSS 桶 `qtcloud-devops-studio` + CDN | `studio.devops.cloud.quanttide.com` | `studio/**` tag |
| site（产品站） | 模块 `aliyun-static-site`（OSS + CDN） | `devops.cloud.quanttide.com` | `site/**` tag |
| provider（服务端） | FC 3.0 函数 `qtcloud-devops-provider`（`custom.debian12` + 内联 ZIP 代码包，无容器、无代码桶） | HTTP 触发器（`terraform output provider_http_url`） | `provider/**` tag |

## provider（二进制直上 FC）

不走容器镜像（无 ACR / Dockerfile / custom-container），流程见
`.github/workflows/deploy-provider.yml`：

```text
provider/** tag
  → go vet + go test
  → GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bootstrap ./cmd/server
  → zopfli 打 ZIP（workflow artifact）
  → base64 写入 tfvars，terraform apply -target=alicloud_fcv3_function.provider -target=alicloud_fcv3_trigger.http
  → 回读 HTTP 触发器 /healthz
```

- 代码包走 FC 内联上传（`code { zip_file = var.code_zip_base64 }`），由 FC 自己持有代码，**不落 OSS**；
  打包用 zopfli 生成标准 deflate ZIP（`src/provider/scripts/package.py`）：当前 ZIP 约 3.09 MB
  （base64 约 4.11 MB），低于 terraform provider gRPC 单条消息 4 MiB 上限（`zip -9` 的 base64
  约 4.27 MB 会触发 `received message larger than max`）。
- 代价：tfstate 里保留最近一次部署的 base64（`code_zip_base64` 为 sensitive，plan 输出脱敏）；
  内联方式只适合小包，包涨到超过 4 MiB（base64 上限）时需改回 OSS / ACR 方案。
- FC 侧 `custom_runtime_config` 启动 `./bootstrap`、监听 9000、健康检查 `/healthz`；
  环境变量：`QDEV_OPS_ADDR=:9000`、`QDEV_OPS_STORAGE_DRIVER=oss`、
  `QDEV_OPS_STORAGE_PATH=qtcloud-devops-provider` 及 `QTCLOUD_OSS_*`（凭证由 secrets 经 `TF_VAR_*` 注入，
  会明文落入 tfstate）。
- provider 桶 `qtcloud-devops-provider` 只存运行时数据（契约 / 发布记录 / 注册表），不放代码包。
- 远程状态与其它资源共用 `qtcloud-devops/terraform.tfstate`；CI apply 只带 provider 的 `-target`。

## 远程状态

```bash
terraform init \
  -backend-config="bucket=quanttide-terraform-state" \
  -backend-config="key=qtcloud-devops/terraform.tfstate" \
  -backend-config="region=cn-hangzhou"
```

## 证书

`lite.devops.cloud.quanttide.com` 是四层子域，`*.cloud.quanttide.com` 泛域名不覆盖，用 acme.sh DNS-01 单域名证书；续期绑定脚本 `~/.acme.sh/deploy-cdn-cert-devops-cloud-lite.sh`（续期后自动重绑 CDN）。

## 本地执行

```bash
export ALICLOUD_ACCESS_KEY=... ALICLOUD_SECRET_KEY=...
terraform init -backend-config=... # 见上
terraform apply
```

## 首次上线

2026-12-09 首版 alpha（`lite/v0.1.0-alpha.1`）：桶 / CDN / DNS 先 apply，acme.sh 签发单域名证书并绑到 CDN，再单独 apply `https_force` 与前端路由改写（`lite_route_rewrite`）。
