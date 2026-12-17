module "site" {
  source  = "git::https://github.com/quanttide/quanttide-terraform-toolkit.git//modules/aliyun-static-site?ref=aliyun-static-site/v0.3.0"
  name    = "site"
  domain  = "devops.cloud.quanttide.com"
  bucket  = "qtcloud-devops-site"
  project = "qtcloud-devops"
}
