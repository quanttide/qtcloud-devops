import { useNavigate, useLocation } from 'react-router-dom'
import { INSTANCES } from '../models/stage'
import { flowPath, scopeOf } from '../routes'

// 三套流程共用一条轴，切换只换通道：产品 / 游戏 / 文档
function ScopeSwitch() {
  const navigate = useNavigate()
  const { pathname } = useLocation()
  const current = scopeOf(pathname) || 'game'

  return (
    <nav className="scopeBar" aria-label="流程实例">
      {INSTANCES.map((instance) => (
        <button
          key={instance.key}
          type="button"
          className={`scopeItem${instance.key === current ? ' current' : ''}`}
          aria-current={instance.key === current ? 'true' : undefined}
          onClick={() => navigate(flowPath(instance.key))}
        >
          {instance.name}
        </button>
      ))}
    </nav>
  )
}

export default ScopeSwitch
