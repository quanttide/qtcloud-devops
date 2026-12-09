# CHANGELOG

## [0.1.0-alpha.1]

### Added

- 工程初始化：React 19 + TypeScript + Vite + ESLint + Vitest，遵循 gallery 的 `code/init/lite.md` 惯例
- 微信式外壳：顶部 AppBar + 底部三页签（流程 / 真题 / 本仓），未知路由回流程页
- 八阶段规则流程图：规划→编码→构建→测试→发布→部署→运维→监控一路往下，一步一句规则（如「规划 = 把群里的反馈收成本版清单：改什么、不改什么」），点一步进 `/stages/<key>` 看规则条目、留下什么、怎么算做完、一句例证
- 真题版本线：qtgame-onet 六版（v0.1.0 → v0.2.3），每版写清谁推的、动了什么、发到哪，作规划规则的例证
- 契约测试 17 条：八阶段同名同序、每步规则条目不少于 3 条、一句话规则里不出现仓名、版本线倒序、页签高亮、点节点进详情、未知路由与未知阶段回退
- 发布流水线 `deploy-lite.yml`（`lite/**` tag → 构建 → 上传桶 → 刷 CDN）与 `lite-ci.yml`（`src/lite/**` 变更跑 lint / test / build）
