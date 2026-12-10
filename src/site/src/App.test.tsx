import { cleanup, render, screen } from '@testing-library/react'
import '@testing-library/jest-dom/vitest'
import { afterEach, describe, expect, it } from 'vitest'
import App from './App'

afterEach(cleanup)

describe('App', () => {
  it('渲染产品定位与安装命令', () => {
    render(<App />)
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('量潮 DevOps')
    expect(screen.getByLabelText('安装命令')).toHaveTextContent(
      'uv tool install qtcloud-devops-cli',
    )
  })

  it('流水线四段与十个命令组齐全', () => {
    render(<App />)
    for (const stage of ['build', 'test', 'release', 'deploy']) {
      expect(screen.getByRole('heading', { name: stage })).toBeTruthy()
    }
    expect(screen.getAllByRole('listitem')).toHaveLength(14) // 4 阶段 + 10 命令组
  })
})
