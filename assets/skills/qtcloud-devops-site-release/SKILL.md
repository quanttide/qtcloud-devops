---
name: qtcloud-devops-site-release
description: "量潮静态站改完要发新版上线：tag 触发部署与线上回读验收；起站、站体检、两层版本号。"
---

# qtcloud-devops-site-release — 量潮静态站发布（tag → Actions → OSS → CDN）

管量潮各仓的静态站发版：qtrecurit 的 site 与 studio、qtfounder 的 lite H5 等同形态产物（tag → 构建 → OSS 分缓存上传 → 刷新 CDN）。机制正本在各仓 workflow 文件头注释里（qtrecurit 见 `~/repos/quanttide/defaults/quanttide-alliance/apps/qtrecurit/.github/workflows/deploy-site.yml`，tag 前缀、OSS 桶、CDN 变量、模式图都在那），本技能不复述，只管改完到上线之间的动作顺序与验收。

**动手第一步永远是读目标仓 workflow 的 `on:` 段**——不是所有仓都 tag 发版。qtgame-war 是 `on.push.branches: [main]`（头注释明写「不接受手动触发」）：推 main 即上线，没有 tag 环节，打 tag 不触发任何东西；改完只 commit + push，然后直接盯 run。

## When to Use

- 改了 site、studio 或 lite 的文案、数据、页面，用户说「上线」「发」「重发新版本」。已覆盖站：qtrecurit（site / studio）、qtfounder lite、qtcloud-product（`product.cloud.quanttide.com`，workflow `deploy-site.yml`，tag 前缀 `site/v*`，子模块在 `domains/quanttide-product/apps/qtcloud-product`）；同一子模块的 lite 站 `lite.product.cloud.quanttide.com` 走 `deploy-lite.yml`、tag 前缀 `lite/v*`、桶 `qtcloud-product-lite`，两条 workflow 各有 concurrency group，可以同批发；qtcloud-execute 的 lite 站 `lite.execute.cloud.quanttide.com`（子模块 `domains/quanttide-execute/apps/qtcloud-execute`，`src/lite`，`deploy-lite.yml`、桶 `qtcloud-execute-lite`、public-read 桶 + 四层子域单独证书，状态未收敛在 `manifests/terraform/lite.tf` 头注释里）。
- Don't use for：应用/CLI 的 release（走 `qtcloud-devops-release` skill）、非 tag 触发的 FC 服务部署（走 hermes 技能 quanttide-fc-deploy）。

反过来是**站点下线、仓库归档、云资源拆除**（CDN 域名 + DNS 记录 + OSS 桶 + 子模块登记一起清）：走 hermes 技能 `quanttide-app-endpoint-init` 的「下线一个端位」一节，那里有不能换顺序的拆除顺序与 `ossutil rm -b` 的坑。

## 动手前：先查家族坑库

新域名、新桶、证书、CDN 一应问题在 `quanttide-founder-private` 里早有定案：现行技能在 `apps/qtfounder-hermes/skills/quanttide-devops/aliyun-static-site-deploy/`，归档在 `data/archive/hermes/skills/`（qtcloud-aliyun-deploy、quanttide-frontend-deploy 等）。逐仓 grep 关键词即命中。**别从零自己试**：改桶 ACL、写 bucket policy 这类路会被账号策略直接挡死（新桶默认阻止公共访问），属于白费一轮——先查、再动手。

## 首次起站（新域名 / 新桶，只做一次）

「配置全套，上线到 <新域名>」是起站不是发版：先把链路从零铺通，之后才走下面的发布步骤。

