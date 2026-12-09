import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import '@testing-library/jest-dom/vitest'
import App from './App'
import { STAGES } from './models/stage'

// 外壳冒烟：两个页签、管线图、点进阶段、未知路由回图页
describe('外壳与页签冒烟', () => {
  it('渲染品牌与两个页签', () => {
    window.history.pushState({}, '', '/')
    render(<App />)
    expect(screen.getAllByText('量潮 DevOps').length).toBeGreaterThan(0)
    expect(screen.getByRole('link', { name: /流程/ })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /本仓/ })).toBeInTheDocument()
  })

  it('管线上八步齐全，每步只上一句规则短语', () => {
    window.history.pushState({}, '', '/')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.pipeStep')).toHaveLength(STAGES.length)
    const rules = Array.from(container.querySelectorAll('.pipeRule')).map((node) => node.textContent)
    expect(rules).toEqual(STAGES.map((stage) => stage.rule))
  })

  it('部署在轴上分叉成两条通道', () => {
    window.history.pushState({}, '', '/')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.pipeLanes')).toHaveLength(1)
    const lanes = Array.from(container.querySelectorAll('.laneName')).map((node) => node.textContent)
    expect(lanes).toEqual(['官网', '平台包'])
  })

  it('监控一格是空的：虚线框', () => {
    window.history.pushState({}, '', '/')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.pipeStep--hollow')).toHaveLength(1)
  })

  it('末端一条回流到第一步', () => {
    window.history.pushState({}, '', '/')
    render(<App />)
    expect(screen.getByText('⑧ → ① 群里的反馈就是信号')).toBeInTheDocument()
  })

  it('点节点进阶段详情：规则短语 + 形状 + 两行元信息', () => {
    window.history.pushState({}, '', '/')
    const { container: page } = render(<App />)
    fireEvent.click(page.querySelectorAll('.pipeNode')[0])
    expect(window.location.pathname).toBe('/stages/plan')
    expect(screen.getAllByText(STAGES[0].rule).length).toBeGreaterThan(0)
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

  it('部署摆出两个目标的一行对照', () => {
    window.history.pushState({}, '', '/stages/deploy')
    const { container } = render(<App />)
    const firstCells = Array.from(container.querySelectorAll('.formTable tbody tr')).map(
      (row) => row.querySelector('td')?.textContent,
    )
    expect(firstCells).toEqual(['官网', '平台包'])
  })

  it('阶段详情页也把「流程」页签标为当前页', () => {
    window.history.pushState({}, '', '/stages/monitor')
    const { container } = render(<App />)
    expect(container.querySelector('.tabItem.active')?.textContent).toContain('流程')
  })

  it('未知阶段与未知路径都回图页', () => {
    window.history.pushState({}, '', '/stages/nope')
    render(<App />)
    expect(window.location.pathname).toBe('/')
  })

  it('本仓页把命令摆成表', () => {
    window.history.pushState({}, '', '/repo')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.formTable tbody tr')).toHaveLength(5)
  })

  it('未知路径回图页', () => {
    window.history.pushState({}, '', '/whatever')
    render(<App />)
    expect(window.location.pathname).toBe('/')
  })
})

afterEach(cleanup)
