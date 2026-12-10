import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import AppBar from './components/AppBar'
import Repo from './pages/Repo'
import { ROUTE_PATHS } from './routes'
import './App.css'

// 路由表单独导出，便于测试
export function AppRoutes() {
  return (
    <Routes>
      <Route path={ROUTE_PATHS.home} element={<Repo />} />
      <Route path={ROUTE_PATHS.repo} element={<Repo />} />
      <Route path="*" element={<Navigate to={ROUTE_PATHS.home} replace />} />
    </Routes>
  )
}

// 外壳：顶栏 + 单页内容
function App() {
  return (
    <BrowserRouter>
      <div className="liteApp">
        <AppBar />
        <main className="liteMain">
          <AppRoutes />
        </main>
      </div>
    </BrowserRouter>
  )
}

export default App
