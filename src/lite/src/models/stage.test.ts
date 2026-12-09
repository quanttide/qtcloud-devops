import { describe, expect, it } from 'vitest'
import { STAGES, getStage, stageIndex } from './stage'

// 契约：八阶段与 handbook 口径同名同序；每步都写成规则（一句话 + 条目 + 产物 + 判据 + 例证）
describe('八阶段规则契约', () => {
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

  it('每步都有一句话规则、规则条目、产物与判据', () => {
    for (const stage of STAGES) {
      expect(stage.rule.length, `${stage.name} 缺一句话规则`).toBeGreaterThan(8)
      expect(stage.acts.length, `${stage.name} 规则条目太少`).toBeGreaterThanOrEqual(3)
      expect(stage.outputs.length, `${stage.name} 缺产物`).toBeGreaterThan(0)
      expect(stage.gate.length, `${stage.name} 缺判据`).toBeGreaterThan(8)
      expect(stage.evidence.length, `${stage.name} 缺例证`).toBeGreaterThan(8)
    }
  })

  it('部署是两个交付目标：官网直上、平台提审，各带准入', () => {
    const deploy = getStage('deploy')
    expect(deploy?.targets?.map((target) => target.name)).toEqual(['官网', '平台包'])
    for (const target of deploy!.targets!) {
      expect(target.how.length, `${target.name} 缺怎么上线`).toBeGreaterThan(8)
      expect(target.gate.length, `${target.name} 缺准入`).toBeGreaterThan(8)
    }
  })

  it('单出口的阶段不填交付目标，不提前抽象', () => {
    const others = STAGES.filter((stage) => stage.key !== 'deploy')
    for (const stage of others) {
      expect(stage.targets, `${stage.name} 不该有交付目标`).toBeUndefined()
    }
  })

  it('规则一句话不写具体仓名，例证才写', () => {
    for (const stage of STAGES) {
      expect(stage.rule, `${stage.name} 的规则里出现了仓名`).not.toMatch(/qtgame|index\.html/)
    }
  })

  it('按 key 取得到，序号从 1 开始；取不到返回 undefined 与 0', () => {
    expect(getStage('plan')?.name).toBe('规划')
    expect(stageIndex('monitor')).toBe(8)
    expect(getStage('nope')).toBeUndefined()
    expect(stageIndex('nope')).toBe(0)
  })
})
