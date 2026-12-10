/**
 * 项目上线节点的契约：仓库是源，GitHub Actions 是边（自动处理），
 * 官网与 TapTap 是边上分出去的两个独立节点——分叉，不是串联。
 *
 * 数据只放节点的原始地址（仓库）与上线地址（官网、商店）；
 * 状态不进这里，节点活不活得起来看链接自己。
 */

/** 一个上线目标：官网或商店，独立生效 */
export type Target = {
  /** 节点名，如「官网」「TapTap」 */
  label: string
  /** 节点地址 */
  url: string
  /** 节点下的小字，如商店的 App id */
  note?: string
}

/** 一个项目：一条从仓库分叉到各上线目标的边 */
export type Project = {
  key: string
  /** 项目名，卡头主标题 */
  name: string
  /** 仓库名，卡头副标题 */
  repo: string
  /** 仓库地址（原始信息） */
  url: string
  /** 分出去的上线目标（上线信息），各自独立 */
  targets: Target[]
}

/** 边本身：GitHub Actions 自动处理（不是节点） */
export const EDGE = 'GitHub Actions 自动处理'

/** 边的触发规则：tag 创建（vX.Y.Z）这个事件触发 CI */
export const TRIGGER = 'tag 创建（vX.Y.Z）'

export const PROJECTS: Project[] = [
  {
    key: 'onet',
    name: '量潮连连看',
    repo: 'qtgame-onet',
    url: 'https://github.com/quanttide/qtgame-onet',
    targets: [
      { label: '官网', url: 'https://onet.game.quanttide.com/' },
      { label: 'TapTap', url: 'https://www.taptap.cn/app/1140579', note: 'App 1140579' },
    ],
  },
  {
    key: 'tycoon',
    name: '量潮模拟经营游戏',
    repo: 'qtgame-tycoon',
    url: 'https://github.com/quanttide/qtgame-tycoon',
    targets: [
      { label: '官网', url: 'https://tycoon.game.quanttide.com/' },
      { label: 'TapTap', url: 'https://www.taptap.cn/app/1104157', note: 'App 1104157' },
    ],
  },
]
