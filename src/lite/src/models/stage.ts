/**
 * 八阶段的契约：一阶段一个节点，写这一步的规则，不写某个仓的经过。
 *
 * 阶段名与顺序取 handbook 的八阶段口径（规划→编码→构建→测试→发布→部署→运维→监控）。
 * 文案口径照 lite.code.cloud：名词用正式叫法，解释写成人话，不写口号、不用口语。
 * 三套流程共用这条轴，差别只在每步的规则与通道（见文末 INSTANCES）。
 */
export type Form =
  | { kind: 'table'; title?: string; head: string[]; rows: string[][] }
  | { kind: 'chain'; title?: string; nodes: string[] }
  | { kind: 'snippet'; title?: string; text: string }

/** 多出口阶段在图上分出去的通道 */
export type Lane = {
  /** 通道名，如「官网」「平台包」 */
  name: string
  /** 这条通道怎么成、或多久生效 */
  how: string
  /** 准入：满足什么才算数 */
  gate: string
  /** 先后或形态还没定：图上画虚线卡加问号 */
  pending?: boolean
}

/**
 * 一套流程实例：共用八阶段这条轴，只换每一步的规则与通道。
 * 产品、游戏、文档三套流程的差别都在这里，不在轴上。
 */
export type Instance = {
  key: string
  name: string
  /** 与轴上默认规则不同的步骤 */
  rules?: Partial<Record<string, string>>
  /** 这一步分出去的通道；没写的步骤就是单出口 */
  lanes?: Partial<Record<string, Lane[]>>
  /** 这一步产出什么；没写就不展示（不拿别的实例顶数） */
  outputs?: Partial<Record<string, string[]>>
  /** 这一步怎么算做完；没写就不展示 */
  done?: Partial<Record<string, string>>
}

export type Stage = {
  key: string
  /** 阶段中文名 */
  name: string
  /** 阶段英文，阶段名旁边那行小字 */
  en: string
  /** 规则短语：图上节点里就是这一行 */
  rule: string
  /** 规则摆出来的形状，一步一块 */
  forms: Form[]
  /** 这一步产出什么 */
  outputs: string[]
  /** 怎么算做完 */
  done: string
}

