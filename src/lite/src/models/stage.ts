/**
 * 八阶段的契约：一阶段一个节点，写的是这一步的规则，不是某个仓的经过。
 *
 * 阶段名与顺序取 handbook 的八阶段口径（规划→编码→构建→测试→发布→部署→运维→监控）。
 * 每条规则的写法是：`rule` 一句话、`acts` 展开成可照着做的条目、`outputs` 留下什么、
 * `gate` 怎么算做完；`evidence` 只放一句例证，用来核这条规则真被走过。
 * 规则从 qtgame-onet 六版实践里读出来，但不写成那个仓的流水账。
 */
export type Stage = {
  key: string
  /** 阶段中文名 */
  name: string
  /** 阶段英文，阶段名旁边那行小字 */
  en: string
  /** 一句话规则：这一步到底做什么 */
  rule: string
  /** 规则的展开，每条都要能照着做 */
  acts: string[]
  /** 这一步必须留下什么 */
  outputs: string[]
  /** 判据：怎么算这一步做完了 */
  gate: string
  /** 一句例证：这条规则在哪一版上走过 */
  evidence: string
}

export const STAGES: Stage[] = [
  {
    key: 'plan',
    name: '规划',
    en: 'plan',
    rule: '把群里的反馈收成本版清单：改什么、不改什么',
    acts: [
      '反馈只认原文：把群里的话原样收着，别转述成「用户希望优化体验」这种没法动手的空话。',
      '一版只回一两条反馈，写进 CHANGELOG 版本段开头，说明这一版回应的是什么。',
      '同时写清不改什么：与这条反馈无关的一律不动，尤其别顺手改玩法规则。',
      '现状表与版本段同步改，别让文档停在上一版。',
    ],
    outputs: ['CHANGELOG 版本段（开头写清回的是哪条反馈）', 'README 的现状表'],
    gate: '一句话说得清「这一版回的是哪条反馈」；说不清就是还没规划完',
    evidence: 'v0.2.3 开头写「群里第二轮反馈：第三关过不去」，这一版就改音乐、提示与续时。',
  },
  {
    key: 'code',
    name: '编码',
    en: 'code',
    rule: '在一个文件里改，动结构先问',
    acts: [
      '运行时只留一个入口文件：CSS 与 JS 内联、零外部依赖；要拆文件先问，不自行引入打包器。',
      '只有打包脚本用的依赖进 devDependencies，不进运行时。',
      '界面一改，下游素材即作废：先定稿再重出素材，不要改一次出一次。',
      '玩法规则（盘面、时长、计分）等于改产品，动之前先说清改的是什么。',
    ],
    outputs: ['唯一运行时文件（一个 index.html）'],
    gate: '双击入口文件就能跑，控制台无报错',
    evidence: '六版下来仍是 src/index.html 一个文件，playwright-core 只躺在 devDependencies。',
  },
  {
    key: 'build',
    name: '构建',
    en: 'build',
    rule: '源文件即制品；第二份交付物由脚本搬运',
    acts: [
      '没有构建步骤的项目就不设构建；有构建的项目，一条 build 命令出全部产物。',
      '第二份交付物（平台包）由脚本从同一份源搬出来，不手工复刻第二份。',
      '平台对包结构的硬要求（根下只能有一个目录、入口在第一层）写进脚本，不靠人肉检查。',
      '产物文件名要么带哈希，要么全站不缓存——不能既用固定名又想长缓存。',
    ],
    outputs: ['运行时文件本身', '<应用>-<平台>-v<版本>.zip'],
    gate: '从干净检出一路装依赖 → 跑脚本 → 出产物，中间不用手改任何文件',
    evidence: 'pack-taptap.mjs 把 index.html 放进一个同名目录再打 zip，结构不合就在 CI 里红。',
  },
  {
    key: 'test',
    name: '测试',
    en: 'test',
    rule: '先立红线，再改参数',
    acts: [
      '判据先落成代码里的红线（通过率、余量、卡盘频率），再动玩法参数。',
      '数字是结论，红线只用来提示该看哪一行；越线让退出码非零。',
      '人眼测主路径三条：正常走通、走不通、重进后状态还在，别只靠自动化。',
      '跑得慢的测试不进 CI，但要有固定入口（如 npm run playtest），别只活在记忆里。',
    ],
    outputs: ['红线函数与跑出来的数字'],
    gate: '改参数前后各跑一次，数字动没动说得出来',
    evidence: 'v0.2.0 先提交「红线校准」再提交「按红线收时长」，75/60/45 秒是这么来的。',
  },
  {
    key: 'release',
    name: '发布',
    en: 'release',
    rule: '打 tag 即发，一条流水线出全部交付物',
    acts: [
      '只认 tag，不接分支推送、不接手动触发：能发出去的内容必须对应一个 tag。',
      '一条流水线出这一版的全部交付物（站点产物 + 平台包），别拆两条、别漏一份。',
      '交付物与上架素材一起留成 CI artifact，提审时不再翻本地临时目录。',
      'CHANGELOG 与 tag 同时定版，正文里的版本号与包名一致。',
    ],
    outputs: ['tag', 'CI artifact（产物 + 素材）', 'CHANGELOG 定版段'],
    gate: '从打 tag 到拿到产物全自动，中间没有手工上传',
    evidence: '推 v* tag，官网产物与 TapTap 包出自同一条 workflow。',
  },
  {
    key: 'deploy',
    name: '部署',
    en: 'deploy',
    rule: '一个入口文件进桶根，固定名一律不缓存',
    acts: [
      '只上传产物，源文件不上；入口文件改成桶根的 index.html。',
      '固定文件名（index.html / 404.html）必须 no-cache；带哈希的资源长缓存。',
      '私有桶不给公网读，只让 CDN 用私有回源角色取。',
      '单页应用要配 404 回落，否则深链直开就是空白。',
    ],
    outputs: ['桶根 index.html 与 404.html', 'CDN 缓存刷新'],
    gate: '换台设备、清掉缓存打开，拿到的是这一版',
    evidence: '上传即改名 + 全站 no-cache，为的就是发版后不拿到旧文件。',
  },
  {
    key: 'operate',
    name: '运维',
    en: 'operate',
    rule: '续期与回源自动跑，线上不手改',
    acts: [
      '证书续期、子域重绑写成脚本定时跑，不靠人记得。',
      '回源与鉴权交给平台角色，不在桶上开公读口子。',
      '线上出问题改代码再发一版，不登控制台直接改文件。',
      '发版入口只有 tag，别再加手动触发的 workflow。',
    ],
    outputs: ['持续可访问的站点', '自动续期并重绑的证书'],
    gate: '连续几版没人动过控制台，站点与证书都还活着',
    evidence: '续期脚本里顺手重绑各子域；push main 不上线。',
  },
  {
    key: 'monitor',
    name: '监控',
    en: 'monitor',
    rule: '先立硬闸，再谈指标',
    acts: [
      '线上还没有监控时，先把「缺了就静默降级」的依赖变成 CI 硬闸（缺 secret 直接失败）。',
      '出包前自检结构必须项：根下单一目录、开关与 id 都注入了，别让静默降级溜上线。',
      '反馈靠人带回规划：群里的话就是监控信号，收到就进下一版清单。',
      '访问量、错误率这些指标是欠的账，别用「有 CI 闸」冒充监控。',
    ],
    outputs: ['CI 硬闸', '包体自检'],
    gate: '抽掉一个 secret，流水线确实红',
    evidence: '缺广告位 id 直接失败，防止静默退回演示位少一份收入。',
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
