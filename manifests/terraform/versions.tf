terraform {
  required_version = ">= 1.5"

  required_providers {
    alicloud = {
      source  = "aliyun/alicloud"
      version = "~> 1.240"
    }
  }

  # 远程状态：OSS（本机与 CI 共用）
  #   terraform init \
  #     -backend-config="bucket=quanttide-terraform-state" \
  #     -backend-config="key=qtcloud-devops/terraform.tfstate" \
  #     -backend-config="region=cn-hangzhou"
  backend "oss" {}
}
