# 量潮 DevOps Lite

DevOps 的轻端入口：手机上一屏一屏看八阶段，只看不写。写入仍在 qtcloud-devops 的命令行与工作台里。

内容是一道真题走查，不是通用教程：八个阶段（规划 / 编码 / 构建 / 测试 / 发布 / 部署 / 运维 / 监控）每一步的实况都取自 `qtgame-onet` 那个仓的 README、CHANGELOG 与 workflow；有缺口的步骤标虚线、在详情页里直说「还空着」，不拿「应该做」的话填满。

Web 形态（Vite + React + TypeScript，不发小程序），与 `src/site` 同构；遵循 gallery 的 `code/init/lite.md` 惯例。

## 三个页签

| 页签 | 页面 | 内容 |
|------|------|------|
| 流程 | `pages/Flow.tsx` + `pages/Stage.tsx` | 八阶段流程图，点一步进 `/stages/<key>` 看那一步做了什么、留下什么、缺什么 |
| 真题 | `pages/Cases.tsx` | qtgame-onet 六版版本线：谁推的、动了什么、发到哪 |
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

- `models/stage.ts`：一阶段一个节点，字段 `gist`（这一步解决什么）/ `oneLine`（流程图上一行）/ `onet`（实况正文）/ `outputs` / `tools` / `gap`（缺口，没有就不写）
- `models/release.ts`：一版一条，字段 `trigger`（谁推的）/ `change`（动了什么）/ `shipped`（发到哪）

改事实只改这两个文件，页面不动；契约由 `src/models/*.test.ts` 锁住（八阶段同名同序、版本线倒序、字段不留白）。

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

链路：推送 `lite/*` tag → GitHub Actions（`npm test` + `npm run build`）→ OSS 桶 `qtcloud-devops-lite` → CDN `lite.devops.cloud.quanttide.com`。见 `.github/workflows/deploy-lite.yml`（`lite/**` tag 触发，不接手动触发）。

基础设施（OSS 桶 + CDN + 证书 + DNS）尚未建，`lite.tf` 也未落位；首发前要先建好，再切 `lite/<版本>` tag。
