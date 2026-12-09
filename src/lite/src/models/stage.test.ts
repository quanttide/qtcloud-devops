import { describe, expect, it } from 'vitest'
import {
  INSTANCES,
  STAGES,
  getInstance,
  getStage,
  lanesOf,
  ruleOf,
  stageIndex,
} from './stage'

// 契约：八阶段是共用轴；三套流程只在规则与通道上不同
describe('八阶段轴', () => {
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

  it('规则是图上的短语：不超过 16 字，不带句号，不混实现细节', () => {
    for (const stage of STAGES) {
      expect(stage.rule.length, `${stage.name} 的规则太长`).toBeLessThanOrEqual(16)
      expect(stage.rule, `${stage.name} 的规则带句号`).not.toMatch(/。/)
      expect(stage.rule, `${stage.name} 的规则混进实现细节`).not.toMatch(
        /qtgame|index\.html|CDN|oss/i,
      )
    }
  })

  it('每步都有产出、完成判据与至少一块形状', () => {
    for (const stage of STAGES) {
      expect(stage.outputs.length).toBeGreaterThan(0)
      expect(stage.done.length).toBeGreaterThan(4)
      expect(stage.done).not.toMatch(/。/)
      expect(stage.forms.length).toBeGreaterThan(0)
    }
  })

  it('按 key 取得到，序号从 1 开始；取不到不乱返回', () => {
    expect(getStage('plan')?.name).toBe('规划')
    expect(stageIndex('monitor')).toBe(8)
    expect(getStage('nope')).toBeUndefined()
    expect(stageIndex('nope')).toBe(0)
  })
})

describe('三套流程实例', () => {
  it('三个实例：游戏、产品、文档；取不到回落到游戏', () => {
    expect(INSTANCES.map((item) => item.key)).toEqual(['game', 'product', 'docs'])
    expect(getInstance('nope').key).toBe('game')
    expect(getInstance(undefined).key).toBe('game')
  })

  it('通道只挂在真实存在、且确实多出口的步骤上', () => {
    const keys = new Set(STAGES.map((stage) => stage.key))
    for (const instance of INSTANCES) {
      for (const stageKey of Object.keys(instance.lanes ?? {})) {
        expect(keys.has(stageKey), `${instance.name} 挂了不存在的步骤 ${stageKey}`).toBe(true)
      }
      for (const stage of STAGES) {
        if (stage.key === 'build' || stage.key === 'deploy') continue
        expect(lanesOf(instance, stage), `${instance.name} 的${stage.name}不该分岔`).toHaveLength(0)
      }
    }
  })

  it('每套流程的构建与部署都至少一条通道，且各带成法与准入', () => {
    for (const instance of INSTANCES) {
      for (const stageKey of ['build', 'deploy']) {
        const lanes = instance.lanes?.[stageKey] ?? []
        expect(lanes.length, `${instance.name} 的${stageKey}没有通道`).toBeGreaterThan(0)
        for (const lane of lanes) {
          expect(lane.how.length, `${lane.name} 缺成法或节奏`).toBeGreaterThan(0)
          expect(lane.gate.length, `${lane.name} 缺准入`).toBeGreaterThan(0)
        }
      }
    }
  })

  it('未定的通道只出现在产品那套：Windows 与 Mac', () => {
    const pending: string[] = []
    for (const instance of INSTANCES) {
      for (const stageKey of Object.keys(instance.lanes ?? {})) {
        for (const lane of instance.lanes?.[stageKey] ?? []) {
          if (lane.pending) pending.push(`${instance.key}:${lane.name}`)
        }
      }
    }
    expect(pending).toEqual(['product:Windows', 'product:Mac'])
  })

  it('实例的规则覆盖优先于轴上默认值', () => {
    const docs = getInstance('docs')
    const build = getStage('build')!
    expect(ruleOf(docs, build)).toBe('把文档编译成静态站点')
    expect(ruleOf(getInstance('game'), build)).toBe(build.rule)
  })

  it('文案不口语化：不出现「别、顺手、先问、就好、就行」', () => {
    const bank = [
      ...STAGES.flatMap((stage) => [stage.rule, stage.done, ...stage.outputs]),
      ...INSTANCES.flatMap((instance) =>
        Object.keys(instance.lanes ?? {}).flatMap((stageKey) =>
          (instance.lanes?.[stageKey] ?? []).flatMap((lane) => [lane.name, lane.how, lane.gate]),
        ),
      ),
    ].join(' ')
    for (const phrase of ['别', '顺手', '先问', '别忘', '就好', '就行']) {
      expect(bank).not.toContain(phrase)
    }
  })
})
