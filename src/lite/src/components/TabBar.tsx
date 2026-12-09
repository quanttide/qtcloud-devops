import type { ReactNode } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { TABS, isTabActive, type TabIcon } from '../routes'

// 线性图标：流程=一列节点加连线、真题=清单、本仓=方盒；当前页着色
const ICONS: Record<TabIcon, ReactNode> = {
  flow: (
    <svg viewBox="0 0 24 24" width="24" height="24" aria-hidden="true">
      <circle cx="9" cy="6" r="2.4" fill="none" stroke="currentColor" strokeWidth="1.7" />
      <circle cx="9" cy="18" r="2.4" fill="none" stroke="currentColor" strokeWidth="1.7" />
      <path
        d="M9 8.4v7.2M11.4 6H15M11.4 18H15"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.7"
        strokeLinecap="round"
      />
    </svg>
  ),
  cases: (
    <svg viewBox="0 0 24 24" width="24" height="24" aria-hidden="true">
      <rect
        x="5"
        y="4.5"
        width="14"
        height="16"
        rx="2"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.7"
      />
      <path
        d="M8.5 9.5h7M8.5 13.5h7M8.5 17h4"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.7"
        strokeLinecap="round"
      />
    </svg>
  ),
  repo: (
    <svg viewBox="0 0 24 24" width="24" height="24" aria-hidden="true">
      <path
        d="M12 3.8 20 8v8l-8 4.2L4 16V8z"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.7"
        strokeLinejoin="round"
      />
      <path d="M4 8l8 4.2 8-4.2M12 12.2V20" fill="none" stroke="currentColor" strokeWidth="1.7" />
    </svg>
  ),
}

// 底部导航（微信式）：图标在上、文字在下，当前页高亮
function TabBar() {
  const { pathname } = useLocation()
  return (
    <nav className="tabBar" aria-label="主导航">
      {TABS.map((tab) => (
        <Link
          key={tab.path}
          to={tab.path}
          className={`tabItem${isTabActive(tab.path, pathname) ? ' active' : ''}`}
          aria-current={isTabActive(tab.path, pathname) ? 'page' : undefined}
        >
          <span className="tabIcon">{ICONS[tab.icon]}</span>
          <span className="tabLabel">{tab.label}</span>
        </Link>
      ))}
    </nav>
  )
}

export default TabBar
