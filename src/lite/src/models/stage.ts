/**
 * 八阶段的契约：一阶段一个节点，规则用形状摆出来，不写成劝人该怎么做的话。
 *
 * 阶段名与顺序取 handbook 的八阶段口径（规划→编码→构建→测试→发布→部署→运维→监控）。
 * 每种规则只挑最贴形状的一种展示：
 *   table   有对照关系的（谁能进运行时、红线、两个目标、硬闸）
 *   chain   有先后搬运关系的（一份源到产物）
 *   snippet 有固定格式的（版本段、目录树）
 */
export type Form =
  | { kind: 'table'; title?: string; head: string[]; rows: string[][] }
  | { kind: 'chain'; title?: string; nodes: string[] }
  | { kind: 'snippet'; title?: string; text: string }

export type Stage = {
  key: string
  /** 阶段中文名 */
  name: string
  /** 阶段英文，阶段名旁边那行小字 */
  en: string
  /** 一句话规则：流程图节点上就是这一句 */
  rule: string
  /** 规则摆出来的形状，一步一到三块 */
  forms: Form[]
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
    forms: [
      {
        kind: 'snippet',
        title: 'CHANGELOG 版本段的形状',
        text: `## v0.2.3

> 群里第二轮反馈：第三关过不去。
> 这一版只动三样：BGM、提示音、续时。
> 盘面、计分、关卡时长都不动。

### Changed
- BGM 换成四和弦音序器
### Added
- 看广告 +15 秒`,
      },
    ],
    outputs: ['CHANGELOG 版本段', 'README 现状表'],
    gate: '说不清回的是哪条反馈 = 没规划完',
    evidence: 'v0.2.3 的引言就是那条反馈原文。',
  },
  {
    key: 'code',
    name: '编码',
    en: 'code',
    rule: '运行时只有一个文件，别的都不许进来',
    forms: [
      {
        kind: 'table',
        head: ['东西', '在哪', '进运行时吗'],
        rows: [
          ['整局游戏', 'src/index.html', '唯一入口'],
          ['素材与打包脚本', 'scripts/', '否'],
          ['playwright-core', 'devDependencies', '否'],
          ['打包器', '没有', '要加先问'],
        ],
      },
    ],
    outputs: ['src/index.html'],
    gate: '双击能玩、控制台无报错',
    evidence: '六版下来仍是一个文件。',
  },
  {
    key: 'build',
    name: '构建',
    en: 'build',
    rule: '一份源，两条搬运线，不手工复刻',
    forms: [
      { kind: 'chain', title: '官网', nodes: ['src/index.html', '改名 index.html', '桶根'] },
      {
        kind: 'chain',
        title: '平台包',
        nodes: ['src/index.html', 'pack-taptap.mjs', 'qtgame-onet/index.html', 'zip'],
      },
      {
        kind: 'snippet',
        title: 'zip 结构（平台硬要求）',
        text: `qtgame-onet-taptap-v0.2.0.zip
└── qtgame-onet/
    └── index.html   ← 第一层`,
      },
    ],
    outputs: ['src/index.html', '<平台包>.zip'],
    gate: '干净检出一路 npm ci → 脚本 → 产物，零手改',
    evidence: '包体结构在 CI 里自检，不合就红。',
  },
  {
    key: 'test',
    name: '测试',
    en: 'test',
    rule: '红线先写进代码，再动参数',
    forms: [
      {
        kind: 'table',
        title: '红线（按普通档机器人）',
        head: ['指标', '红线', '越线'],
        rows: [
          ['三关通关率', '快手中 ≥ 60%', '退出码 1'],
          ['末关余量', '逐关递减，末关 ≤ 50%', '退出码 1'],
          ['每找一对看几眼', '接近 1 = 太容易', '提示改难度'],
          ['提示与洗牌消耗', '3 次不该次次用光', '提示太难'],
        ],
      },
      {
        kind: 'table',
        title: 'v0.2.0 实测',
        head: ['关', '通关率', '余量'],
        rows: [
          ['L1', '100%', '68%'],
          ['L2', '100%', '57%'],
          ['L3', '67%', '44%'],
        ],
      },
    ],
    outputs: ['红线函数 verdict()', '三档机器人的数字'],
    gate: '改参数前后各跑一次，数字动没动说得出来',
    evidence: 'v0.2.0 先「test: 红线校准」再「feat: 按时长收」。',
  },
  {
    key: 'release',
    name: '发布',
    en: 'release',
    rule: '一个 tag 出全部交付物并定版，上不上线不归它管',
    forms: [
      { kind: 'chain', title: '官网 job', nodes: ['push v* tag', 'deploy', '站点产物'] },
      {
        kind: 'chain',
        title: '平台 job',
        nodes: ['push v* tag', '素材核对', 'pack-taptap', 'zip + 素材 → artifact'],
      },
    ],
    outputs: ['tag', 'artifact（产物 + 素材，留 90 天）', 'CHANGELOG 定版段'],
    gate: 'tag 到产物全自动，中间零手工上传',
    evidence: '两条链出自同一条 workflow。',
  },
  {
    key: 'deploy',
    name: '部署',
    en: 'deploy',
    rule: '两个目标各走各的门：官网直上，平台要提审',
    forms: [
      {
        kind: 'table',
        head: ['目标', '怎么上线', '门'],
        rows: [
          ['官网', '上传桶根 → 刷 CDN，秒级生效', '入口 no-cache + 静态托管把未知路径回 index.html'],
          ['平台包', '交提审，审核通过才上线（在途不改代码）', '包结构合规 + 真实 id 已注入 + 版本号登记'],
        ],
      },
      {
        kind: 'snippet',
        title: '允许不同步：同一版只发一半',
        text: `v0.2.1  官网 ✅   平台包 ⛔ 广告位 id 未下
v0.2.3  官网 ✅   平台包 ⛔ 同上
v0.2.0  官网 ✅   平台包 ✅ 提审通过`,
      },
    ],
    outputs: ['桶根 index.html 与 assets/', 'CDN 缓存刷新', '提审用的 zip 与素材'],
    gate: '两个目标各自能单独回答「这一版上没上」',
    evidence: 'v0.2.3 只发官网，包押到广告位 id 下来。',
  },
  {
    key: 'operate',
    name: '运维',
    en: 'operate',
    rule: '该自动的都自动，线上不手改',
    forms: [
      {
        kind: 'table',
        head: ['自动跑的', '谁跑', '坏了会怎样'],
        rows: [
          ['证书续期 + 子域重绑', '本机 acme.sh 续期脚本', '证书过期，全站打不开'],
          ['回源取私有桶', 'CDN 私有回源角色', '403，白屏'],
          ['发版入口', '只有 tag', 'push main 不上线，易误判'],
        ],
      },
    ],
    outputs: ['可访问的站点', '自动续期的证书'],
    gate: '连续几版没人动控制台，站点与证书都还活着',
    evidence: '续期脚本里顺手重绑各子域。',
  },
  {
    key: 'monitor',
    name: '监控',
    en: 'monitor',
    rule: '先立硬闸，再谈指标',
    forms: [
      {
        kind: 'table',
        head: ['缺什么', '谁拦', '结果'],
        rows: [
          ['广告位 id secret', '平台 job 第一步', '流水线红，不出包'],
          ['包结构（根下单一目录）', '包体自检', '流水线红'],
          ['开关与 id 注入', '包体自检', '流水线红'],
          ['访问量 / 错误率', '无人', '空着'],
        ],
      },
    ],
    outputs: ['CI 硬闸', '包体自检'],
    gate: '抽掉一个 secret，流水线确实红',
    evidence: '缺广告位 id 直接失败，防静默退回演示位。',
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
