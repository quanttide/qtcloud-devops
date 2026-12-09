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

  it('图上八步齐全，每步一个站，名与规则都在', () => {
    window.history.pushState({}, '', '/')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.station:not(.lane)')).toHaveLength(STAGES.length)
    const names = Array.from(container.querySelectorAll('.station:not(.lane) .name')).map(
      (node) => node.textContent,
    )
    expect(names).toEqual(STAGES.map((stage) => stage.name))
  })

  it('编号 1–8，构建与部署的分岔跟着编 3.1/3.2、6.1/6.2', () => {
    window.history.pushState({}, '', '/')
    const { container } = render(<App />)
    const codes = Array.from(container.querySelectorAll('.station .idx')).map(
      (node) => node.textContent,
    )
    expect(codes).toEqual(['1', '2', '3', '3.1', '3.2', '4', '5', '6', '6.1', '6.2', '7', '8'])
  })

  it('图上不写说明：没有图例与主张句', () => {
    window.history.pushState({}, '', '/')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.legend, .claim')).toHaveLength(0)
  })

  it('构建与部署各分出两条通道：官网与平台包', () => {
    window.history.pushState({}, '', '/')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.station.lane')).toHaveLength(4)
    const lanes = Array.from(container.querySelectorAll('.station.lane .name')).map(
      (node) => node.textContent,
    )
    expect(lanes).toEqual(['官网', '平台包', '官网', '平台包'])
  })

  it('监控一格是虚线卡 + 问号', () => {
    window.history.pushState({}, '', '/')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.station.ghost')).toHaveLength(1)
    expect(container.querySelector('.qglyph')?.textContent).toBe('?')
  })

  it('人在一处过手：光标只出现在平台包那一格', () => {
    window.history.pushState({}, '', '/')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.cursor')).toHaveLength(1)
  })

  it('点节点进阶段详情：规则短语 + 形状 + 两行元信息', () => {
    window.history.pushState({}, '', '/')
    const { container: page } = render(<App />)
    fireEvent.click(page.querySelectorAll('.station')[0])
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
    expect(heads).toEqual(['指标红线越线处理', '关卡通关率余量'])
  })

  it('构建摆的是压缩包结构，不再重复两条通道', () => {
    window.history.pushState({}, '', '/stages/build')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.formChain')).toHaveLength(0)
    expect(container.querySelector('.formSnippet')?.textContent).toContain('qtgame-onet/')
  })

  it('部署摆的是「同一版只发一半」的记录', () => {
    window.history.pushState({}, '', '/stages/deploy')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.formTable')).toHaveLength(0)
    expect(container.querySelector('.formSnippet')?.textContent).toContain('平台包 ⛔')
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

  it('本仓页只有一张命令表，没有自述', () => {
    window.history.pushState({}, '', '/repo')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.formTable tbody tr')).toHaveLength(5)
    expect(container.querySelectorAll('.stageMeta')).toHaveLength(0)
  })

  it('未知路径回图页', () => {
    window.history.pushState({}, '', '/whatever')
    render(<App />)
    expect(window.location.pathname).toBe('/')
  })
})

afterEach(cleanup)
