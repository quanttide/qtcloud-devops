# 量潮 DevOps Lite

DevOps 的轻端入口：手机上一屏一屏看八阶段，只看不写。写入仍在 qtcloud-devops 的命令行与工作台里。

内容写的是规则，不是某个仓的流水账，也不是劝人该怎么做的话：八个阶段（规划 / 编码 / 构建 / 测试 / 发布 / 部署 / 运维 / 监控）各一条一句话规则，然后**把规则摆出形状**——对照用表格、搬运用链条、固定格式用原样片段，再挂产物 / 判据 / 一句例证。例证取自 `qtgame-onet` 六版实践（README / CHANGELOG / workflow），用来核这条规则真被走过。

Web 形态（Vite + React + TypeScript，不发小程序），与 `src/site` 同构；遵循 gallery 的 `code/init/lite.md` 惯例。

## 三个页签

| 页签 | 页面 | 内容 |
|------|------|------|
| 流程 | `pages/Flow.tsx` + `pages/Stage.tsx` | 八阶段流程图，点一步进 `/stages/<key>` 看那一步的规则、留下什么、交付目标、怎么算做完、例证 |
| 真题 | `pages/Cases.tsx` | 规划规则的例证：qtgame-onet 六版，每版谁推的、动了什么、发到哪 |
| 本仓 | `pages/Repo.tsx` | 这个端是谁、内容从哪来、命令 |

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
    ├── routes.ts         路径与页签的唯一来源
    ├── components/       AppBar / TabBar
    ├── pages/            Flow / Stage / Cases / Repo
    └── models/           stage（八阶段）/ release（版本线），各带同名测试
```

## 数据面

内容静态在 `src/models/` 里，不从服务端取，也不需要登录：页面没有账号，不给登录门，页面全部可见。

- `models/stage.ts`：一阶段一个节点，字段 `rule`（一句话规则，流程图上一行就是它，不超过 40 字）/ `forms`（形状：`table` 对照、`chain` 搬运、`snippet` 固定格式，一步一到三块）/ `outputs` / `gate`（一句话判据）/ `evidence`（一句例证）
- `models/release.ts`：一版一条，字段 `trigger`（谁推的）/ `change`（动了什么）/ `shipped`（发到哪）

改规则或换例证只改这两个文件，页面不动；契约由 `src/models/*.test.ts` 锁住：八阶段同名同序、一句话规则不超过 40 字且不混实现细节、表格每行格数等于表头且不留空格、链条至少两格、部署那张表首列必须是「官网 / 平台包」、版本线倒序。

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
- 深链：CDN 把 `^(/stages|cases|repo)(/.*)?$` 改写到 `/index.html`，直开与刷新都是 200；只列本应用实际路由前缀，不动 `assets/`
