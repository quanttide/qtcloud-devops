# ============================================================
# lite（量潮 DevOps 轻端，lite.devops.cloud.quanttide.com）
#
# 部署链路（.github/workflows/deploy-lite.yml）：
#   lite/* tag → Actions（npm test + vite build + ossutil cp）→ 本桶（静态网站托管）→ CDN
#
# 说明（对齐 qtcloud-code / qtcloud-execute 的 lite.tf）：
#   - 桶关闭 BlockPublicAccess 后设 public-read，CDN 直接回源 OSS 静态网站端点。
#   - 静态托管 error_document 指向 index.html：/stages/<key> 这类深链直开也能落到单页。
#   - 证书：lite.devops.cloud.quanttide.com 是四层子域，*.cloud.quanttide.com 泛域名不覆盖，
#     须 acme.sh 单域名证书；续期绑定脚本 ~/.acme.sh/deploy-cdn-cert-devops-cloud-lite.sh。
#   - 前置：quanttide.com 已完成 ICP 备案。
# ============================================================

resource "alicloud_oss_bucket" "lite" {
  bucket = var.lite_bucket_name
  acl    = "public-read"

  website {
    index_document = "index.html"
    error_document = "index.html"
  }

  tags = {
    App = "qtcloud-devops-lite"
    Env = "production"
  }
}

# 新桶默认开桶级 BlockPublicAccess，会让 public-read 失效（403）
resource "alicloud_oss_bucket_public_access_block" "lite" {
  bucket              = alicloud_oss_bucket.lite.bucket
  block_public_access = false
}

resource "alicloud_cdn_domain_new" "lite" {
  domain_name = var.lite_cdn_domain
  cdn_type    = "web"
  scope       = "global"

  sources {
    type     = "oss"
    content  = format("%s.%s", alicloud_oss_bucket.lite.bucket, alicloud_oss_bucket.lite.extranet_endpoint)
    port     = 80
    priority = 20
  }
}

# 前端路由改写：/stages/<key>、/cases、/repo 这类路由在桶里没有对应文件，
# 静态托管的 error_document 能返回 index.html 但状态码是 404；改写到 /index.html 后回到 200。
# 只列本应用实际的路由前缀，别用宽泛正则，避免把 assets 也改写掉。
resource "alicloud_cdn_domain_config" "lite_route_rewrite" {
  domain_name   = alicloud_cdn_domain_new.lite.domain_name
  function_name = "back_to_origin_url_rewrite"
  function_args {
    arg_name  = "source_url"
    arg_value = "^/(stages|cases|repo)(/.*)?$"
  }
  function_args {
    arg_name  = "target_url"
    arg_value = "/index.html"
  }
  function_args {
    arg_name  = "flag"
    arg_value = "break"
  }
}

# 强制 HTTPS：证书绑定到 CDN 后再打开（首次部署不带，绑证书后单独 apply）
resource "alicloud_cdn_domain_config" "lite_https_force" {
  domain_name   = alicloud_cdn_domain_new.lite.domain_name
  function_name = "https_force"
  function_args {
    arg_name  = "enable"
    arg_value = "on"
  }
}

# ── DNS：CNAME 接入 ─────────────────────────────────────────

resource "alicloud_alidns_record" "lite" {
  domain_name = "quanttide.com"
  rr          = "lite.devops.cloud"
  type        = "CNAME"
  value       = alicloud_cdn_domain_new.lite.cname
  ttl         = 600
}
