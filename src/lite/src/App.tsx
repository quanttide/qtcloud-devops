import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import AppBar from './components/AppBar'
import TabBar from './components/TabBar'
import Flow from './pages/Flow'
import Stage from './pages/Stage'
import Cases from './pages/Cases'
import Repo from './pages/Repo'
import { ROUTE_PATHS } from './routes'
import './App.css'

// 路由表单独导出，便于测试
export function AppRoutes() {
  return (
    <Routes>
      <Route path={ROUTE_PATHS.flow} element={<Flow />} />
      <Route path={ROUTE_PATHS.stage} element={<Stage />} />
      <Route path={ROUTE_PATHS.cases} element={<Cases />} />
      <Route path={ROUTE_PATHS.repo} element={<Repo />} />
      <Route path="*" element={<Navigate to={ROUTE_PATHS.flow} replace />} />
    </Routes>
  )
}

// 外壳：微信式顶栏 + 底部三页签（流程 / 真题 / 本仓）
function App() {
  return (
    <BrowserRouter>
      <div className="liteApp">
        <AppBar />
        <main className="liteMain">
          <AppRoutes />
        </main>
        <TabBar />
      </div>
    </BrowserRouter>
  )
}

export default App
