import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { STAGES, getInstance, lanesOf, ruleOf, type Instance, type Lane } from '../models/stage'
import { stagePath } from '../routes'
import './Flow.css'

// 图自己说话：多出口的步骤在轴上分出通道，未定的通道画虚线卡加问号
const C_W = 400
const CARD = { x: 52, w: 296, h: 70 }
const LANE = { x: 76, w: 272, h: 100 }
const RAIL_X = 62
const TOP = 8
const GAP = 18
const FORK_GAP = 16
const ROW_GAP = 6
const REJOIN_GAP = 18
const CENTER = C_W / 2

type Placed = {
  code: string
  name: string
  sub: string
  key?: string
  x: number
  y: number
  w: number
  h: number
  lane?: boolean
  pending?: boolean
  ghost?: boolean
  gates?: string[]
}

type Wire = { d: string; after: number }

/** 顺着阶段往下排：有通道的步骤排一张卡、一条竖轨、若干通道卡，再汇回主线 */
function layout(instance: Instance) {
  const placed: Placed[] = []
  const wires: Wire[] = []
  let y = TOP

  STAGES.forEach((stage, index) => {
    placed.push({
      code: String(index + 1),
      name: stage.name,
      sub: ruleOf(instance, stage),
      key: stage.key,
      x: CARD.x,
      y,
      w: CARD.w,
      h: CARD.h,
      ghost: stage.key === 'monitor',
    })

    const lanes: Lane[] = lanesOf(instance, stage)
    if (lanes.length === 0) {
      const nextY = y + CARD.h + GAP
      wires.push({ d: `M${CENTER} ${y + CARD.h} L${CENTER} ${nextY}`, after: placed.length - 1 })
      y = nextY
      return
    }

    const railTop = y + CARD.h
    const firstLaneY = railTop + FORK_GAP
    const lastLaneY = firstLaneY + (lanes.length - 1) * (LANE.h + ROW_GAP)
    const laneCenterY = lastLaneY + LANE.h / 2
    const rejoinY = lastLaneY + LANE.h + REJOIN_GAP

    lanes.forEach((lane, laneIndex) => {
      placed.push({
        code: `${index + 1}.${laneIndex + 1}`,
        name: lane.name,
        sub: lane.how,
        x: LANE.x,
        y: firstLaneY + laneIndex * (LANE.h + ROW_GAP),
        w: LANE.w,
        h: LANE.h,
        lane: true,
        pending: lane.pending,
        gates: lane.gate.split(' · '),
      })
    })

    const ticks = lanes
      .map((_, laneIndex) => {
        const center = firstLaneY + laneIndex * (LANE.h + ROW_GAP) + LANE.h / 2
        return `M${RAIL_X} ${center} L${LANE.x} ${center}`
      })
      .join(' ')

    wires.push({
      d: `M${CENTER} ${railTop} L${CENTER} ${railTop + 8} L${RAIL_X} ${railTop + 8} L${RAIL_X} ${rejoinY} ${ticks} M${RAIL_X} ${rejoinY} L${CENTER} ${rejoinY} L${CENTER} ${rejoinY + REJOIN_GAP}`,
      after: placed.length - lanes.length - 1,
    })
    void laneCenterY
    y = rejoinY + REJOIN_GAP
  })

  return { placed, wires, height: y + 12 }
}

