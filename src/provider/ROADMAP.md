# ROADMAP

## [0.1.0] — 进行中

### Added

- [x] 仓库 / scope / 版本注册表接口：`/repos`、`/repos/{repo}/scopes`、`/repos/{repo}/scopes/{scope}/versions`（storage 集合 `repos` / `scopes` / `versions`）
- [ ] 新增 `GET /scopes`：scope/组件状态云视图，不调用 CLI，数据来自 git 托管 API 或 CI/agent 上报（替代已移除的 `/scan`）
- [ ] 新增 `GET /release-audits`：发布合规审计云视图，读 git 托管 API（tags / commits / CHANGELOG / GitHub Release）或 CI 上报
- [ ] 新增 `POST /audits` + `GET /audits`：code/test/build 审计报告上报与聚合（provider 只存储与聚合，不重算、不调 CLI）
- [ ] 新增 `GET /plans`：ROADMAP 进度云视图，读 git 托管 API 或 CI 上报
- [ ] 新增 `GET /deployments`：deploy 就绪度/漂移云视图（GitHub workflow + OSS/CDN）
- [ ] release 记录闭环：对齐 CLI/CI 上报（tag / commit / 发布者），`GET /releases` 成为发布记录正本

### Changed

- [ ] 增加 git 托管 API 只读客户端（tags / commits / contents / releases），作为云视图数据源

### Removed

- [x] 移除 `internal/scan` 与 `GET /scan`（provider 不再调用 CLI；studio Web 扫描端同步下线，待 `GET /scopes` 恢复）
