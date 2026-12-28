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

# ---- provider（FC custom-container）----

variable "provider_bucket_name" {
  description = "provider 的私有 OSS 桶：只存运行时数据（契约 / 发布记录 / 注册表），不放代码包；命名规范 <应用>-provider"
  type        = string
  default     = "qtcloud-devops-provider"
}

variable "image" {
  description = "provider 的 FC 容器镜像（ACR 地址）。由 deploy-provider.yml 注入"
  type        = string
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

# ---- LLM（DeepSeek）：ROADMAP/TODO Markdown 导出/导入 ----

variable "llm_api_key" {
  description = "DeepSeek API Key（provider LLM_API_KEY；未配置时 ROADMAP/TODO Markdown 端点返回 503）"
  type        = string
  sensitive   = true
  default     = ""
}

variable "llm_base_url" {
  description = "DeepSeek API 基址（provider LLM_BASE_URL；空时回落 https://api.deepseek.com）"
  type        = string
  default     = ""
}

variable "llm_model" {
  description = "DeepSeek 模型（provider LLM_MODEL；空时回落 deepseek-v4-flash）"
  type        = string
  default     = ""
}