/** 一站：编号、名、规则三行，右上角一颗进度灯 */
function Station({ box, lit, onOpen }: { box: Placed; lit: boolean; onOpen?: () => void }) {
  return (
    <g
      className={`station${lit ? ' lit' : ''}${box.lane ? ' lane' : ''}${box.pending ? ' pending' : ''}${box.ghost ? ' ghost' : ''}`}
      role={onOpen ? 'link' : undefined}
      tabIndex={onOpen ? 0 : undefined}
      aria-label={`${box.code} ${box.name}：${box.sub}`}
      onClick={onOpen}
      onKeyDown={(event) => {
        if (!onOpen) return
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault()
          onOpen()
        }
      }}
    >
      <rect className="card" x={box.x} y={box.y} width={box.w} height={box.h} rx="16" />
      <text className="idx" x={box.x + 16} y={box.y + (box.lane ? 22 : 24)}>
        {box.code}
      </text>
      <text className="name" x={box.x + box.w / 2} y={box.y + (box.lane ? 42 : 44)} textAnchor="middle">
        {box.name}
      </text>
      <text
        className={box.lane ? 'how' : 'rule'}
        x={box.x + box.w / 2}
        y={box.y + (box.lane ? 59 : 62)}
        textAnchor="middle"
      >
        {box.sub}
      </text>
      {box.gates?.slice(0, 3).map((gate, index) => (
        <text
          className="gate"
          key={gate}
          x={box.x + box.w / 2}
          y={box.y + 70 + index * 11}
          textAnchor="middle"
        >
          {gate}
        </text>
      ))}
      {box.pending || box.ghost ? (
        <>
          <circle className="qmark" cx={box.x + box.w - 24} cy={box.y + 24} r="10" />
          <text className="qglyph" x={box.x + box.w - 24} y={box.y + 28} textAnchor="middle">
            ?
          </text>
        </>
      ) : (
        <circle className="dot" cx={box.x + box.w - 22} cy={box.y + 22} r="5" />
      )}
    </g>
  )
}

export default function Flow() {
  const navigate = useNavigate()
  const { scope } = useParams()
  const instance = getInstance(scope)
  const { placed, wires, height } = layout(instance)
  const [phase, setPhase] = useState(0)

  useEffect(() => {
    const still = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false
    if (still) {
      const id = window.setTimeout(() => setPhase(placed.length), 0)
      return () => window.clearTimeout(id)
    }
    let step = 0
    const id = window.setInterval(() => {
      step += 1
      setPhase(step)
      if (step >= placed.length) window.clearInterval(id)
    }, 200)
    return () => window.clearInterval(id)
  }, [placed.length])

  const last = placed[placed.length - 1]
  const first = placed[0]
  const loopY = height - 12

  return (
    <main className="pipeline">
      <svg
        viewBox={`0 0 ${C_W} ${height}`}
        role="img"
        aria-label={`${instance.name}：八阶段依次推进，多出口的步骤分出通道，监控一段的线上指标尚未建立`}
      >
        <defs>
          <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto">
            <path d="M0 1 L9 5 L0 9" fill="none" stroke="currentColor" strokeWidth="1.6" />
          </marker>
        </defs>

        {wires.map((wire, index) => (
          <path
            key={`w${index}`}
            className={`wire${phase > wire.after + 1 ? ' lit' : ''}`}
            d={wire.d}
          />
        ))}

        {/* 回流：监控的反馈回到规划 */}
        <path
          className="feedback"
          d={`M${CENTER} ${last.y + last.h} L${CENTER} ${loopY} L26 ${loopY} L26 ${first.y + 35} L${CARD.x} ${first.y + 35}`}
          markerEnd="url(#arrow)"
        />
        <text
          className="feedbackLabel"
          x="14"
          y={(last.y + last.h) / 2}
          transform={`rotate(-90 14 ${(last.y + last.h) / 2})`}
          textAnchor="middle"
        >
          群反馈
        </text>

        {placed.map((box, index) => (
          <Station
            key={box.code}
            box={box}
            lit={phase > index}
            onOpen={box.key ? () => navigate(stagePath(instance.key, box.key!)) : undefined}
          />
        ))}

        {/* 人在这一处过手：有审核的那条通道；画在卡片之后，才不会被盖住 */}
        {placed
          .filter((box) => box.lane && /人工|提审/.test(box.sub + (box.gates ?? []).join('')))
          .slice(-1)
          .map((box) => (
            <g
              key="cursor"
              className="cursor"
              transform={`translate(${box.x + box.w - 34} ${box.y + 48})`}
            >
              <path d="M0 0 l0 20 l5 -4 l4 8 l4 -2 l-4 -8 l6 0 z" />
            </g>
          ))}
      </svg>
    </main>
  )
}
