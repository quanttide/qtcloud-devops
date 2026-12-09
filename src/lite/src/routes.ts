// 路由路径与页签定义：路径字符串只在这里出现一次
export const ROUTE_PATHS = {
  flow: '/p/:scope',
  stage: '/p/:scope/stages/:key',
  repo: '/repo',
  home: '/',
} as const

/** 某个实例的流程图 */
export function flowPath(scope: string): string {
  return `/p/${scope}`
}

/** 某个实例里某一步的详情 */
export function stagePath(scope: string, key: string): string {
  return `/p/${scope}/stages/${key}`
}

/** 从路径里取实例 key；不在实例路径上返回空串 */
export function scopeOf(pathname: string): string {
  const matched = /^\/p\/([^/]+)/.exec(pathname)
  return matched ? matched[1] : ''
}

// 底部两个页签：流程（图）/ 本仓
export const TABS = [
  { path: ROUTE_PATHS.flow, label: '流程', icon: 'flow' },
  { path: ROUTE_PATHS.repo, label: '本仓', icon: 'repo' },
] as const

export type TabIcon = (typeof TABS)[number]['icon']

/** 页签高亮：流程图与阶段详情同属「流程」一栏 */
export function isTabActive(path: string, pathname: string): boolean {
  if (path === ROUTE_PATHS.flow) return pathname.startsWith('/p/')
  return pathname === path
}

/** 页签要跳去的地方：在哪个实例里就留在哪个实例 */
export function tabHref(path: string, pathname: string): string {
  if (path === ROUTE_PATHS.flow) return flowPath(scopeOf(pathname) || 'game')
  return path
}
