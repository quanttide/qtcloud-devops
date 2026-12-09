import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { STAGES } from '../models/stage'
import { stagePath } from '../routes'
import './Flow.css'

// 图自己说话：两个多出口的阶段在轴上分岔，监控还没建所以是虚线卡
const C_W = 400
const CARD = { x: 52, w: 296, h: 70, rx: 16 }
const LANE_W = 150
const LANE_H = 106
const LANE_X = [44, 206]
const TOP = 8
const GAP = 18
const FORK_GAP = 20
const REJOIN_GAP = 22
const CENTER = C_W / 2

type Placed = {
  /** 图上编号：1…8，分岔通道为 3.1 / 6.2 这类 */
  code: string
  name: string
  sub: string
  /** 只有站能点，通道不单开页 */
  key?: string
  x: number
  y: number
  w: number
  h: number
  lane?: boolean
  ghost?: boolean
  /** 通道的准入，一行一条 */
  gates?: string[]
}

type Fork = {
  from: number
  laneTop: number
  laneBottom: number
  xs: number[]
  to: number
}

type Wire = { d: string; after: number }

const laneCenter = (index: number) => LANE_X[index] + LANE_W / 2

/** 顺着阶段列表往下排：有通道的阶段排一张卡 + 两条通道，再汇回主线 */
function layout() {
  const placed: Placed[] = []
  const forks: Fork[] = []
  let y = TOP

  STAGES.forEach((stage, index) => {
    const code = String(index + 1)
    placed.push({
      code,
      name: stage.name,
      sub: stage.rule,
      key: stage.key,
      x: CARD.x,
      y,
      w: CARD.w,
      h: CARD.h,
      ghost: stage.key === 'monitor',
    })

    if (stage.lanes) {
      const laneTop = y + CARD.h + FORK_GAP
      stage.lanes.forEach((lane, laneIndex) => {
        placed.push({
          code: `${code}.${laneIndex + 1}`,
          name: lane.name,
          sub: lane.how,
          x: LANE_X[laneIndex],
          y: laneTop,
          w: LANE_W,
          h: LANE_H,
          lane: true,
          gates: lane.gate.split(' · '),
        })
      })
      forks.push({
        from: placed.length - stage.lanes.length - 1,
        laneTop,
        laneBottom: laneTop + LANE_H,
        xs: stage.lanes.map((_, laneIndex) => laneCenter(laneIndex)),
        to: placed.length,
      })
      y = laneTop + LANE_H + REJOIN_GAP
    } else {
      y += CARD.h + GAP
    }
  })

  return { placed, forks, height: y + 12 }
}

const { placed: PLACED, forks: FORKS, height: C_H } = layout()

/** 站与站之间直下、分岔、汇回，都算一条连线；after 是点亮它的序号 */
function wires(): Wire[] {
  const list: Wire[] = []
  let stationSeen = 0
  PLACED.forEach((box, index) => {
    if (box.lane) return
    const next = PLACED[index + 1]
    if (!next) return
    stationSeen = index
    if (next.lane) {
      const fork = FORKS.find((item) => item.from === index)
      if (!fork) return
      list.push({
        d: `M${CENTER} ${box.y + box.h} L${CENTER} ${fork.laneTop - 12} M${fork.xs[0]} ${fork.laneTop - 12} L${fork.xs[fork.xs.length - 1]} ${fork.laneTop - 12} ${fork.xs
          .map((x) => `M${x} ${fork.laneTop - 12} L${x} ${fork.laneTop}`)
          .join(' ')}`,
        after: index,
      })
      return
    }
    list.push({
      d: `M${CENTER} ${box.y + box.h} L${CENTER} ${next.y}`,
      after: index,
    })
    void stationSeen
  })
  FORKS.forEach((fork) => {
    const target = PLACED[fork.to]
    const xs = fork.xs
    list.push({
      d: `M${xs[0]} ${fork.laneBottom} L${xs[0]} ${fork.laneBottom + 12} L${xs[xs.length - 1]} ${fork.laneBottom + 12} M${CENTER} ${fork.laneBottom + 12} L${CENTER} ${target.y}`,
      after: fork.to,
    })
  })
  return list
}

const WIRES = wires()

/** 一站：编号、名、规则三行，右上角一颗进度灯 */
function Station({ box, lit, onOpen }: { box: Placed; lit: boolean; onOpen?: () => void }) {
  return (
    <g
      className={`station${lit ? ' lit' : ''}${box.lane ? ' lane' : ''}${box.ghost ? ' ghost' : ''}`}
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
        y={box.y + (box.lane ? 58 : 62)}
        textAnchor="middle"
      >
        {box.sub}
      </text>
      {box.gates?.map((gate, index) => (
        <text
          className="gate"
          key={gate}
          x={box.x + box.w / 2}
          y={box.y + 73 + index * 11}
          textAnchor="middle"
        >
          {gate}
        </text>
      ))}
      {box.ghost ? (
        <>
          <circle className="qmark" cx={box.x + box.w - 26} cy={box.y + 38} r="11" />
          <text className="qglyph" x={box.x + box.w - 26} y={box.y + 43} textAnchor="middle">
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
  const [phase, setPhase] = useState(0)

  useEffect(() => {
    const still = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false
    if (still) {
      const id = window.setTimeout(() => setPhase(PLACED.length), 0)
      return () => window.clearTimeout(id)
    }
    let step = 0
    const id = window.setInterval(() => {
      step += 1
      setPhase(step)
      if (step >= PLACED.length) window.clearInterval(id)
    }, 240)
    return () => window.clearInterval(id)
  }, [])

  const last = PLACED[PLACED.length - 1]
  const first = PLACED[0]
  const loopY = C_H - 12

  return (
    <main className="pipeline">
      <svg viewBox={`0 0 ${C_W} ${C_H}`} role="img" aria-label="八阶段：规划到监控依次推进，构建与部署各分出两种交付物，监控一段尚未建立">
        <defs>
          <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto">
            <path d="M0 1 L9 5 L0 9" fill="none" stroke="currentColor" strokeWidth="1.6" />
          </marker>
        </defs>

        {WIRES.map((wire, index) => (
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

        {/* 人在这一处过手：平台包提审 */}
        {PLACED.filter((box) => box.lane)
          .slice(-1)
          .map((box) => (
            <g
              key="cursor"
              className="cursor"
              transform={`translate(${box.x + box.w - 34} ${box.y + 56})`}
            >
              <path d="M0 0 l0 20 l5 -4 l4 8 l4 -2 l-4 -8 l6 0 z" />
            </g>
          ))}

        {PLACED.map((box, index) => (
          <Station
            key={box.code}
            box={box}
            lit={phase > index}
            onOpen={box.key ? () => navigate(stagePath(box.key!)) : undefined}
          />
        ))}
      </svg>
    </main>
  )
}
