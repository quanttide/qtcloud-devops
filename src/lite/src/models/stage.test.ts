import { describe, expect, it } from 'vitest'
import { STAGES, getStage, stageIndex } from './stage'

// 契约：八阶段与 handbook 口径同名同序；规则用形状摆出来（表 / 链 / 片段），不写成劝诫句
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

  it('规则是图上的短语：不超过 16 字，不带句号', () => {
    for (const stage of STAGES) {
      expect(stage.rule.length, `${stage.name} 的规则太长，图上放不下`).toBeLessThanOrEqual(16)
      expect(stage.rule, `${stage.name} 的规则带句号，像句子`).not.toMatch(/。/)
    }
  })

  it('构建与部署是仅有的两个多出口阶段，各两条通道', () => {
    const forked = STAGES.filter((stage) => stage.lanes)
    expect(forked.map((stage) => stage.key)).toEqual(['build', 'deploy'])
    for (const stage of forked) {
      expect(stage.lanes?.map((lane) => lane.name)).toEqual(['官网', '平台包'])
      for (const lane of stage.lanes!) {
        expect(lane.how.length, `${lane.name} 缺成法或节奏`).toBeGreaterThan(0)
        expect(lane.gate.length, `${lane.name} 缺准入`).toBeGreaterThan(4)
      }
    }
    for (const stage of STAGES.filter((item) => !item.lanes)) {
      expect(stage.lanes, `${stage.name} 不该分岔`).toBeUndefined()
    }
  })

  it('文案不口语化：不出现「别」「顺手」「要加先问」这类口气', () => {
    for (const stage of STAGES) {
      const text = [stage.rule, stage.done, ...stage.outputs, ...(stage.lanes ?? []).flatMap((lane) => [lane.how, lane.gate])]
      for (const phrase of ['别', '顺手', '先问', '别忘', '就好', '就行']) {
        expect(text.join(' '), `${stage.name} 出现口语词「${phrase}」`).not.toContain(phrase)
      }
    }
  })

  it('每步至少摆出一块形状，三块封顶', () => {
    for (const stage of STAGES) {
      expect(stage.forms.length, `${stage.name} 没摆形状`).toBeGreaterThan(0)
      expect(stage.forms.length, `${stage.name} 形状太多`).toBeLessThanOrEqual(3)
    }
  })

  it('表格每行的格数与表头一致，空格不算展示', () => {
    for (const stage of STAGES) {
      for (const form of stage.forms) {
        if (form.kind !== 'table') continue
        expect(form.head.length, `${stage.name} 表头太少`).toBeGreaterThanOrEqual(2)
        for (const cell of form.head) expect(cell.trim()).not.toBe('')
        for (const row of form.rows) {
          expect(row.length, `${stage.name} 行格数与表头不一致`).toBe(form.head.length)
          for (const cell of row) expect(cell.trim()).not.toBe('')
        }
      }
    }
  })

  it('链条至少两格，片段非空', () => {
    for (const stage of STAGES) {
      for (const form of stage.forms) {
        if (form.kind === 'chain') expect(form.nodes.length).toBeGreaterThanOrEqual(2)
        if (form.kind === 'snippet') expect(form.text.trim()).not.toBe('')
      }
    }
  })

  it('分岔阶段的形状不与通道重复：构建摆包结构，部署摆只发一半的记录', () => {
    for (const stage of STAGES.filter((item) => item.lanes)) {
      expect(stage.forms.some((form) => form.kind === 'table'), `${stage.name} 又用表说了一遍通道`).toBe(false)
    }
    expect(getStage('build')?.forms[0].kind).toBe('snippet')
    expect(getStage('deploy')?.forms[0].kind).toBe('snippet')
  })

  it('规则短语里不出现仓名与文件名，那些只进形状', () => {
    for (const stage of STAGES) {
      expect(stage.rule, `${stage.name} 的规则里混进了实现细节`).not.toMatch(
        /qtgame|index\.html|CDN|bucket|oss/i,
      )
    }
  })

  it('每步都有产出与完成判据，判据是一句话不带句号', () => {
    for (const stage of STAGES) {
      expect(stage.outputs.length).toBeGreaterThan(0)
      expect(stage.done.length).toBeGreaterThan(4)
      expect(stage.done).not.toMatch(/。/)
    }
  })

  it('页面不再承载实况：没有例证字段', () => {
    for (const stage of STAGES) {
      expect(Object.keys(stage)).not.toContain('evidence')
    }
  })

  it('按 key 取得到，序号从 1 开始；取不到返回 undefined 与 0', () => {
    expect(getStage('plan')?.name).toBe('规划')
    expect(stageIndex('monitor')).toBe(8)
    expect(getStage('nope')).toBeUndefined()
    expect(stageIndex('nope')).toBe(0)
  })
})
