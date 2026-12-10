module "site" {
  source  = "git::https://github.com/quanttide/quanttide-platform.git//manifests/terraform/modules/static-site"
  name    = "site"
  domain  = "site.devops.cloud.quanttide.com"
  bucket  = "qtcloud-devops-site"
  project = "qtcloud-devops"
}