1. **先比对兄弟仓选路子**：同族两条——轻量（qtclass、qtcloud-business：workflow 只做构建上传，基础设施一次性脚本入仓 `scripts/configure-*.sh`）与 IaC（qtcloud-course、qtcloud-org：`manifests/terraform/lite.tf` + workflow 里的 terraform job）。取与目标仓形态最接近的那条，**不写从没 apply 过的 terraform**（写了没 apply＝状态与现实漂移，下次 apply 先撞错）；若确实写了 `lite.tf` 却因 provider 装不上只能用 CLI 落地，就在该文件头注释明写「线上由 CLI 创建，待 terraform import 收敛 state」并把命令参数与 tf 逐字对齐，下一个人不会拿 apply 去撞重复资源。验收：新 workflow 与所选兄弟仓同构，只差桶名与域名。本机 `terraform init` 在 `.terraform/` 残留旧 state 时会停在「是否迁移状态」的交互提示上——加 `-reconfigure -input=false` 再跑；provider 从 GitHub release 下载被限流（几十 KB/s）时不要卡在它上面，走上一句的 CLI 落地，并确认发版 workflow 里没有 terraform job。
2. **建桶**：`ossutil mb oss://<仓名>-lite`（桶名惯例 `<仓名>-lite`），再 `ossutil website --method put oss://<桶> <xml>` 设 `index.html` 与 `error_document=index.html`——**设完立刻 `ossutil website --method get oss://<桶>` 回读**：put 无输出也可能是没生效，不回读就会带着「已配置」的错觉往下走，之后每条深链都直开吐 `NoSuchKey` XML。桶保持 private，公共读那条路见下面的坑。
3. **建 CDN 域名**：`aliyun cdn AddCdnDomain --DomainName <域名> --CdnType web --Sources '[{"content":"<桶>.oss-cn-hangzhou.aliyuncs.com","type":"oss","port":80,"priority":20}]'` —— **Sources 必须是 JSON 数组串**，裸域名报 `InvalidSources.Malformed`。
4. **下发私有回源三件套**（`BatchSetCdnDomainConfig` 的参数与理由见下面的坑）。
5. **签证书并绑**：三层子域 `acme.sh --issue -d <域名> --dns dns_ali --keylength ec-256`，`SetCdnDomainSSLCertificate --CertType upload`（PEM 保留换行），再 `--install-cert --reloadcmd ~/.acme.sh/deploy-cdn-cert-<名>.sh` 装续期钩子——没这钩子，三个月后续期了 CDN 还挂旧证书。
6. **DNS**：`AddDomainRecord quanttide.com --RR <域名去掉 .quanttide.com> --Type CNAME --Value <cname>`，cname 取 `DescribeCdnDomainDetail` 返回的 `Cname`（各 CDN 实例后缀不同，别抄别的域名）。
7. **轮询到 online**：`DescribeCdnDomainDetail` 的 `DomainStatus`，首次 configuring→online 是分钟级；同时确认 `ServerCertificateStatus=on`。验收：`curl -sI https://<域名>/` 有响应（空桶回 404＝链路已通，不是故障）。
8. **workflow 先于 tag 入库**：部署 workflow 提交并推到 main 之后再打 tag——tag 指向的提交不含 workflow 就不会触发，只能删 tag 重打。验收：远端能看到该 workflow 文件，再推 tag。
9. **secrets 不必新配**：`ALIYUN_ACCESS_KEY_ID`/`ALIYUN_ACCESS_KEY_SECRET` 是 org 级，新仓直接继承，别先去仓库 settings 里翻。验收：run 里 `Setup ossutil` 一步 success；只有该步报凭据为空才去查仓库 secrets。

## 产品级版本与组件级版本（两层，别混）

产品级版本只有一个，落在主仓根的 `VERSION`（单行），根 `CHANGELOG.md` 顶条同步；它是产品对外报的号，也是界面上「产品版本」那个大字。每个 scope 另有自己的组件号（`package.json` / `Cargo.toml` / `pubspec.yaml` / 各 scope CHANGELOG），那是对内号。两层各走各的序列，不必同号——组件号跑到产品号前面是正常形态，别为了让两个数长得一样去改另一个。

号由人定，不由脚本推；判据是文档与测试走到哪一步，不是代码行数：

| 版本 | 文档 | 测试 | 能不能用 |
|---|---|---|---|
| `0.0.x` | 有设计稿，分区不全 | 无 | 不能跑 |
| `0.1.0-alpha.x` | 主文档定稿，scope 文档齐 | 骨架级冒烟 | 有骨架，功能多未落地 |
| `0.1.0-beta.x` | 各面分工写定，四分区齐全 | 每个已上线 scope 有行为测试，`test`/`lint`/`build` 全绿 | 部分面能看能用，闭环没通 |
| `0.1.0` | 用户手册能让外人走完一次真实发布 | 端到端全链路有测试 | 一次真实发布能从头走到底 |
| `1.0.0` | 文档与实现一致，无「尚未实现」 | 上面那套连续跑过若干版 | 全部上线且稳定 |

