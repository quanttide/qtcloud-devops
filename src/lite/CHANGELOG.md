# CHANGELOG

## [0.1.0-alpha.1]

### Added

- 工程初始化：React 19 + TypeScript + Vite + ESLint + Vitest，遵循 gallery 的 `code/init/lite.md` 惯例
- 微信式外壳：顶部 AppBar + 底部三页签（流程 / 真题 / 本仓），未知路由回流程页
- 八阶段规则流程图：规划→编码→构建→测试→发布→部署→运维→监控一路往下，一步一句规则（如「规划 = 把群里的反馈收成本版清单：改什么、不改什么」），末端⑧→① 回流到规划
- 规则摆成形状而不是写成劝诫句：规划摆版本段的段落结构、编码摆「谁能进运行时」三列表、构建摆两条搬运链加 zip 结构片段、测试摆红线表与实测表、发布摆两条 job 链、部署摆「目标 / 怎么上线 / 门」三列表加「同一版只发一半」的三行记录、运维摆自动项与坏了会怎样、监控摆硬闸表（末行「访问量 / 错误率 —— 无人 —— 空着」）
- 部署分两个交付目标：官网（CI 上传桶根 + 刷 CDN，秒级生效）与平台包（同一 tag 出的 zip 交提审，审核通过才上线），各带自己的准入；两个目标允许不同步上线
- 发布与上线分开：发布只出交付物并定版，上线由部署的各个目标自己生效
- 阶段详情页去掉「规则条目 / 留下什么 / 怎么算做完」四张文字卡，改为一句话规则 + 形状 + 三行元信息
- 真题版本线：qtgame-onet 六版（v0.1.0 → v0.2.3），每版写清谁推的、动了什么、发到哪，作规划规则的例证
- 契约测试 25 条：八阶段同名同序、一句话规则不超过 40 字且不混实现细节、表格每行格数等于表头且不留空格、链条至少两格、部署表首列是官网 / 平台包、版本线倒序、页签高亮、点节点进详情、未知路由与未知阶段回退
- 上线 alpha：桶 `qtcloud-devops-lite`（public-read + 静态托管）、CDN `lite.devops.cloud.quanttide.com`（https_force 已开）、acme.sh 单域名证书与续期重绑脚本、DNS CNAME；基础设施见 `manifests/terraform/lite.tf`，远程状态 `qtcloud-devops/terraform.tfstate`
- 前端路由改写：CDN 对 `/stages|cases|repo` 三条前缀改写到 `index.html`，深链直开与刷新返回 200（此前靠 `error_document` 兜底，页面能渲染但状态码是 404）
- 发布流水线 `deploy-lite.yml`（`lite/**` tag → 构建 → 上传桶 → 刷 CDN）与 `lite-ci.yml`（`src/lite/**` 变更跑 lint / test / build）
