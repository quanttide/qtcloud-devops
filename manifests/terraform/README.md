# qtcloud-devops 基础设施（Terraform）

管理量潮 DevOps 的云上资源：

| 端位 | 资源 | 入口 | 发布触发 |
|------|------|------|----------|
| lite（八阶段规则，只读） | OSS 桶 `qtcloud-devops-lite` + CDN | `lite.devops.cloud.quanttide.com` | `lite/**` tag |
| studio（可视化客户端） | OSS 桶 `qtcloud-devops-studio` + CDN | `studio.devops.cloud.quanttide.com` | `studio/**` tag |
| site（产品站） | 模块 `aliyun-static-site`（OSS + CDN） | `devops.cloud.quanttide.com` | `site/**` tag |
| provider（服务端） | FC 3.0 函数 `qtcloud-devops-provider`（`custom-container` + ACR 镜像） | API 网关 `https://api.quanttide.com/qtcloud-devops`（直连 HTTP 触发器 `terraform output provider_http_url`） | `provider/**` tag |

## provider（FC 容器）

按其它 app 的惯例走 ACR 镜像 + FC custom-container，流程见
`.github/workflows/deploy-provider.yml`：

```text
provider/** tag
  → go vet + go test + tag/version/CHANGELOG 对齐
  → docker build 推送 ACR（<版本>-<短 commit> 不可变 tag）
  → terraform apply -target=alicloud_fcv3_function.provider -target=alicloud_fcv3_trigger.http
  → 回读 HTTP 触发器 /healthz
```

- 前置：ACR 个人版仓库 `quanttide/qtcloud-devops-provider` 由主账号在控制台创建（PUBLIC，FC 免凭证直拉）；流水线只推镜像不建仓。
- FC 侧 `custom_container_config` 指向 ACR 镜像并监听 8080；
  环境变量：`QDEV_OPS_ADDR=:8080`、`QDEV_OPS_STORAGE_DRIVER=oss`、
  `QDEV_OPS_STORAGE_PATH=qtcloud-devops-provider` 及 `QTCLOUD_OSS_*`（凭证由 secrets 经 `TF_VAR_*` 注入，
  会明文落入 tfstate）。
- provider 桶 `qtcloud-devops-provider` 只存运行时数据（契约 / 发布记录 / 注册表），代码走 ACR 不进数据桶。
- 远程状态与其它资源共用 `qtcloud-devops/terraform.tfstate`；CI apply 只带 provider 的 `-target`。

## API 网关

provider 对外统一走系统级 API 网关 `https://api.quanttide.com/qtcloud-devops`
（网关组 `qtcloud` 的 `/qtcloud-devops/*` 前缀转发到 provider 根路径；路由按「方法 + 路径」逐条登记，
网关默认丢弃未声明的 Header 与 query）。登记与发布由本仓 `scripts/api-gateway/deploy.sh` 幂等完成：

```bash
export ALIYUN_ACCESS_KEY_ID=... ALIYUN_ACCESS_KEY_SECRET=...
bash scripts/api-gateway/deploy.sh
# 可选：QTCLOUD_DEVOPS_FC=<当前 FC HTTP 触发器地址>（默认同 terraform output provider_http_url）
```

- 路由清单单一来源是 provider 的 `GET /routes`：脚本运行时读取该目录生成每条网关 API
  （ApiName / 方法 / 网关路径 / 后端路径 / 查询参数，含 `Authorization` 头与
  `repo` / `scope` / `status` / `lifecycle` / `version` / `kind` 透传），不再在脚本里手工列路由；脚本建缺失 / 全量改漂移 / 发布到 `RELEASE`。
- 网关配置不在 terraform state 里，`terraform apply` 不会带上路由；`outputs.tf` 的
  `apigateway_domain` / `apigateway_apis` 留审计记录，其中 `apigateway_apis` 由
  `cd src/provider && go test ./internal/handler -run TestRouteCatalogMatchesTerraformOutputs` 校验。
- 新增路由：在服务 `Routes()` 加一项 → 更新 `outputs.tf` → 测试通过 → 部署 provider → 重跑本脚本。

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
