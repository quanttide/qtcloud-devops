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
    const rules = Array.from(container.querySelectorAll('.flowStep .flowRule')).map(
      (node) => node.textContent,
    )
    expect(rules).toEqual(STAGES.map((stage) => stage.rule))
  })

  it('点流程图节点进阶段详情：一句话规则 + 形状 + 三行元信息', () => {
    window.history.pushState({}, '', '/')
    const { container: flowPage } = render(<App />)
    fireEvent.click(flowPage.querySelectorAll('.flowCard')[0])
    expect(window.location.pathname).toBe('/stages/plan')
    expect(screen.getAllByText(STAGES[0].rule).length).toBeGreaterThan(0)
    expect(screen.getByText(STAGES[0].gate)).toBeInTheDocument()
    expect(screen.getByText(STAGES[0].evidence)).toBeInTheDocument()
    expect(screen.getByText('1 / 8')).toBeInTheDocument()
  })

  it('规划摆的是版本段的原样片段', () => {
    window.history.pushState({}, '', '/stages/plan')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.formSnippet')).toHaveLength(1)
    expect(container.querySelector('.formSnippet')?.textContent).toContain('### Changed')
  })

  it('测试摆的是两张表：红线与实测', () => {
    window.history.pushState({}, '', '/stages/test')
    const { container } = render(<App />)
    const heads = Array.from(container.querySelectorAll('.formTable thead')).map(
      (node) => node.textContent,
    )
    expect(heads).toEqual(['指标红线越线', '关通关率余量'])
  })

  it('构建摆的是两条链条加一份 zip 结构', () => {
    window.history.pushState({}, '', '/stages/build')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.formChain')).toHaveLength(2)
    expect(container.querySelector('.formSnippet')?.textContent).toContain('qtgame-onet/')
  })

  it('部署详情页摆出两个目标的一行对照', () => {
    window.history.pushState({}, '', '/stages/deploy')
    const { container } = render(<App />)
    const firstCells = Array.from(container.querySelectorAll('.formTable tbody tr')).map(
      (row) => row.querySelector('td')?.textContent,
    )
    expect(firstCells).toEqual(['官网', '平台包'])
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

  it('本仓页把命令摆成表', () => {
    window.history.pushState({}, '', '/repo')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.formTable tbody tr')).toHaveLength(5)
    expect(screen.getByText('npm run build')).toBeInTheDocument()
  })

  it('未知路径回流程页', () => {
    window.history.pushState({}, '', '/whatever')
    render(<App />)
    expect(window.location.pathname).toBe('/')
  })
})

afterEach(cleanup)
