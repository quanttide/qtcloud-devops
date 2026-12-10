# CHANGELOG

## [0.1.0-alpha.1] - 2026-12-10

### Added

- 产品站首版：定位与安装（唯一主行动）、status / publish / audit 三视角、build → test → release → deploy 流水线四段与十命令组
- 部署链路：`site/**` tag → Actions（terraform apply -target=module.site → vite build → OSS 上传（缓存分离）→ CDN 刷新），IaC 薄声明引用 quanttide-platform 共享模块 static-site
