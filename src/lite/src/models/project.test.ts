import { describe, expect, it } from 'vitest'
import { EDGE, PROJECTS, TRIGGER } from './project'

describe('项目节点契约', () => {
  it('两个项目，key 不重复', () => {
    expect(PROJECTS).toHaveLength(2)
    expect(new Set(PROJECTS.map((p) => p.key)).size).toBe(PROJECTS.length)
  })

  it('每个项目：仓库是源，边分到官网与 TapTap 两个独立节点', () => {
    for (const p of PROJECTS) {
      expect(p.url).toMatch(/^https:\/\/github\.com\/quanttide\//)
      expect(p.targets).toHaveLength(2)
      const labels = p.targets.map((t) => t.label)
      expect(labels).toContain('官网')
      expect(labels).toContain('TapTap')
    }
  })

  it('节点地址都是 https，TapTap 带 App id', () => {
    for (const p of PROJECTS) {
      expect(p.url.startsWith('https://')).toBe(true)
      for (const t of p.targets) {
        expect(t.url.startsWith('https://')).toBe(true)
      }
      const taptap = p.targets.find((t) => t.label === 'TapTap')!
      expect(taptap.note).toMatch(/^App \d+$/)
    }
  })

  it('边是 Actions，触发规则是 tag 创建（vX.Y.Z）事件', () => {
    expect(EDGE).toBe('GitHub Actions 自动处理')
    expect(TRIGGER).toBe('tag 创建（vX.Y.Z）')
  })
})
