# ROADMAP

## [0.1.0] — 进行中

### Added

- [x] 仓库 / scope / 版本注册表接口：`/repos`、`/repos/{repo}/scopes`、`/repos/{repo}/scopes/{scope}/versions`（storage 集合 `repos` / `scopes` / `versions`）
- [x] 版本规划（plan）接口：`/repos/{repo}/scopes/{scope}/plans`、`/repos/{repo}/scopes/{scope}/versions/{version}/plan`（创建/读取/删除、条目增改删、`clean`；storage 集合 `plans`，版本须先存在于 registry）
- [x] 代码修订（revision）接口：`/repos/{repo}/scopes/{scope}/revisions`、`/repos/{repo}/scopes/{scope}/versions/{version}/revision`（`GET / PUT / DELETE` 版本登记；storage 集合 `revisions`，版本须先存在于 registry；不登记 commit）
- [ ] 构建制品（artifact）接口：`/repos/{repo}/scopes/{scope}/artifacts`、`/repos/{repo}/scopes/{scope}/versions/{version}/artifact`（`GET / PUT / DELETE` 版本登记；storage 集合 `artifacts`，版本须先存在于 registry；只存元数据，不存二进制）
- [ ] 测试用例（test case）接口：`/repos/{repo}/scopes/{scope}/test-cases`、`/repos/{repo}/scopes/{scope}/versions/{version}/test-case`（`GET / PUT / DELETE` 版本登记；storage 集合 `test_cases`，版本须先存在于 registry；汇总只读）
- [ ] 新增 `GET /scopes`：scope 状态云视图，不调用 CLI，数据来自 CLI / CI / agent 上报（替代已移除的 `/scan`）
- [ ] 新增 `GET /release-audits`：发布合规审计云视图，数据来自 CI / agent 上报
- [ ] 新增 `POST /audits` + `GET /audits`：code/test/build 审计报告上报与聚合（provider 只存储与聚合，不重算、不调 CLI）
- [ ] 新增 `GET /plans`：ROADMAP 进度云视图，数据来自 CLI / CI 上报
- [ ] 新增 `GET /deployments`：deploy 就绪度/漂移云视图，数据来自 CI / agent 上报
- [ ] release 记录闭环：对齐 CLI/CI 上报（版本 / 说明 / 发布者），`GET /releases` 成为发布记录正本

### Changed

- [x] provider 与 Git / GitHub 解绑：不登记 commit / branch / ref，云视图数据一律来自 CLI / CI / agent 上报
- [x] 术语统一使用 scope，不使用 component（仓库存量命名逐步移除）

### Removed

- [x] 移除 `internal/scan` 与 `GET /scan`（provider 不再调用 CLI；studio Web 扫描端同步下线，待 `GET /scopes` 恢复）
