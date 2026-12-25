# CHANGELOG

## [Unreleased]

### Removed

- Web 端经 provider `GET /scan` 的扫描接入移除（provider 已删除该端点），Web 扫描暂不可用，待 provider 云端状态 API

## [0.1.0-alpha.1] - 2026-12-10

### Added

- 首次上线：量潮 DevOps 云客户端（Flutter Web）发布到 studio.devops.cloud.quanttide.com
- 扫描页：经 provider 的 `GET /api/scan` 调用 `qtcloud-devops code status`，展示子模块状态列表与摘要；CLI 不可用时保留占位并显示错误
- 部署链路：`studio/*` tag → GitHub Actions（flutter build web → OSS 桶 qtcloud-devops-studio → CDN 刷新）
