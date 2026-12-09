import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import '@testing-library/jest-dom/vitest'
import App from './App'
import { STAGES } from './models/stage'

const at = (path: string) => window.history.pushState({}, '', path)

// 外壳冒烟：两个页签、三个实例、管线图、点进阶段、回退
describe('外壳', () => {
  it('渲染品牌、三个实例与两个页签', () => {
    at('/p/game')
    render(<App />)
    expect(screen.getAllByText('量潮DevOps云').length).toBeGreaterThan(0)
    expect(screen.getByRole('button', { name: '游戏' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '产品' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '文档' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /流程/ })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /本仓/ })).toBeInTheDocument()
  })

  it('根路径进游戏那套', () => {
    at('/')
    render(<App />)
    expect(window.location.pathname).toBe('/p/game')
  })

  it('切到产品那套就展开产品的通道', () => {
    at('/p/game')
    render(<App />)
    fireEvent.click(screen.getByRole('button', { name: '产品' }))
    expect(window.location.pathname).toBe('/p/product')
  })
})

describe('管线图', () => {
  it('游戏：八站 + 四通道，编号 3.1/3.2、6.1/6.2', () => {
    at('/p/game')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.station:not(.lane)')).toHaveLength(STAGES.length)
    const codes = Array.from(container.querySelectorAll('.station .idx')).map(
      (node) => node.textContent,
    )
    expect(codes).toEqual(['1', '2', '3', '3.1', '3.2', '4', '5', '6', '6.1', '6.2', '7', '8'])
  })

  it('产品：部署五通道，Windows 与 Mac 是未定', () => {
    at('/p/product')
    const { container } = render(<App />)
    const lanes = Array.from(container.querySelectorAll('.station.lane .name')).map(
      (node) => node.textContent,
    )
    expect(lanes).toEqual(['制品', '官网', 'FlatPark', 'Snap', 'Windows', 'Mac'])
    expect(container.querySelectorAll('.station.pending')).toHaveLength(2)
  })

  it('文档：构建一条、部署两条，规则换成文档口径', () => {
    at('/p/docs')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.station.lane')).toHaveLength(3)
    expect(screen.getByText('把文档编译成静态站点')).toBeInTheDocument()
  })

  it('监控一格是虚线卡 + 问号', () => {
    at('/p/game')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.station.ghost')).toHaveLength(1)
    expect(container.querySelector('.qglyph')?.textContent).toBe('?')
  })

  it('人工审核那条通道上有光标，且画在卡片之后', () => {
    at('/p/product')
    const { container } = render(<App />)
    const cursor = container.querySelector('.cursor')
    expect(cursor).not.toBeNull()
    const stations = container.querySelectorAll('.station')
    const lastStation = stations[stations.length - 1]
    const follows =
      lastStation.compareDocumentPosition(cursor!) & Node.DOCUMENT_POSITION_FOLLOWING
    expect(follows, '光标要画在卡片之后，否则被盖住').toBeTruthy()
  })

  it('图上不写说明：没有图例与主张句', () => {
    at('/p/game')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.legend, .claim')).toHaveLength(0)
  })

  it('点站进详情，带实例', () => {
    at('/p/game')
    const { container } = render(<App />)
    fireEvent.click(container.querySelectorAll('.station')[0])
    expect(window.location.pathname).toBe('/p/game/stages/plan')
    expect(screen.getByText('游戏 · 1 / 8')).toBeInTheDocument()
  })
})

describe('阶段详情', () => {
  it('游戏摆形状：规划是版本段的原样片段', () => {
    at('/p/game/stages/plan')
    const { container } = render(<App />)
    expect(container.querySelector('.formSnippet')?.textContent).toContain('### Changed')
  })

  it('游戏摆形状：测试是两张表', () => {
    at('/p/game/stages/test')
    const { container } = render(<App />)
    const heads = Array.from(container.querySelectorAll('.formTable thead')).map(
      (node) => node.textContent,
    )
    expect(heads).toEqual(['指标红线越线处理', '关卡通关率余量'])
  })

  it('产品与文档不借用游戏的形状，只给通道表', () => {
    at('/p/product/stages/deploy')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.formTable tbody tr')).toHaveLength(5)
    expect(container.querySelectorAll('.formSnippet, .formChain')).toHaveLength(0)
    expect(screen.getByText(/Windows \?/)).toBeInTheDocument()
  })

  it('未知阶段回该实例的图页', () => {
    at('/p/docs/stages/nope')
    render(<App />)
    expect(window.location.pathname).toBe('/p/docs')
  })

  it('未知路径回游戏那套', () => {
    at('/whatever')
    render(<App />)
    expect(window.location.pathname).toBe('/p/game')
  })
})

describe('本仓', () => {
  it('只有一张命令表，没有自述', () => {
    at('/repo')
    const { container } = render(<App />)
    expect(container.querySelectorAll('.formTable tbody tr')).toHaveLength(5)
    expect(container.querySelectorAll('.stageMeta')).toHaveLength(0)
  })
})

afterEach(cleanup)