落地三件：生成脚本读 `VERSION` 写进各面数据（`src/scripts/gen-versions.mjs` → 各面 `data/versions.json`），界面上的产品版本与组件版本都从这份输出取、不许硬编码；发版改两处（`VERSION` 与根 `CHANGELOG` 顶条）；打 tag 分两级——产品级 `X.Y.Z-beta.N`（无前缀）标记产品这一版，各 scope 仍打 `site/v*`、`lite/v*` 触发各自部署。

上面「发布步骤」里的版本三件套说的是 **scope 级**（scope `package.json` / scope `CHANGELOG` 顶条 / scope tag 同号）；产品级是另一套，两者同时推进，不要拿一个去顶另一个。

## 发布步骤（每步带验收）

1. **改动只落 `src/site/`**：数据在 `src/data/*.ts`，页面在 `src/pages/*.tsx`。验收：`git diff --cached --name-only` 只含本次意图的文件，提交前逐路径 `git add`，不用 `git add -A`（工作区常躺着别的会话的改动）。
2. **本地双过再提交**：`src/site` 下 `npm run test && npm run build`。验收：Tests 全部 passed 且 build 成功——Actions 只是重新构建，本地不验等于把构建错误直接发上线。
3. **改名类改动先 grep 残余**：`grep -rn '旧串' src/` 连测试一起查，新旧串都过一遍。验收：旧串 0 残留；测试若断言旧串会红，改测试而非绕过。
4. **版本三件套——但版本号先向用户要**：版本是用户的决定，**不得拿 package.json 既有值当默认落版、更不许自行打 tag**；拿到号才动 `package.json` version 与 `CHANGELOG.md` 新条目（三者必须同一号）。**版本还没推送过时，并入同一条目补充，别为补内容再叠一个版本号**；历史条目永不改写，被推翻的旧口径留在原处、纠正写进新条目。验收：CHANGELOG 顶部条目号 = package.json version = 待打的 tag 号。**Lite 类小站的授权口径**：他说「上线到 <域名>」或改完说「上线」＝发版授权，可以打 tag；号取仓里已有的顶条（新站首发起于 0.0.1），**回复里报出 tag 全名让他一眼可否决**；正式站与他点名了版本号时，仍严格按上面「先向用户要」。
5. **两层提交**：qtrecurit 子模块 commit → 主仓 `apps/qtrecurit` 指针 commit。验收：主仓 `git status -sb` 干净。
6. **先推两个仓的 main，再打 tag**——tag 必须指向远端已有的提交。验收：两仓 `git status -sb` 均无「领先 N」。
7. **打 tag 推送**：`git tag site/vX.Y.Z && git push origin site/vX.Y.Z`。前缀必须匹配该仓 workflow `on.push.tags` 过滤（qtrecurit：site/**、studio/**；qtfounder lite：lite/v*）；推错前缀不会触发任何动作、也不会报错，只能靠下一步发现。
8. **盯到成功**：`gh run list --repo <org>/<repo> --workflow <deploy-*.yml> --limit 2` 轮询到 `completed success`（仓与 workflow 名随目标换，别拿 qtrecurit 的列表去等别的站）。tag 刚推时列表可能还没这条 run，隔 10~20 秒再查；正常 1~2 分钟完成。列不出来就是前缀没匹配，查 tag 名。gh 不可用而仓是公开的，改 `curl -s https://api.github.com/repos/<org>/<repo>/actions/runs?per_page=3` 无 token 轮询，`/jobs` 看挂在哪一步。**多 job 的 run 要逐 job 看 conclusion**：某 job 的 steps 里出现 `skipped`（缺该仓专属 secrets 时的常见形态）＝那条路根本没发，run 的 `success` 只覆盖发出去的那条——发小程序体验版这类第二条路，验的是它自己的 step，不是 run 的颜色。

## 新 scope 首发（`qtcloud-devops release` 那一套）

量潮的 app 仓（cli / provider / studio / site / lite 分 scope）用 `qtcloud-devops` 发版，别手打 tag：

1. **先补版本字段**：`src/<scope>/package.json` 的 `version` 与 tag 同号（`0.1.0-alpha.1` 这类不带前导 v）。预检的「配置文件一致性」拿它逐字比，缺字段或带 `+build` 号就不过。
2. **CHANGELOG 把 `[Unreleased]` 的内容搬进首个版本条目**（`## [0.1.0-alpha.1] - YYYY-MM-DD`），顶上空 `[Unreleased]`；提交按仓规三段：`feat(<scope>)` → `docs(<scope>)` → `chore: bump <scope> version to X`。
3. **预检**：`qtcloud-devops release audit --scope <scope>`——审计是历史合规账本（tag/Release/CHANGELOG 对账），历史红项知晓即可；**发布条件的把关在 publish 的 validate_plan**（配置一致性、CHANGELOG 条目、tag 冲突），dry-run 与发布时自动执行。发布条件过了再发。
4. **发布**：`qtcloud-devops release publish -v <scope>/vX.Y.Z -y`（同样没有 `--changelog`）——建 tag、推远端、建 GitHub Release。发完核对三件：`git ls-remote --tags origin | grep <scope>`、`gh release list --repo <org>/<repo>`、`qtcloud-devops release status` 里该 scope 显示「已是最新」。
5. **Release notes 若为空**：CHANGELOG 没有该版本条目时 `gh release view --json body` 会回空串。从 scope CHANGELOG 里抽出 `## [X.Y.Z]` 那段写进临时文件，`gh release edit <tag> --repo <org>/<repo> --notes-file <文件>` 补上，再回读 body 确认。
6. **盯部署 run**：`gh run list --repo <org>/<repo> --limit 5` 看到以 tag 为 ref 的 deploy-lite/deploy-site run，轮询 `gh run view <id> --json status,conclusion` 到 `completed/success`；随后回读线上 bundle，文件名与本地 `dist/assets/` 一致就证明「CI 发的正是本地这一版」。
7. 发完把子模块指针推到父仓与根仓（三层回读按 hermes 技能 `repo-family-push`）。

## 站体检（用户说「查看 X 的状况」）

只读盘点，一件东西都不改，报告分「健康的／断的／残留」三栏：

1. **代码与线上同不同版**：本地 `git for-each-ref refs/tags/<前缀> --format='%(refname:short) %(creatordate:iso)'` 对 `git ls-remote --tags`，tag 指向 HEAD 就是线上即代码；再看最近一次 run 的 `created_at`，其后 main 若只有文档提交就不必重发。
2. **四件基础设施加到期日**：`ossutil stat oss://<桶>`（在不在、多少对象）、`DescribeCdnDomainDetail`（DomainStatus、ServerCertificateStatus、源站桶是否指对）、`DescribeDomainCertificateInfo`（证书到期）、`curl -sI https://<域名>/`（200 与 HTTP 301→HTTPS）。
3. **逐 job 看有没有 skipped 的路**（同上一步的判据），有就是链路断而 run 照样绿。
4. **桶与本地产物对一遍**：`ossutil ls` 的清单和本地 `dist*` 的文件清单相减，多出来的就是孤儿——上一版的 chunk、`__acltest.txt` 这类测试件，列进「残留」栏。
5. **标题与站名**：`<title>` 还是占位串就单列一条；改名属发版，交回上面的发布步骤。

## 上线验收：回读 bundle，不看 HTML

SPA 的 index.html 内容不随文案变，curl 首页看不出上线没有；新文案在带 hash 的 JS bundle 里，且 bundle 文件名随构建变化（这本身就是 CDN 已刷新的信号）。域名取 repo 变量（`gh variable list --repo quanttide/qtrecurit`，CDN_DOMAIN_SITE=recurit.quanttide.com）：

```bash
HTML=$(curl -sS --max-time 20 https://recurit.quanttide.com/)
JS=$(echo "$HTML" | grep -oE '[a-z]+/index-[^"]+\.js' | head -1)
curl -sS --max-time 30 "https://recurit.quanttide.com/$JS" -o /tmp/live.js
grep -qF "本次新增的文案串" /tmp/live.js && echo new:hit
grep -qF "本次删除的旧文案串" /tmp/live.js || echo old:gone
```

验收判据：新串命中 且 旧串消失，两个条件同时成立才算上线成功；只中一条先当 CDN 还没刷：**隔 20–40 秒重试两三次**（bundle 文件名随构建变，线上还指着旧文件名就是没刷，run 已 `success` 时更该先等而不是回头改代码，实测刷新生效在 45 秒级）。量化经验：一轮迭代连发几个 alpha 时，前两三次回读供旧 bundle 是常态，命中常在 45–90 秒；**重试到第 4 次仍是旧哈希就不再等，回头查 run 是否 success、是否被 concurrency 取消**，别把等待当成验收。重试仍供旧构建，再查 run 是否真 success、是否被 concurrency 取消。

**单文件站（qtgame-war 这类整页 HTML、固定名 `index.html`）没有 bundle 可反查**：对首页三件齐验——`curl -sS https://<域名>/ | grep -qF '<本次新增的文案>'` 命中、`grep -qF '<本次删掉的旧串>'` 无命中、`curl -sI` 的 `Content-Length` 与本地文件字节数相等；再看头里 `x-oss-cdn-auth: success` 与 `Cache-Control: no-cache`（固定名必须 no-cache）。最后开真浏览器把页面跑一遍（元素真画出来了、能点能结算），字符串命中加 200 不等于页面可用。

**交互页（H5/小程序 Web）另加三条**：

- **验收用真浏览器渲染，不只看 HTTP 码**——起本地服务或直接开正式域名，断言 DOM 里真出现数据（列表行数、正文长度）；HTTP 200 不代表页面画出来了。
- **新域名首次上线，先手工传包把链路验通再打 tag 让 CI 重放**：DNS 没生效时用 `curl --resolve <域名>:443:<边缘IP>` 钉住边缘节点直测，链路通了 tag 才是「复现」而不是「首次冒险」。
- **固定名资源不许长缓存**：先判产物文件名带不带内容 hash——带（Vite 的 `index-<hash>.js`）可长缓存，还能拿「文件名变了」当 CDN 已刷新的信号；不带（Taro 的 `js/app.js`、`chunk/169.js` 这类固定名）上传必须 `no-cache`，否则旧代码在用户浏览器里停一年：新 index 配旧 JS，首屏跑旧逻辑（比如去调已撤掉的服务端），他看到报错而你 curl 全绿。验收两件：`curl -sI <资源URL>` 的 `Cache-Control` 与本仓发布策略一致；再 grep **线上同一个文件名**里的新串与旧串——固定名没有「文件名变了」这个信号可借。

## 坑

- **只改版本号时 bundle 哈希不变**：这一版若只动 `package.json` version 与 CHANGELOG、没改页面文案或组件，构建产物字节相同，bundle 文件名也就不变——回读多次都供同一个 `index-*.js` 是正常结果，不是没刷新，更不是没上线。判据改成：run 已 `completed success` 且线上 DOM 断言通过（`h1` / `h2` 顺序 / 各图形元素数量）即算上线，别再拿哈希认版；只有内容真变了、哈希仍不变，才是 CDN 没刷。
- **回读要 grep 页面上真渲染出来的串**：判据是「这个串在 DOM 里出现吗」，不是「它长得像不像版本号」。拿只写在 `package.json` 里的版本号（页面根本不显示它）去 grep，结果恒 0——会白等好几轮甚至误判成没上线；反过来，页面确实渲染了组件版本的看板类站点，版本串就是合法验收串。先看页面渲不渲，再决定 grep 什么；要确认「发的是哪个 tag」，看 run 与 `git ls-remote`。
- **抓 bundle 名别枚举字符类**：写 `grep -oE 'index-[A-Za-z0-9_]+\.js'` 这种会把首字符为 `-` 的 Vite 哈希（`index--QQcFIPZ.js`）整条 miss，回读得到空串、误判成「线上没有 bundle / 没上线」。用 `index-[^"']+\.js` 这类“到引号为止”的写法，回读为空时先怀疑自己的正则。
- **别用首页标题或截图验收**：index.html 是 no-cache 但内容恒定，换没换文案它永远看不出来。
- **他报首屏错、你复现不出来＝先查他那端的缓存状态**：服务端回读全绿只说明源站对，不说明他手机里那份旧 JS 是对的（固定名资源的长缓存是头号嫌疑，判法见上线验收）；先把他那端弄干净再动服务端。
- **CHANGELOG 是史实不是说明书**：旧版本里已被推翻的口径不回去改，改了以后没人说得清哪一版说过什么。
- **连发两个 tag 会被 `concurrency: cancel-in-progress` 互压**：同一 workflow 同一 concurrency group 下，后到的 run 取消前一个，前一个 tag 的构建直接不出线。迭代 alpha 时打完一个 tag 就等 run 到 `completed success` 再打下一个；发现 run 是 `cancelled` 时，线上那份未必是你以为的那一版——只能靠回读 bundle 哈希认版，别按时间顺序推。
- **deploy-site 与 deploy-studio 是两条 workflow**：换 studio 站要换对应的 workflow 名与 tag 前缀，别拿 site 的 run 列表去等 studio 的部署。
- **公共读的顺序：先关桶级 BPA，再设 ACL**。新桶 `set-acl` 报 `AccessDenied: Put public bucket acl is not allowed` 的原因是桶级 BlockPublicAccess 还开着，不是账号禁了公共读：先跑本仓 `manifests/scripts/close_bpa.py <桶>`（`PutBucketPublicAccessBlock=false`；ossutil v1.7 没有对应子命令，`aliyun oss` 子命令也没装），再 `ossutil set-acl oss://<桶> public-read --bucket`——**漏 `--bucket` 会报 `set object acl invalid url`**，回读 `ossutil stat oss://<桶>` 的 `ACL: public-read` 才算成。族内两条路都在用：public-read 桶（qtcloud-execute 的 studio/site/lite）与私桶回源（qtclass / qtcloud-course 的 lite）；**关 BPA 后设 ACL 仍 403 才说明账号真禁公共读**，那时才转私桶回源（`BatchSetCdnDomainConfig` 下发 `l2_oss_key`＋`private_oss_auth=on`、`back_to_origin_url_rewrite ^/$ → /index.html`（私桶根路径＝列桶 403，必需）、`https_force`），回源成功看响应头 `x-oss-cdn-auth: success`；命令正本见坑库 aliyun-static-site-deploy 的 pitfalls。
- **两层子域证书泛域名盖不住**：`*.quanttide.com` 只覆盖一层（`x.quanttide.com`），`a.b.quanttide.com` 必须 acme.sh 单域名签发再 `SetCdnDomainSSLCertificate` 上传，且要 `--install-cert --reloadcmd` 装续期钩子——否则三个月后续期了 CDN 还挂着旧证书。
- **DNS RR 写全相对名**：`lite.founder.quanttide.com` 的 RR 是 `lite.founder` 而不是 `lite`——写短了等于给另一个域名加记录，新域名照样 NXDOMAIN；用 `dig @<权威NS>` 直查确认，别只看控制台记录列表存在。
- **CDN 配置下发后 DomainStatus=online 不等于生效**：私有回源这类配置要轮询配置状态到 success（分钟级）；线上回源 403 时先查配置生效没有，别先翻桶 ACL。
- **深链直开回 404、正文却是首页＝族内已知形态，不是故障**：OSS 静态托管的 `error_document` 只换正文不改状态码，`lite.class`、`lite.course` 同样如此。要 200 得按路由逐个上传无扩展名 key；没被要求就别修，先一句话说明这是族内一致的现状，省得当故障排查一轮。
- **`ossutil cp` 只增不删，下架的文件在桶里留孤儿**：改名或撤素材后旧 URL 仍 200，响应头带 `x-oss-cdn-auth: success` 就是桶里还有货。清法：对每个被删路径 `ossutil rm oss://<桶>/<路径> -f`，再 `aliyun cdn RefreshObjectCaches --ObjectPath <URL> --ObjectType File`——取值只有 `File`/`Directory`/`Regex`/`IgnoreParams`，写 `Object` 报 `InvalidParameter`；回读该 URL 到 404 才算清干净。要根治得给 workflow 加同步/清理步骤，那是改族内惯例，没发话别动。
- **回源改写会把资源路径整条吞成 index.html，首页回读全绿也照样白屏**：`back_to_origin_url_rewrite` 的 `source_url` 没豁免 `assets/` 时，凡进构建产物目录的请求（Vite 产物全在 `/assets/` 下）都被改写去拿首页——HTML 验收、甚至「站能打开」都看不出来。两步拆责：`ossutil sign oss://<桶>/<资源路径>` 拿签名 URL 直连，200 且字节数/类型对＝源站完好、问题在 CDN；再 `aliyun cdn DescribeCdnDomainConfigs --DomainName <域名> --FunctionNames back_to_origin_url_rewrite` 读 source_url，族内正确形态是 `^/(?!index\.html$|404\.html$|assets/).*`，缺 `assets/` 豁免即此坑。修的时候 `BatchSetCdnDomainConfig` 是新增不是替换——写入新规则后要 `DeleteSpecificConfig` 删掉旧 ConfigId，两条并存行为不定；下发后刷 CDN，轮询资源路径到 content-type 与字节数都对才算修好。兄弟域名先查一遍同款规则，漏豁免往往只漏一个站。
