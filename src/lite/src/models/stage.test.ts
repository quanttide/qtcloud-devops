import { describe, expect, it } from 'vitest'
import { STAGES, getStage, stageIndex } from './stage'

// 契约：八阶段与 handbook 口径同名同序；每步都挂着一句实况；取不到不乱返回
describe('八阶段契约', () => {
  it('八步，顺序与 handbook 一致', () => {
    expect(STAGES.map((stage) => stage.name)).toEqual([
      '规划',
      '编码',
      '构建',
      '测试',
      '发布',
      '部署',
      '运维',
      '监控',
    ])
  })

  it('key 不重复，英文名不重复', () => {
    expect(new Set(STAGES.map((stage) => stage.key)).size).toBe(STAGES.length)
    expect(new Set(STAGES.map((stage) => stage.en)).size).toBe(STAGES.length)
  })

  it('每步都有实况、产物与工具，缺一不可', () => {
    for (const stage of STAGES) {
      expect(stage.oneLine.length, `${stage.name} 缺一行实况`).toBeGreaterThan(0)
      expect(stage.onet.length, `${stage.name} 缺实况正文`).toBeGreaterThan(30)
      expect(stage.outputs.length, `${stage.name} 缺产物`).toBeGreaterThan(0)
      expect(stage.tools.length, `${stage.name} 缺工具`).toBeGreaterThan(0)
    }
  })

  it('按 key 取得到，序号从 1 开始；取不到返回 undefined 与 0', () => {
    expect(getStage('plan')?.name).toBe('规划')
    expect(stageIndex('monitor')).toBe(8)
    expect(getStage('nope')).toBeUndefined()
    expect(stageIndex('nope')).toBe(0)
  })
})
