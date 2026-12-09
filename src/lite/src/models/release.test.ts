import { describe, expect, it } from 'vitest'
import { RELEASES, latestVersion } from './release'

// 契约：版本线倒序、版本号不重复、每条都写清谁推的/动了什么/发到哪
describe('真题版本线契约', () => {
  it('版本号不重复', () => {
    expect(new Set(RELEASES.map((release) => release.version)).size).toBe(RELEASES.length)
  })

  it('倒序排列：新的在上', () => {
    const numbers = RELEASES.map((release) => release.version.replace(/^v/, '').split('.').map(Number))
    for (let i = 1; i < numbers.length; i += 1) {
      const [major, minor, patch] = numbers[i - 1]
      const [prevMajor, prevMinor, prevPatch] = numbers[i]
      const newer =
        major > prevMajor ||
        (major === prevMajor && minor > prevMinor) ||
        (major === prevMajor && minor === prevMinor && patch > prevPatch)
      expect(newer, `${RELEASES[i].version} 应排在 ${RELEASES[i - 1].version} 后面`).toBe(true)
    }
  })

  it('三条字段都不许留白', () => {
    for (const release of RELEASES) {
      expect(release.trigger.length, `${release.version} 缺谁推的`).toBeGreaterThan(0)
      expect(release.change.length, `${release.version} 缺改了什么`).toBeGreaterThan(0)
      expect(release.shipped.length, `${release.version} 缺发到哪`).toBeGreaterThan(0)
    }
  })

  it('最新一版取第一条', () => {
    expect(latestVersion()).toBe(RELEASES[0].version)
  })
})
