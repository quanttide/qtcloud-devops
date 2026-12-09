/**
 * 八阶段的契约：一阶段一个节点，写这一步的规则，不写某个仓的经过。
 *
 * 阶段名与顺序取 handbook 的八阶段口径（规划→编码→构建→测试→发布→部署→运维→监控）。
 * 文案口径照 lite.code.cloud：名词用正式叫法，解释写成人话，不写口号、不用口语。
 * 构建与部署都是多出口：同一个阶段落两种交付物，所以带 `lanes`，图上分岔。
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
}

export type Stage = {
  key: string
  /** 阶段中文名 */
  name: string
  /** 阶段英文，阶段名旁边那行小字 */
  en: string
  /** 规则短语：图上节点里就是这一行 */
  rule: string
  /** 分岔：多出口的阶段才有 */
  lanes?: Lane[]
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
    lanes: [
      { name: '官网', how: '源码直接上线', gate: '文件改名为 index.html' },
      {
        name: '平台包',
        how: '脚本打成压缩包',
        gate: '包内只有一个目录 · 入口文件在第一层',
      },
    ],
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
    lanes: [
      {
        name: '官网',
        how: '秒级生效',
        gate: '入口文件不缓存 · 未知路径回首页',
      },
      {
        name: '平台包',
        how: '以天计，等审核',
        gate: '压缩包结构符合要求 · 广告标识已写入 · 提审版本号已登记',
      },
    ],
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
