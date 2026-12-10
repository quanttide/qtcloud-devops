# ============================================================
# studio（量潮 DevOps 云客户端，studio.devops.cloud.quanttide.com）
#
# 部署链路（.github/workflows/deploy-studio.yml）：
#   studio/* tag → Actions（flutter build web + ossutil cp）→ 本桶（静态网站托管）→ CDN
#
# 说明（对齐 lite.tf）：
#   - 桶关闭 BlockPublicAccess 后设 public-read，CDN 直接回源 OSS 静态网站端点。
#   - 静态托管 error_document 指向 index.html：Flutter Web 单页，深链直开也落回单页。
#   - 证书：studio.devops.cloud.quanttide.com 是四层子域，*.cloud.quanttide.com 泛域名不覆盖，
#     须 acme.sh 单域名证书；续期绑定脚本 ~/.acme.sh/deploy-cdn-cert-devops-cloud-studio.sh。
#   - 前置：quanttide.com 已完成 ICP 备案。
# ============================================================

resource "alicloud_oss_bucket" "studio" {
  bucket = "qtcloud-devops-studio"
  acl    = "public-read"

  website {
    index_document = "index.html"
    error_document = "index.html"
  }

  tags = {
    App = "qtcloud-devops-studio"
    Env = "production"
  }
}

# 新桶默认开桶级 BlockPublicAccess，会让 public-read 失效（403）
resource "alicloud_oss_bucket_public_access_block" "studio" {
  bucket              = alicloud_oss_bucket.studio.bucket
  block_public_access = false
}

resource "alicloud_cdn_domain_new" "studio" {
  domain_name = "studio.devops.cloud.quanttide.com"
  cdn_type    = "web"
  scope       = "global"

  sources {
    type     = "oss"
    content  = format("%s.%s", alicloud_oss_bucket.studio.bucket, alicloud_oss_bucket.studio.extranet_endpoint)
    port     = 80
    priority = 20
  }
}

# 强制 HTTPS：证书绑定到 CDN 后再打开（首次部署不带，绑证书后单独 apply）
resource "alicloud_cdn_domain_config" "studio_https_force" {
  domain_name   = alicloud_cdn_domain_new.studio.domain_name
  function_name = "https_force"
  function_args {
    arg_name  = "enable"
    arg_value = "on"
  }
}

# ── DNS：CNAME 接入 ─────────────────────────────────────────

resource "alicloud_alidns_record" "studio" {
  domain_name = "quanttide.com"
  rr          = "studio.devops.cloud"
  type        = "CNAME"
  value       = alicloud_cdn_domain_new.studio.cname
  ttl         = 600
}
