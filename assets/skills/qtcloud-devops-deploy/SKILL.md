---
name: qtcloud-devops-deploy
description: 静态站与应用部署上线。当用户说"部署"、"上线"、"起站"、"新域名"、"CDN"、"OSS 桶"、"deploy"、"站体检"、"查看站点状况"，或改完页面要发到线上时使用。覆盖 deploy init/status/audit、tag 发版上线、回读验收。
---

# qtcloud-devops-deploy — 部署与上线

量潮各仓静态站（site / studio / docs）与服务的部署能力生成、配置审计、发版上线与体检。生命周期位置：build → test → release → **deploy**。

## 命令

### deploy init — 一键生成/升级部署能力

```bash
qtcloud-devops deploy init --scope <scope> --domain <域名> [--bucket <桶>] [--repo <org/repo>] [-f] [--dry-run]
```

按契约推导部署形态（site/studio/provider/docs 与技术栈），生成两件：`.github/workflows/deploy-<scope>.yml`（根级 workflow，`-target=module.<scope}` 精确应用该 scope 的 IaC）与 `manifests/terraform/`（provider/variables/platform 薄声明，仅缺失时生成）。`--dry-run` 只预览不落盘；`-f` 覆盖已存在文件。

### deploy status — 部署就绪度

```bash
qtcloud-devops deploy status [--scope <scope>]
```

六项 OK/MISSING：workflow、terraform、SPA 回退、缓存分离、私有回源、secrets。

### deploy audit — 配置一致性/漂移

```bash
qtcloud-devops deploy audit [--scope <scope>]
```

同样六项，缺什么给修复建议。这六项是族内踩过的坑的代码化——SPA 回退缺了子路由刷新 404、缓存不分离开着旧 JS、私有回源缺了 RAM 无公共读时 CDN 拉不到源。**改完部署配置跑一次 audit，绿了再发。**

## 发版上线（改完 → 线上）

版本号、CHANGELOG、tag 本体归 `qtcloud-github-release`；本节只管从提交到线上验收。

1. **改动只落站目录**（如 `src/site/`）。验收：`git diff --cached --name-only` 只含本次意图的文件，逐路径 `git add`，不用 `git add -A`（工作区常躺着别的会话的改动）。
2. **本地双过再提交**：站目录下 `npm run test && npm run build`——Actions 只是重新构建，本地不验等于把构建错误发上线。
3. **改名类改动先 grep 残余**：`grep -rn '旧串' src/` 连测试一起查，旧串 0 残留。
4. **两层提交**：子模块 commit → 主仓指针 commit，主仓 `git status -sb` 干净。
5. **先推两个仓的 main，再打 tag**——tag 必须指向远端已有的提交。
6. **打 tag 推送**：前缀必须匹配该仓 workflow `on.push.tags` 过滤（`site/v*`、`lite/v*` 等，以目标仓 workflow 为准）；推错前缀不触发也不报错。**动手前先读目标仓 workflow 的 `on:` 段**——不是所有仓都 tag 发版（qtgame-war 是 `on.push.branches: [main]`，推 main 即上线，打 tag 无任何效果）。
7. **盯到成功**：`gh run list --repo <org>/<repo> --workflow deploy-*.yml --limit 2` 轮询到 `completed success`；tag 刚推时列表可能还没有，隔 10~20 秒再查。**多 job 的 run 逐 job 看 conclusion**：steps 里出现 `skipped`（缺该仓专属 secrets）＝那条路根本没发，run 的绿色只覆盖发出去的那条。
8. **回读线上，不看 HTML**（见下节验收）。

### 上线验收：回读 bundle，不看首页

SPA 的 index.html 内容不随文案变，新文案在带 hash 的 JS bundle 里：

```bash
HTML=$(curl -sS --max-time 20 https://<域名>/)
JS=$(echo "$HTML" | grep -oE '[a-z]+/index-[^"]+\.js' | head -1)   # 别写 [A-Za-z0-9_]+，首字符为 - 的 Vite 哈希会整条 miss
curl -sS --max-time 30 "https://<域名>/$JS" -o /tmp/live.js
grep -qF "本次新增的文案串" /tmp/live.js && echo new:hit
grep -qF "本次删除的旧文案串" /tmp/live.js || echo old:gone
```

新串命中 **且** 旧串消失才算上线；只中一条先当 CDN 没刷：隔 20~40 秒重试（实测刷新 45 秒级，一轮连发几个 alpha 时前两三次供旧 bundle 是常态）。**重试到第 4 次仍是旧哈希就不再等**，回头查 run 是否真 success、是否被 concurrency 取消。只改版本号不动文案时 bundle 哈希不变，改用 DOM 断言验收。**grep 的判据是页面真渲染出来的串**，不是长得像版本号的串——拿只写在 `package.json` 里、页面根本不显示的号去 grep 恒 0，会白等好几轮。固定名产物（Taro 的 `js/app.js`）没有哈希可借：验 `Cache-Control: no-cache` + 线上同名文件的新旧串，开真浏览器跑一遍。**别用首页标题或截图验收**——index.html 永远看不出换没换文案。

### 版本两层，别混

产品级版本一个，落主仓根 `VERSION`（单行）+ 根 CHANGELOG 顶条，打无前缀 tag `X.Y.Z-beta.N`；各 scope 另有自己的组件号（package.json / scope CHANGELOG / `site|lite/v*` tag）。两层各走各的序列，组件号跑在产品号前面是正常形态。**号由人定**，判据是文档与测试走到哪一步（0.0.x 有设计稿不能跑 → 0.1.0-alpha 骨架冒烟 → 0.1.0-beta 分工写定全绿 → 0.1.0 端到端走通 → 1.0.0 文档与实现一致），不是代码行数。

