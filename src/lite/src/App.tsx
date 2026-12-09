import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import AppBar from './components/AppBar'
import ScopeSwitch from './components/ScopeSwitch'
import TabBar from './components/TabBar'
import Flow from './pages/Flow'
import Stage from './pages/Stage'
import Repo from './pages/Repo'
import { ROUTE_PATHS, flowPath } from './routes'
import './App.css'

// 路由表单独导出，便于测试
export function AppRoutes() {
  return (
    <Routes>
      <Route path={ROUTE_PATHS.home} element={<Navigate to={flowPath('game')} replace />} />
      <Route path={ROUTE_PATHS.flow} element={<Flow />} />
      <Route path={ROUTE_PATHS.stage} element={<Stage />} />
      <Route path={ROUTE_PATHS.repo} element={<Repo />} />
      <Route path="*" element={<Navigate to={flowPath('game')} replace />} />
    </Routes>
  )
}

// 外壳：微信式顶栏 + 实例切换 + 底部两页签
function App() {
  return (
    <BrowserRouter>
      <div className="liteApp">
        <AppBar />
        <ScopeSwitch />
        <main className="liteMain">
          <AppRoutes />
        </main>
        <TabBar />
      </div>
    </BrowserRouter>
  )
}

export default App
