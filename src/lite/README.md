# 量潮DevOps云 Lite

DevOps 的轻端入口：手机上一屏一屏看八阶段，只看不写。写入仍在 qtcloud-devops 的命令行与工作台里。

三套流程共用一个站、一条轴：**游戏 / 产品 / 文档**。轴是八阶段（规范），通道是各实例的交付去处（`INSTANCES`）；切换只换通道，轴不动。

内容是一张图 + 每条规则的形状，不写实况、不写劝告：

- **图**：照 `product.cloud.quanttide.com` 发布图的画法——纸面底、圆角卡、序号在左上、右上角进度灯、站间虚线，走一格亮一格；构建与部署都是多出口，各在轴上分岔：3.1 官网 / 3.2 平台包、6.1 官网 / 6.2 平台包，每条通道带「怎么成或多久生效」与准入；监控一格画成虚线卡加问号，人在 6.2 那一处过手（光标），左侧虚线回路回到 1 号站。图上不写图例、不写主张句——图自己说话，编号 1–8。
- **形状**：每步点开只摆最贴形状的一块——对照用表格、搬运用链条、固定格式用原样片段。

规则从 `qtgame-onet` 六版实践里读出来，但页面上不出现那个仓的经过。

文案口径照 `lite.code.cloud.quanttide.com`：名词用正式叫法（官网、平台包、版本标签、压缩包、静态资源），解释写成一句人话，不写口号、不用口语；技术标识（路径、命令、接口）留在形状里，不进规则短语。

Web 形态（Vite + React + TypeScript，不发小程序），与 `src/site` 同构；遵循 gallery 的 `code/init/lite.md` 惯例。

## 三个页签

| 页签 | 页面 | 内容 |
|------|------|------|
| 流程 | `pages/Flow.tsx` + `pages/Stage.tsx` | 管线图（八步 + 通道 + 回流），点一步进 `/p/<实例>/stages/<key>` 看那一步的规则、通道、形状 |
| 本仓 | `pages/Repo.tsx` | 一张命令表 |

顶栏下方一排实例切换（游戏 / 产品 / 文档），路由 `/p/<实例>`。同一张图三个实例：游戏的构建与部署各两条通道、产品的部署五条（Windows 与 Mac 未定，虚线加问号）、文档的部署两条。

## 结构

```text
src/lite/
├── index.html
├── package.json          name: qtcloud-devops-lite
├── vite.config.ts / vitest.config.ts
├── tsconfig{,.app,.node}.json
├── eslint.config.js
├── public/favicon.svg
└── src/
    ├── main.tsx
    ├── App.tsx           外壳装配，路由表单独导出便于测试
    ├── routes.ts         路径与页签的唯一来源（/p/<实例>）
    ├── components/       AppBar / ScopeSwitch / TabBar
    ├── pages/            Flow（图）/ Stage / Repo，Flow.css 是图的画法
    └── models/           stage（八阶段轴 + 三套实例），带同名测试
```

## 数据面

内容静态在 `src/models/` 里，不从服务端取，也不需要登录：页面没有账号，不给登录门，页面全部可见。

- `models/stage.ts`：一阶段一个节点，字段 `rule`（图上的规则短语，≤ 14 字）/ `lanes`（分叉，只有部署有：通道名 / 生效节奏 / 准入）/ `forms`（形状：`table` 对照、`chain` 搬运、`snippet` 固定格式）/ `outputs` / `gate`

改规则或换例证只改这两个文件，页面不动；契约由 `src/models/*.test.ts` 锁住：八阶段同名同序、规则短语 ≤ 16 字且不带句号、不混仓名文件名、通道只挂在构建与部署且各带成法与准入、未定通道只出现在产品的 Windows 与 Mac、实例规则覆盖优先于轴上默认、文案不出现口语词。

## 开发

```bash
npm install
npm run dev      # 本地预览（--host 0.0.0.0，手机同网段可看）
npm run build    # tsc -b && vite build，产物在 dist/
npm run lint
npm test
```

验收口径：`npm run lint && npm test && npm run build` 三条全绿。

## 部署

链路：推送 `lite/*` tag → GitHub Actions（`npm test` + `npm run build`）→ OSS 桶 `qtcloud-devops-lite`（public-read + 静态托管）→ CDN `lite.devops.cloud.quanttide.com`。见 `.github/workflows/deploy-lite.yml`（`lite/**` tag 触发，不接手动触发）。

- 线上：<https://lite.devops.cloud.quanttide.com/>（`https_force` 已开，http 301 到 https）
- 基础设施：`manifests/terraform/lite.tf`（桶 / CDN / https_force / DNS；远程状态 `qtcloud-devops/terraform.tfstate`）
- 证书：四层子域泛域名不覆盖，acme.sh 单域名证书，续期脚本 `~/.acme.sh/deploy-cdn-cert-devops-cloud-lite.sh` 自动重绑 CDN
- 深链：CDN 把 `^(/stages|/repo)(/.*)?$` 改写到 `/index.html`，直开与刷新都是 200；只列本应用实际路由前缀，不动 `assets/`
