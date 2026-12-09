import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import '@testing-library/jest-dom/vitest'
import App from './App'
import { STAGES } from './models/stage'
import { RELEASES, latestVersion } from './models/release'

// 外壳冒烟：三页签、流程图规则、点进详情、三页都渲染、未知路由回流程页
describe('外壳与页签冒烟', () => {
  it('渲染品牌与三页签', () => {
    window.history.pushState({}, '', '/')
    render(<App />)
    expect(screen.getAllByText('量潮 DevOps').length).toBeGreaterThan(0)
    expect(screen.getByRole('link', { name: /流程/ })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /真题/ })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /本仓/ })).toBeInTheDocument()
  })

  it('流程图节点数与阶段数据一致，每步只上一句规则', () => {
    window.history.pushState({}, '', '/')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.flowStep')).toHaveLength(STAGES.length)
    const rules = Array.from(container.querySelectorAll('.flowRule')).map((node) => node.textContent)
    expect(rules).toEqual(STAGES.map((stage) => stage.rule))
  })

  it('点流程图节点进阶段详情，规则与判据都在', () => {
    window.history.pushState({}, '', '/')
    render(<App />)
    fireEvent.click(screen.getByRole('link', { name: new RegExp(STAGES[0].name) }))
    expect(window.location.pathname).toBe('/stages/plan')
    expect(screen.getByText(STAGES[0].acts[0])).toBeInTheDocument()
    expect(screen.getByText(STAGES[0].gate)).toBeInTheDocument()
    expect(screen.getByText(STAGES[0].evidence)).toBeInTheDocument()
    expect(screen.getByText(/第 1 \/ 8 步/)).toBeInTheDocument()
  })

  it('部署详情页把两个交付目标都列出来', () => {
    window.history.pushState({}, '', '/stages/deploy')
    const { container } = render(<App />)
    const names = Array.from(container.querySelectorAll('.targetName')).map((node) => node.textContent)
    expect(names).toEqual(['官网', '平台包'])
  })

  it('阶段详情页也把「流程」页签标为当前页', () => {
    window.history.pushState({}, '', '/stages/test')
    const { container } = render(<App />)
    const active = container.querySelector('.tabItem.active')
    expect(active?.textContent).toContain('流程')
  })

  it('未知阶段回流程页', () => {
    window.history.pushState({}, '', '/stages/nope')
    render(<App />)
    expect(window.location.pathname).toBe('/')
  })

  it('真题页六版齐全，最新在第一条', () => {
    window.history.pushState({}, '', '/cases')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.release')).toHaveLength(RELEASES.length)
    const versions = Array.from(container.querySelectorAll('.releaseVersion')).map(
      (node) => node.textContent,
    )
    expect(versions[0]).toBe(latestVersion())
  })

  it('本仓页列出命令', () => {
    window.history.pushState({}, '', '/repo')
    render(<App />)
    expect(screen.getByText('npm run build')).toBeInTheDocument()
  })

  it('未知路径回流程页', () => {
    window.history.pushState({}, '', '/whatever')
    render(<App />)
    expect(window.location.pathname).toBe('/')
  })
})

afterEach(cleanup)
