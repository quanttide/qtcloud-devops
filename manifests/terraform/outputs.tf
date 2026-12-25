output "provider_http_url" {
  description = "provider 的 FC HTTP 触发器公网地址（系统级 API 网关接入前的直连入口）"
  value       = try(alicloud_fcv3_trigger.http.http_trigger[0].url_internet, "")
}

output "provider_function_name" {
  description = "provider 的 FC 函数名"
  value       = alicloud_fcv3_function.provider.function_name
}
