import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import '@testing-library/jest-dom/vitest'
import App from './App'
import { PROJECTS } from './models/project'

const at = (path: string) => window.history.pushState({}, '', path)

// 外壳冒烟：顶栏 + 两个项目的分叉卡
describe('外壳', () => {
  it('渲染顶栏品牌', () => {
    at('/')
    render(<App />)
    expect(screen.getAllByText('量潮DevOps云').length).toBeGreaterThan(0)
  })

  it('根路径与 /repo 都进 Repo', () => {
    at('/repo')
    render(<App />)
    expect(document.querySelector('.projCard')).not.toBeNull()
  })

  it('未知路径回根', () => {
    at('/whatever')
    render(<App />)
    expect(window.location.pathname).toBe('/')
  })
})

describe('项目卡', () => {
  it('两个项目各一张卡', () => {
    at('/')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.projCard')).toHaveLength(PROJECTS.length)
    expect(screen.getByText('量潮连连看')).toBeInTheDocument()
    expect(screen.getByText('量潮模拟经营游戏')).toBeInTheDocument()
  })

  it('仓库是源节点，地址指向 GitHub', () => {
    at('/')
    const { container } = render(<App />)
    const repos = container.querySelectorAll('.nodeRepo')
    expect(repos).toHaveLength(PROJECTS.length)
    repos.forEach((node) => {
      expect(node.getAttribute('href')).toMatch(/^https:\/\/github\.com\/quanttide\//)
    })
  })

  it('边是 Actions 标注，带 vX.Y.Z 触发规则，且不是节点', () => {
    at('/')
    const { container } = render(<App />)
    const edges = container.querySelectorAll('.edge')
    expect(edges).toHaveLength(PROJECTS.length)
    edges.forEach((edge) => {
      expect(edge.textContent).toContain('GitHub Actions 自动处理')
      expect(edge.textContent).toContain('触发：git tag vX.Y.Z')
      expect(edge.querySelector('a')).toBeNull()
    })
  })

  it('官网与 TapTap 是两个独立节点，各带自己的地址', () => {
    at('/')
    const { container } = render(<App />)
    const targets = container.querySelectorAll('.targets')
    expect(targets).toHaveLength(PROJECTS.length)
    targets.forEach((group) => {
      const nodes = group.querySelectorAll('.nodeTarget')
      expect(nodes).toHaveLength(2)
      const roles = Array.from(nodes).map((n) => n.querySelector('.nodeRole')?.textContent)
      expect(roles).toEqual(['官网', 'TapTap'])
    })
  })

  it('TapTap 节点带 App id', () => {
    at('/')
    const { container } = render(<App />)
    const notes = Array.from(container.querySelectorAll('.nodeNote')).map((n) => n.textContent)
    expect(notes).toEqual(['App 1140579', 'App 1104157'])
  })
})

afterEach(cleanup)
