/**
 * 真题版本线的契约：一版一条，倒序（新的在上）。
 *
 * 内容取自 qtgame-onet 的 CHANGELOG 与 git log，字段只回答三件事：
 * 谁把它推出来的、这一版动了什么、发到哪去了。
 */
export type Release = {
  /** 版本号，与 tag 一致 */
  version: string
  /** 这一版是被什么推出来的 */
  trigger: string
  /** 这一版动了什么 */
  change: string
  /** 发到哪 */
  shipped: string
}

export const RELEASES: Release[] = [
  {
    version: 'v0.2.3',
    trigger: '群里第二轮反馈：第三关过不去；有人复刻版的音乐和提示更好',
    change: '抄复刻版的 BGM 与提示音；加「看广告 +15 秒」——改掉了 v0.2.1 定的「广告不动时长」原则',
    shipped: '只发官网（广告位仍在审核，硬闸拦住 TapTap 包）',
  },
  {
    version: 'v0.2.2',
    trigger: '反馈「音乐有点平淡，音效很有感觉」',
    change: 'BGM 重新编曲成四层，音效一行未动、音量仍压在反馈音之下',
    shipped: '官网',
  },
  {
    version: 'v0.2.1',
    trigger: '要让卡关的人有出路，又不想让广告影响通关判定',
    change: '提示/洗牌耗尽后可看广告各 +1；平台开关 window.QT_FLAGS；CI 硬闸',
    shipped: '只发官网——广告位 id 未下来，TapTap 包按硬闸暂不出',
  },
  {
    version: 'v0.2.0',
    trigger: '试玩器实测：单关时长曲线不顺，且缺前期阻力',
    change: '一局三关与冰冻块；时长按实测 90/80/70 收到 75/60/45；玩法试玩器上线',
    shipped: '官网 + TapTap 提审 V-20261208-2',
  },
  {
    version: 'v0.1.1',
    trigger: '界面改过一轮，上架素材作废',
    change: 'CHANGELOG 定版，素材按新界面重出',
    shipped: '官网 + TapTap V-20261208-1',
  },
  {
    version: 'v0.1.0',
    trigger: '单关玩法跑通，准备上架',
    change: '发布改为 tag 触发；补齐素材生成与 H5 包脚本，CI 留存产物',
    shipped: '官网首发 + TapTap 上架',
  },
]

/** 最新一版的版本号 */
export function latestVersion(): string {
  return RELEASES[0].version
}