## 起站（新域名 / 新桶，只做一次）

1. **先比对兄弟仓选路子**，用 `deploy init` 起头生成 workflow + terraform：族内两条——轻量（workflow 只构建上传，基础设施脚本入仓）与 IaC（terraform job）。不写从没 apply 过的 terraform（写了没 apply＝状态与现实漂移）；本机 `terraform init` 残留旧 state 会停在交互提示，加 `-reconfigure -input=false`；provider 被限流时按 init 生成的文件头注释走 CLI 落地并明写「线上由 CLI 创建，待 terraform import 收敛 state」。
2. **workflow 先于 tag 入库**：init 生成的 workflow 提交推到 main 之后再打 tag——tag 指向的提交不含 workflow 就不触发。secrets 用 org 级 `ALIYUN_ACCESS_KEY_ID/SECRET`，新仓直接继承，run 里 `Setup ossutil` 一步 success 即证。
3. **云侧手工**（坑库正本：`quanttide-founder-private` 的 `data/archive/hermes/skills-2026-10-27/quanttide-devops/aliyun-static-site-deploy/`，别从零试）：建桶 `ossutil mb` + `website --method put` 设 index/error 后**立刻 get 回读**（put 无输出也可能是没生效）→ CDN `AddCdnDomain`（Sources 必须 JSON 数组串）→ 私有回源三件套 → acme.sh 签证书 `--install-cert --reloadcmd` 装续期钩子（三层子域泛域名盖不住，要单域名签）→ DNS CNAME（RR 写全相对名如 `lite.founder`，`dig` 直查确认）→ 轮询 `DomainStatus=online` + `ServerCertificateStatus=on`（配置类还要轮询到 success 才算生效）。**新域名首验不等 DNS 全生效**：用 `curl --resolve <域名>:443:<边缘IP>` 钉住边缘节点直测链路，通了 tag 才是「复现」而不是「首次冒险」。

## 站体检（用户说"查看 X 的状况"）

只读盘点，报告分「健康的／断的／残留」三栏：

1. **代码与线上同不同版**：本地 `git for-each-ref refs/tags/<前缀>` 对 `git ls-remote --tags`，tag 指向 HEAD 即线上即代码；最近一次 run 之后 main 若只有文档提交就不必重发。CLI 侧跑 `deploy status` 与 `deploy audit`。
2. **四件基础设施加到期日**：`ossutil stat oss://<桶>`、`DescribeCdnDomainDetail`（DomainStatus、证书状态、源站桶指对没）、`DescribeDomainCertificateInfo`（到期）、`curl -sI`（200 与 301→HTTPS）。
3. **逐 job 看有没有 skipped 的路**——有就是链路断而 run 照样绿。
4. **桶与本地产物对一遍**：`ossutil ls` 与本地 `dist*` 相减，多出来的是孤儿（上一版 chunk、测试件）。
5. **标题与站名**：`<title>` 还是占位串就单列一条；改名属发版，交回发布流程。

## 坑

- **连发两个 tag 会被 `concurrency: cancel-in-progress` 互压**：后到的 run 取消前一个，前一个 tag 的构建不出线。打完一个等 `completed success` 再打下一个；run 是 `cancelled` 时线上未必是预期版本，只能靠回读 bundle 认版。
- **deploy-site 与 deploy-studio 是两条 workflow**：换站要换 workflow 名与 tag 前缀，别拿 site 的 run 列表等 studio。
- **固定名资源不许长缓存**：产物文件名带内容 hash 可长缓存；不带（Taro `js/app.js`）上传必须 `no-cache`，否则新 index 配旧 JS、首屏跑旧逻辑而 curl 全绿。
- **回源改写会把 `/assets/` 吞成 index.html**：`back_to_origin_url_rewrite` 的 source_url 必须豁免 `assets/`（正确形态 `^/(?!index\.html$|404\.html$|assets/).*`）；`deploy audit` 的「SPA 回退」项查的正是这类配置，缺了先跑 audit。修时 `BatchSetCdnDomainConfig` 是新增不是替换，写入新规则后要 `DeleteSpecificConfig` 删旧 ConfigId。
- **公共读的顺序：先关桶级 BPA 再设 ACL**：新桶 `set-acl` 报 `Put public bucket acl is not allowed` 是 BPA 还开着，不是账号禁公共读；`ossutil set-acl ... public-read --bucket` 漏 `--bucket` 报 `set object acl invalid url`。关 BPA 后仍 403 才是真禁公共读，转私桶回源（响应头 `x-oss-cdn-auth: success` 为证）。
- **深链直开 404、正文却是首页＝族内已知形态**：OSS `error_document` 只换正文不改状态码，没被要求就别修，先一句话说明是族内现状。
- **`ossutil cp` 只增不删**：下架文件留孤儿，清法对每条 `ossutil rm -f` + `RefreshObjectCaches --ObjectType File`（取值只有 File/Directory/Regex/IgnoreParams），回读到 404。
- **他报首屏错、你复现不出＝先查他那端缓存**：服务端回读全绿只说明源站对；固定名长缓存是头号嫌疑，先把他那端弄干净再动服务端。
- **CHANGELOG 是史实不是说明书**：旧版被推翻的口径不回改，纠正写进新条目。

## 与其他技能的分工

- 版本号、CHANGELOG、tag、GitHub Release → `qtcloud-github-release`
- 站点下线、云资源拆除 → hermes 技能 `quanttide-app-endpoint-init`（「下线一个端位」，拆除顺序不可换）
- FC 服务部署（非 tag 触发）→ hermes 技能 `quanttide-fc-deploy`
- 发完三层子模块指针回读 → hermes 技能 `repo-family-push`
