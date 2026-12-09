/**
 * 八阶段的契约：一阶段一个节点，字段固定。
 *
 * 阶段名与顺序取 handbook 的八阶段口径（规划→编码→构建→测试→发布→部署→运维→监控）。
 * 内容取自 qtgame-onet 这道真题的实际做法，不是通用建议：
 * 每一版都回源到那个仓的 README、CHANGELOG 与 .github/workflows。
 * 缺口写在 gap 里，宁可空着也不填「应该做」的话。
 */
export type Stage = {
  key: string
  /** 阶段中文名 */
  name: string
  /** 阶段英文，阶段名下面那行小字 */
  en: string
  /** 一句话：这一步解决什么 */
  gist: string
  /** 流程图节点上的一行：qtgame-onet 这一步的一句话实况 */
  oneLine: string
  /** 详情页的主体：qtgame-onet 这一步实际怎么做的 */
  onet: string
  /** 这一步留下的东西 */
  outputs: string[]
  /** 跑这一步靠什么 */
  tools: string[]
  /** 现状缺口；没有缺口就不写 */
  gap?: string
}

export const STAGES: Stage[] = [
  {
    key: 'plan',
    name: '规划',
    en: 'plan',
    gist: '定这一版改什么、不改什么',
    oneLine: '群里说第三关过不去，就定这一版改这个',
    onet:
      '没有独立路线图文件，规划活在 README 的「当前状态」表里：哪块可玩、哪块审核中，一眼看完。新版的范围从群里反馈里挑——「第三关过不去」「音乐和提示都比复刻版差」；v0.2.3 因此抄复刻版的音乐与提示，并把「广告不动时长」这条旧原则改成「看广告续 15 秒」。',
    outputs: ['CHANGELOG 的版本段落（开头写明这一版回应了什么反馈）', 'README「当前状态」表'],
    tools: ['人判断，没有 CLI'],
    gap: '没有路线图文件，规划与现状挤在同一个表里；项目小才转得动，事一多就散。',
  },
  {
    key: 'code',
    name: '编码',
    en: 'code',
    gist: '在一个文件里改，别顺手改结构',
    oneLine: '整局一个 index.html，零依赖、不拆文件',
    onet:
      '整局游戏只放在 src/index.html 一个文件里，CSS 与 JS 内联，零外部依赖。拆文件要先问，不自行引入打包器。另一条约定是：界面一改，docs/intro 的截图与录屏就作废，先定稿再重出素材，然后才提审。',
    outputs: ['src/index.html（唯一运行时产物）'],
    tools: ['编辑器即可；package.json 里的 playwright-core 只给素材脚本用，不进运行时'],
  },
  {
    key: 'build',
    name: '构建',
    en: 'build',
    gist: '制品从哪来，能不能一次出两个',
    oneLine: '不打包：源文件就是制品',
    onet:
      '没有构建步骤，双击 index.html 就能玩。TapTap 包只是搬运：scripts/pack-taptap.mjs 把 src/index.html 放进 qtgame-onet/ 再打 zip，zip 根下只能有一个文件夹、index.html 在第一层——这是平台硬要求。',
    outputs: ['src/index.html', 'qtgame-onet-taptap-v<版本>.zip'],
    tools: ['node scripts/pack-taptap.mjs <版本>', 'npm ci（只为装打包脚本的依赖）'],
  },
  {
    key: 'test',
    name: '测试',
    en: 'test',
    gist: '拿数字说话，红线只提示看哪一行',
    oneLine: '机器人打真局，出通关率与过关余量',
    onet:
      'tests/playtest.mjs 让三个水平的机器人（快手 0.12 秒、普通 0.35 秒、慢手 0.70 秒）打真游戏，出通关率、过关余量、每找一对看几眼、冰冻额外点击、卡盘频率；末尾 verdict() 的红线是团队自己拍的下限，越线退出码 1。v0.2.0 先提交「红线校准」再提交「按红线收时长」——先立标准再改玩法，时长从 90/80/70 收到 75/60/45。',
    outputs: ['通关率、过关余量等数字（跑出来的，不落文件）'],
    tools: ['npm run playtest', 'node tests/playtest.mjs --persona 普通 --json'],
    gap: '试玩器不进 CI——一轮约 20 分钟，只在本地手动跑；CI 只核对素材规格与包体结构。',
  },
  {
    key: 'release',
    name: '发布',
    en: 'release',
    gist: '打一个 tag，出一条流水线',
    oneLine: '推 v* tag，一条流水线出官网与 TapTap 包',
    onet:
      '发布即打 tag（v*），不认分支推送、不接手动触发：能发出去的内容必须对应一个 tag。同一条 workflow 出两样东西——官网产物与 TapTap 包，素材和 zip 一起留成 Actions artifact（留存 90 天），提审时不用再翻本地临时目录。CHANGELOG 同时定版。',
    outputs: ['tag v0.2.3', 'CHANGELOG 定版段落', 'CI artifact：上架素材 + zip'],
    tools: ['git tag v0.2.3 && git push origin v0.2.3'],
    gap: '发布没有预检查（dry-run）；发错了只能再打一个 tag 覆盖。',
  },
  {
    key: 'deploy',
    name: '部署',
    en: 'deploy',
    gist: '东西落到哪、缓存怎么定',
    oneLine: '一个文件传成桶根 index.html，再刷 CDN',
    onet:
      'CI 用 ossutil 把 src/index.html 上传为桶根的 index.html（私有桶 + 静态网站托管），再刷 CDN 目录缓存。固定文件名没有哈希指纹，所以全站 no-cache——否则发版后浏览器和 CDN 还会拿到旧文件。桶、CDN 私有回源、证书、DNS 是首次上线时手工配好的，仓库里没有 IaC。',
    outputs: ['桶根 index.html + CDN 刷新生效'],
    tools: ['manyuanrong/setup-ossutil', 'aliyun-python-sdk-cdn'],
    gap: '桶、CDN、证书、DNS 是控制台与脚本手工配的，没有 terraform 可重放。',
  },
  {
    key: 'operate',
    name: '运维',
    en: 'operate',
    gist: '让这条链路自己活着',
    oneLine: '私有桶靠 CDN 私有回源取文件，证书续期自动重绑',
    onet:
      '私有桶不给公网读，全靠 CDN 的私有回源角色取文件；游戏子域的泛域名证书由本机 acme.sh 签发，续期脚本里顺手重绑各个 game 子域；发版只认 tag，push main 不上线，别再加手动触发的 workflow。',
    outputs: ['持续可访问的官网', '自动续期并重绑的证书'],
    tools: ['acme.sh（本机）', 'GitHub Actions concurrency（同一 tag 组内互斥取消）'],
    gap: '证书续期跑在本机脚本上，那台机器不在就断；没有异地或托管的替代。',
  },
  {
    key: 'monitor',
    name: '监控',
    en: 'monitor',
    gist: '谁在看着线上，坏了怎么知道',
    oneLine: '没建；只有发布闸和群里反馈',
    onet:
      '站点没有访问量、错误率一类的监控。现存的只有发布闸：TapTap job 缺广告位 secret 直接失败（防止静默退回演示位少收入），包体自检核对 zip 结构与广告注入。玩法好不好玩靠本地试玩器与群里反馈。',
    outputs: ['CI 硬闸与包体自检（向前拦，不朝后看）'],
    tools: ['GitHub Actions 的失败即中止'],
    gap: '整段是空的：线上出问题靠人发现，反馈回路是人把话带回去，不是指标触发。',
  },
]

/** 按 key 取阶段；取不到返回 undefined，由页面决定回退到哪 */
export function getStage(key: string): Stage | undefined {
  return STAGES.find((stage) => stage.key === key)
}

/** 阶段序号从 1 开始，取不到返回 0 */
export function stageIndex(key: string): number {
  return STAGES.findIndex((stage) => stage.key === key) + 1
}
