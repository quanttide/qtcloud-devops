# qtcloud-devops 基础设施（Terraform）

管理量潮 DevOps 轻端的云上资源：

| 端位 | OSS 桶 | CDN 域名 | 发布触发 |
|------|--------|----------|----------|
| lite（八阶段规则，只读） | `qtcloud-devops-lite` | `lite.devops.cloud.quanttide.com` | `lite/*` tag |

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

2026-12-09 首版 alpha：桶 / CDN / 证书 / DNS 由本清单一次 apply 建好，`https_force` 在证书绑定后单独打开。
