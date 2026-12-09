// 路由路径与页签定义：路径字符串只在里出现一次
export const ROUTE_PATHS = {
  flow: '/',
  stage: '/stages/:key',
  cases: '/cases',
  repo: '/repo',
} as const

/** 详情页地址；页签不单列，流程图里点进来 */
export function stagePath(key: string): string {
  return `/stages/${key}`
}

// 底部三个页签（顺序即导航顺序：流程、真题、本仓）
export const TABS = [
  { path: ROUTE_PATHS.flow, label: '流程', icon: 'flow' },
  { path: ROUTE_PATHS.cases, label: '真题', icon: 'cases' },
  { path: ROUTE_PATHS.repo, label: '本仓', icon: 'repo' },
] as const

export type TabIcon = (typeof TABS)[number]['icon']

/**
 * 页签高亮：流程图与阶段详情同属「流程」一栏，
 * 其余页签按路径前缀完全匹配。
 */
export function isTabActive(path: string, pathname: string): boolean {
  if (path === ROUTE_PATHS.flow) {
    return pathname === ROUTE_PATHS.flow || pathname.startsWith('/stages')
  }
  return pathname === path
}
