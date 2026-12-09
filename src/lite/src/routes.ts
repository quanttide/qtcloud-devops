// 路由路径与页签定义：路径字符串只在里出现一次
export const ROUTE_PATHS = {
  flow: '/',
  stage: '/stages/:key',
  repo: '/repo',
} as const

/** 详情页地址；页签不单列，流程图里点进来 */
export function stagePath(key: string): string {
  return `/stages/${key}`
}

// 底部两个页签：流程（图）/ 本仓
export const TABS = [
  { path: ROUTE_PATHS.flow, label: '流程', icon: 'flow' },
  { path: ROUTE_PATHS.repo, label: '本仓', icon: 'repo' },
] as const

export type TabIcon = (typeof TABS)[number]['icon']

/** 页签高亮：流程图与阶段详情同属「流程」一栏 */
export function isTabActive(path: string, pathname: string): boolean {
  if (path === ROUTE_PATHS.flow) {
    return pathname === ROUTE_PATHS.flow || pathname.startsWith('/stages')
  }
  return pathname === path
}
