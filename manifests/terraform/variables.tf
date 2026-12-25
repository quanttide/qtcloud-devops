variable "region" {
  description = "阿里云地域"
  type        = string
  default     = "cn-hangzhou"
}

variable "lite_bucket_name" {
  description = "lite 部署的 OSS 桶名（与 deploy-lite.yml 保持一致）"
  type        = string
  default     = "qtcloud-devops-lite"
}

variable "lite_cdn_domain" {
  description = "lite CDN 加速域名"
  type        = string
  default     = "lite.devops.cloud.quanttide.com"
}

# ---- provider（FC 二进制代码包）----

variable "provider_bucket_name" {
  description = "provider 的私有 OSS 桶：只存运行时数据（契约 / 发布记录 / 注册表），不放代码包；命名规范 <应用>-provider"
  type        = string
  default     = "qtcloud-devops-provider"
}

variable "code_zip_base64" {
  description = "FC 代码包 ZIP 的 Base64（provider.tf 的 code.zip_file）。CI 用 base64 -w0 生成并写入 tfvars；代码包不落 OSS，由 FC 自己持有；每次发布变化即触发函数代码更新"
  type        = string
  sensitive   = true
  default     = ""
}

variable "oss_endpoint" {
  description = "阿里云 OSS Endpoint（QTCLOUD_OSS_ENDPOINT）"
  type        = string
  default     = "oss-cn-hangzhou.aliyuncs.com"
}

variable "oss_access_key_id" {
  description = "provider 运行时访问 OSS 的 AccessKey ID（会明文落入 tfstate）"
  type        = string
  sensitive   = true
  default     = ""
}

variable "oss_access_key_secret" {
  description = "provider 运行时访问 OSS 的 AccessKey Secret（会明文落入 tfstate）"
  type        = string
  sensitive   = true
  default     = ""
}

variable "fc_memory" {
  description = "FC 函数内存（MB）"
  type        = number
  default     = 512
}

variable "fc_timeout" {
  description = "FC 函数超时（秒）"
  type        = number
  default     = 60
}
