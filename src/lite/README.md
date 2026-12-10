# 量潮DevOps云 Lite

DevOps 的轻端入口：手机上看项目的上线节点——**GitHub 仓库是源，GitHub Actions 是边（自动处理），官网与 TapTap 是边上分出去的两个独立节点**。写入仍在 qtcloud-devops 的命令行与工作台里。

先上两个游戏：

| 项目 | 仓库 | 官网 | TapTap |
|------|------|------|--------|
| 量潮连连看 | quanttide/qtgame-onet | onet.game.quanttide.com | App 1140579 |
| 量潮模拟经营游戏 | quanttide/qtgame-tycoon | tycoon.game.quanttide.com | App 1104157 |

文案口径照 `lite.code.cloud.quanttide.com`：名词用正式叫法（仓库、官网、商店、版本标签），解释写成一句人话，不写口号、不用口语。

Web 形态（Vite + React + TypeScript，不发小程序），与 `src/site` 同构；遵循 gallery 的 `code/init/lite.md` 惯例。

## 页面

一个页：`pages/Repo.tsx`——每个项目一张卡，卡内画分叉：

```text
GitHub 仓库（源节点）
      │  GitHub Actions 自动处理（边）——触发：tag 创建（vX.Y.Z）
      ├──→ 官网（节点）
      └──→ TapTap（节点）
```

仓库节点带原始地址，官网与商店节点带上线地址与 App id；边只是标注，不可点，发布由 **tag 创建（vX.Y.Z）** 这个事件触发 CI。两个目标各自独立生效，一条边分出去，不是三个节点串成链。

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
    ├── routes.ts         路径的唯一来源（/ 与 /repo 都进 Repo）
    ├── components/       AppBar
    ├── pages/            Repo（分叉卡），Repo.css 是分叉的画法
    └── models/           project（项目与节点），带同名测试
```

## 数据面

内容静态在 `src/models/project.ts` 里，不从服务端取，也不需要登录：页面没有账号，不给登录门，页面全部可见。

- `models/project.ts`：一项目一个节点组——`url`（仓库原始地址）、`targets`（上线目标，官网与 TapTap 各自独立，带 `note` 放 App id）；边的文案 `EDGE` 与触发规则 `TRIGGER` 也在这里

加项目或换地址只改这一个文件，页面不动；契约由 `src/models/project.test.ts` 锁住：两个项目 key 不重复、每个都是仓库源 + 官网与 TapTap 两节点、地址全 https、TapTap 带 App id、边是 Actions 不是节点。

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