export const STAGES: Stage[] = [
  {
    key: 'plan',
    name: '规划',
    en: 'plan',
    rule: '把群里的反馈整理成本版改动清单',
    forms: [
      {
        kind: 'snippet',
        title: '版本说明的段落结构',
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
    outputs: ['版本说明的段落', '现状表'],
    done: '能指出这一版回的是哪一条反馈',
  },
  {
    key: 'code',
    name: '编码',
    en: 'code',
    rule: '运行时只保留一个入口文件',
    forms: [
      {
        kind: 'table',
        head: ['东西', '位置', '是否进入运行时'],
        rows: [
          ['整局游戏', 'src/index.html', '是，唯一入口'],
          ['素材与打包脚本', 'scripts/', '否'],
          ['playwright-core', 'devDependencies', '否'],
          ['打包器', '未引入', '需要时先确认'],
        ],
      },
    ],
    outputs: ['一个入口文件'],
    done: '双击入口文件即可运行，控制台无报错',
  },
  {
    key: 'build',
    name: '构建',
    en: 'build',
    rule: '同一份源码产出两种交付物',
    forms: [
      {
        kind: 'snippet',
        title: '压缩包结构（平台要求）',
        text: `qtgame-onet-taptap-v0.2.0.zip
└── qtgame-onet/
    └── index.html   ← 第一层`,
      },
    ],
    outputs: ['入口文件', '平台包（压缩包）'],
    done: '从干净检出执行安装与脚本即可得到两种交付物，无需手工改动',
  },
  {
    key: 'test',
    name: '测试',
    en: 'test',
    rule: '先写验收红线，再调参数',
    forms: [
      {
        kind: 'table',
        title: '验收红线（普通水平）',
        head: ['指标', '红线', '越线处理'],
        rows: [
          ['三关通关率', '快手 ≥ 60%', '退出码 1'],
          ['末关余量', '逐关递减，末关 ≤ 50%', '退出码 1'],
          ['找一对的查看次数', '接近 1 说明过易', '调整难度'],
          ['提示与洗牌消耗', '不应每局用尽', '难度偏高'],
        ],
      },
      {
        kind: 'table',
        title: 'v0.2.0 实测',
        head: ['关卡', '通关率', '余量'],
        rows: [
          ['L1', '100%', '68%'],
          ['L2', '100%', '57%'],
          ['L3', '67%', '44%'],
        ],
      },
    ],
    outputs: ['红线函数', '三个水平机器人的实测数字'],
    done: '改参数前后各运行一次，数字变化可以说明原因',
  },
  {
    key: 'release',
    name: '发布',
    en: 'release',
    rule: '打一次标签产出全部交付物',
    forms: [
      { kind: 'chain', title: '官网任务', nodes: ['推送版本标签', '构建', '官网产物'] },
      {
        kind: 'chain',
        title: '平台任务',
        nodes: ['推送版本标签', '素材核对', '打压缩包', '包与素材留存'],
      },
    ],
    outputs: ['版本标签', '产物与素材（留存 90 天）', '版本说明定版'],
    done: '从打标签到取得产物全自动，中间没有手工上传',
  },
  {
    key: 'deploy',
    name: '部署',
    en: 'deploy',
    rule: '官网与平台各走一条上线通道',
    forms: [
      {
        kind: 'snippet',
        title: '同一版可以只发一半',
        text: `v0.2.1  官网 ✅   平台包 ⛔ 广告标识未下发
v0.2.3  官网 ✅   平台包 ⛔ 同上
v0.2.0  官网 ✅   平台包 ✅ 提审通过`,
      },
    ],
    outputs: ['官网目录下的 index.html 与静态资源', '缓存刷新', '提审用的包与素材'],
    done: '两个通道各自能单独回答「这一版上没上」',
  },
  {
    key: 'operate',
    name: '运维',
    en: 'operate',
    rule: '证书与回源自动维护',
    forms: [
      {
        kind: 'table',
        head: ['自动维护项', '由谁执行', '失效后果'],
        rows: [
          ['证书续期与子域重新绑定', '本机续期脚本（acme.sh）', '证书过期，全站无法访问'],
          ['私有桶回源', '内容分发网络的回源角色', '403，页面空白'],
          ['发版入口', '只有版本标签', '推送主分支不上线，容易误判'],
        ],
      },
    ],
    outputs: ['可访问的站点', '自动续期的证书'],
    done: '连续几版无人登录控制台，站点与证书仍正常',
  },
  {
    key: 'monitor',
    name: '监控',
    en: 'monitor',
    rule: '发布关口已设，线上指标未建',
    forms: [
      {
        kind: 'table',
        head: ['缺什么', '由谁拦截', '结果'],
        rows: [
          ['广告标识', '平台任务第一步', '流程失败，不产出包'],
          ['压缩包结构（根下单一目录）', '包体自检', '流程失败'],
          ['开关与标识是否写入', '包体自检', '流程失败'],
          ['访问量 / 错误率', '无人', '尚未建立'],
        ],
      },
    ],
    outputs: ['发布关口', '包体自检'],
    done: '去掉一个密钥，流程确实失败',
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

/**
 * 三套流程实例。共用八阶段，通道与规则按实例写，事实来源：
 *   游戏——qtgame-onet 的发布链路（官网与 TapTap 包）；
 *   产品——发布操作指南（GitHub Release 制品 → 官网 / FlatPark / Snap / Windows / Mac）；
 *   文档——MyST 站点发布（仓库 Pages 与文档桶子路径）。
 */
export const INSTANCES: Instance[] = [
  {
    key: 'game',
    name: '游戏',
    lanes: {
      build: [
        { name: '官网', how: '源码直接上线', gate: '文件改名为 index.html' },
        {
          name: '平台包',
          how: '脚本打成压缩包',
          gate: '包内只有一个目录 · 入口文件在第一层',
        },
      ],
      deploy: [
        { name: '官网', how: '秒级生效', gate: '入口文件不缓存 · 未知路径回首页' },
        {
          name: '平台包',
          how: '以天计，等审核',
          gate: '压缩包结构符合要求 · 广告标识已写入 · 提审版本号已登记',
        },
      ],
    },
  },
  {
    key: 'product',
    name: '产品',
    rules: {
      build: '不再重新编译，采用已发布的制品',
      release: '打一次标签产出可下载的制品',
      deploy: '同一制品按渠道分别递进',
    },
    lanes: {
      build: [
        { name: '制品', how: '由发布阶段产出', gate: '下载地址公开 · 校验和可对 · 命名稳定' },
      ],
      deploy: [
        { name: '官网', how: '自主发布，即时生效', gate: '无外部审核' },
        { name: 'FlatPark', how: '每个里程碑提交', gate: '人工审一遍，最慢' },
        { name: 'Snap', how: 'edge 先上，stable 由人晋升', gate: '机器审核' },
        { name: 'Windows', how: '先后未定', gate: '排期未定', pending: true },
        { name: 'Mac', how: '先后未定', gate: '排期未定', pending: true },
      ],
    },
    outputs: {
      build: ['已发布的制品（下载地址、校验和、命名）'],
      release: ['版本标签', '制品下载地址与校验和'],
      deploy: ['计划文件：每渠道 from → to 与门禁结论', '渠道状态记录'],
    },
    done: {
      build: '制品能下载，校验和与声明一致',
      release: '下载地址公开、校验和可对、命名稳定',
      deploy: '每个渠道都能说出这一版处在哪个状态',
    },
  },
  {
    key: 'docs',
    name: '文档',
    rules: {
      build: '把文档编译成静态站点',
      release: '推送主分支即产出站点',
      test: '构建通过且目录已注册',
      deploy: '站点发到仓库 Pages 与文档桶',
      operate: '证书与缓存由平台托管',
      monitor: '构建校验已设，线上指标未建',
    },
    lanes: {
      build: [
        { name: '站点产物', how: 'MyST 编译', gate: '产物在 _build/html · 入口 index.html 存在' },
      ],
      deploy: [
        { name: '仓库 Pages', how: '推送主分支自动发布', gate: '构建立即生效，无外部审核' },
        {
          name: '文档站子路径',
          how: '上传到文档桶的一段路径',
          gate: '目录前缀固定 · 缓存 5 分钟',
        },
      ],
    },
    outputs: {
      build: ['静态站点产物（_build/html）'],
      test: ['构建通过的站点产物'],
      release: ['主分支上的文档提交'],
      deploy: ['仓库 Pages 上的站点', '文档桶内的站点目录'],
      operate: ['由平台续期的证书与目录缓存'],
      monitor: ['构建产物校验'],
    },
    done: {
      build: '产物里有 index.html',
      test: '构建通过且目录已在目录表中注册',
      release: '推送主分支后站点内容随之更新',
      deploy: '两个地址打开都是这一版',
      operate: '站点与证书无需人工介入',
      monitor: '拿掉一次构建，流程确实失败',
    },
  },
]

/** 按 key 取实例；取不到回落到游戏 */
export function getInstance(key: string | undefined): Instance {
  return INSTANCES.find((item) => item.key === key) ?? INSTANCES[0]
}

/** 某个实例在某一步的规则：实例覆盖优先 */
export function ruleOf(instance: Instance, stage: Stage): string {
  return instance.rules?.[stage.key] ?? stage.rule
}

/** 某个实例在某一步的通道；没有就是单出口 */
export function lanesOf(instance: Instance, stage: Stage): Lane[] {
  return instance.lanes?.[stage.key] ?? []
}

/** 某个实例在某一步的产出：没写就是空，不拿别的实例顶数 */
export function outputsOf(instance: Instance, stage: Stage): string[] {
  return instance.outputs?.[stage.key] ?? (instance.key === 'game' ? stage.outputs : [])
}

/** 某个实例在某一步的完成判据：没写就是空 */
export function doneOf(instance: Instance, stage: Stage): string {
  return instance.done?.[stage.key] ?? (instance.key === 'game' ? stage.done : '')
}
