output "provider_http_url" {
  description = "provider 的 FC HTTP 触发器公网地址（直连入口；对外统一走 API 网关 https://api.quanttide.com/qtcloud-devops）"
  value       = try(alicloud_fcv3_trigger.http.http_trigger[0].url_internet, "")
}

output "provider_function_name" {
  description = "provider 的 FC 函数名"
  value       = alicloud_fcv3_function.provider.function_name
}

# ============================================================
# API 网关输出（系统级网关组 qtcloud 的 /qtcloud-devops 前缀）
# 路由由 scripts/api-gateway/deploy.sh 幂等登记与发布，不进 terraform state；
# 这里只留域名与路由清单作审计记录。
# ============================================================
output "apigateway_domain" {
  description = "系统级 API 网关基址（/qtcloud-devops/* 转发到 provider 根路径）"
  value       = "https://api.quanttide.com/qtcloud-devops"
}

output "apigateway_apis" {
  description = "API 网关已登记的 /qtcloud-devops 路由清单（审计记录；网关配置在 state 之外）"
  value = [
    "GET /qtcloud-devops/healthz",
    "GET /qtcloud-devops/contract",
    "GET /qtcloud-devops/repos",
    "POST /qtcloud-devops/repos",
    "GET /qtcloud-devops/repos/{repo}",
    "PATCH /qtcloud-devops/repos/{repo}",
    "DELETE /qtcloud-devops/repos/{repo}",
    "GET /qtcloud-devops/repos/{repo}/scopes",
    "POST /qtcloud-devops/repos/{repo}/scopes",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}",
    "PATCH /qtcloud-devops/repos/{repo}/scopes/{scope}",
    "DELETE /qtcloud-devops/repos/{repo}/scopes/{scope}",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/versions",
    "POST /qtcloud-devops/repos/{repo}/scopes/{scope}/versions",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}",
    "DELETE /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/plans",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan",
    "POST /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan",
    "DELETE /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan",
    "POST /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan/items",
    "PATCH /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}",
    "DELETE /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}",
    "POST /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan/clean",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/roadmap",
    "PUT /qtcloud-devops/repos/{repo}/scopes/{scope}/roadmap",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/todo",
    "PUT /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/todo",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/revisions",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/revision",
    "PUT /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/revision",
    "DELETE /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/revision",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/artifacts",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/artifact",
    "PUT /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/artifact",
    "DELETE /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/artifact",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/use-cases",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/use-cases/catalog",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/use-case",
    "PUT /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/use-case",
    "DELETE /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/use-case",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/deployments",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/deployment",
    "PUT /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/deployment",
    "DELETE /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/deployment",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/dependencies",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/dependencies",
    "PUT /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/dependencies",
    "DELETE /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/dependencies",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/dependents",
    "GET /qtcloud-devops/releases",
    "POST /qtcloud-devops/releases",
    "GET /qtcloud-devops/releases/{id}",
    "POST /qtcloud-devops/releases/{id}/publish",
    "POST /qtcloud-devops/releases/{id}/yank",
    "GET /qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/ledger",
    "GET /qtcloud-devops/repos/{repo}/scopes/drift",
    "GET /qtcloud-devops/audits",
    "POST /qtcloud-devops/audits",
    "GET /qtcloud-devops/release-audits",
    "GET /qtcloud-devops/scopes",
    "GET /qtcloud-devops/deployments",
    "GET /qtcloud-devops/routes",
  ]
}
