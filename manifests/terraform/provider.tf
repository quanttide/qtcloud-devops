# ============================================================
# provider（qtcloud-devops 服务端）—— 阿里云 FC 3.0 二进制代码包
#
# 惯例里先做容器镜像（ACR + custom-container），小服务不值当维护镜像仓库与构建链，
# 这里直接上二进制：Go 静态编译为 bootstrap → 打 ZIP → 上传 OSS → FC custom runtime
# （custom.debian12，监听 9000，健康检查 /healthz）拉代码包运行。
#
# 部署链路（.github/workflows/deploy-provider.yml）：
#   provider/** tag → go vet + test + 交叉编译 bootstrap → 上传 ZIP 到 OSS
#   → terraform apply（本文件）→ 回读 /healthz
#
# 统一方案：代码包与运行时数据共用同一个私有桶 qtcloud-devops-provider，不另开代码桶。
# 数据全在对象存储（QDEV_OPS_STORAGE_DRIVER=oss）：契约、发布记录、注册表不进二进制；
# 换代码只换代码包，改数据不发版。
#
# 参考 qtfounder / qtcloud-asset 的 provider 模式（custom.debian12 + ZIP）。
# ============================================================

resource "alicloud_fcv3_function" "provider" {
  function_name        = "qtcloud-devops-provider"
  description          = "qtcloud-devops 服务端（发布记录 / 注册表 / 契约下发）"
  runtime              = "custom.debian12"
  handler              = "not-used"
  cpu                  = 0.5
  memory_size          = var.fc_memory
  disk_size            = 512
  timeout              = var.fc_timeout
  instance_concurrency = 10
  internet_access      = true

  code {
    oss_bucket_name = var.provider_bucket_name
    oss_object_name = var.code_object
  }

  custom_runtime_config {
    command = ["./bootstrap"]
    port    = 9000

    # 健康检查探 /healthz；不显式声明会漂移回默认的 /health
    health_check_config {
      http_get_url          = "/healthz"
      initial_delay_seconds = 1
      period_seconds        = 10
      timeout_seconds       = 3
      success_threshold     = 1
      failure_threshold     = 3
    }
  }

  environment_variables = {
    QDEV_OPS_ADDR                 = ":9000"
    QDEV_OPS_STORAGE_DRIVER       = "oss"
    QDEV_OPS_STORAGE_PATH         = var.provider_bucket_name
    QTCLOUD_OSS_ENDPOINT          = var.oss_endpoint
    QTCLOUD_OSS_ACCESS_KEY_ID     = var.oss_access_key_id
    QTCLOUD_OSS_ACCESS_KEY_SECRET = var.oss_access_key_secret
  }

  tags = {
    App = "qtcloud-devops-provider"
    Env = "production"
  }
}

# HTTP 触发器：公开访问（authType=anonymous），对齐 toolkit aliyun-fc-service 的直连通道。
resource "alicloud_fcv3_trigger" "http" {
  function_name = alicloud_fcv3_function.provider.function_name
  trigger_name  = "http"
  trigger_type  = "http"
  qualifier     = "LATEST"
  trigger_config = jsonencode({
    authType           = "anonymous"
    disableURLInternet = false
    methods            = ["GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"]
  })
}
