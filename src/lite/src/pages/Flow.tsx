import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { STAGES } from '../models/stage'
import { stagePath } from '../routes'
import './Flow.css'

// 图自己说话：走完的用实线，监控还没建所以是虚线；人在一处过手（平台包的提审）
const C_W = 400
const CARD = { x: 52, w: 296, h: 70, rx: 16 }
const STEP = 88
const TOP = 8
const LANES = [
  { x: 44, w: 150 },
  { x: 206, w: 150 },
]
const LANE_Y = TOP + 5 * STEP + CARD.h + 20
const LANE_H = 96
const AFTER = LANE_Y + LANE_H + 34
const C_H = AFTER + STEP + CARD.h + 22

const CENTER = C_W / 2
const laneCenter = (index: number) => LANES[index].x + LANES[index].w / 2

type Box = {
  key: string
  code: string
  name: string
  rule: string
  x: number
  y: number
  w: number
  h: number
  ghost?: boolean
  lane?: boolean
}

function boxes(): Box[] {
  const list: Box[] = []
  STAGES.forEach((stage, index) => {
    if (index <= 5) {
      list.push({
        key: stage.key,
        code: String(index),
        name: stage.name,
        rule: stage.rule,
        x: CARD.x,
        y: TOP + index * STEP,
        w: CARD.w,
        h: CARD.h,
        ghost: stage.key === 'monitor',
      })
    }
  })
  const deploy = STAGES[5]
  deploy.lanes?.forEach((lane, index) => {
    list.push({
      key: `${deploy.key}-${index}`,
      code: `5.${index + 1}`,
      name: lane.name,
      rule: lane.lag,
      x: LANES[index].x,
      y: LANE_Y,
      w: LANES[index].w,
      h: LANE_H,
      lane: true,
    })
  })
  ;[STAGES[6], STAGES[7]].forEach((stage, index) => {
    list.push({
      key: stage.key,
      code: String(6 + index),
      name: stage.name,
      rule: stage.rule,
      x: CARD.x,
      y: AFTER + index * STEP,
      w: CARD.w,
      h: CARD.h,
      ghost: stage.key === 'monitor',
    })
  })
  return list
}

const BOXES = boxes()
const DEPLOY = STAGES[5]
const MONITOR_Y = AFTER + STEP
const LANE_BOTTOM = LANE_Y + LANE_H

/** 序号、名、规则三行，右下角一颗进度灯 */
function Station({ box, lit, onOpen }: { box: Box; lit: boolean; onOpen: () => void }) {
  const gates = DEPLOY.lanes?.find((lane) => box.name === lane.name)?.gate.split(' · ') ?? []
  return (
    <g
      className={`station${lit ? ' lit' : ''}${box.lane ? ' lane' : ''}${box.ghost ? ' ghost' : ''}`}
      role="link"
      tabIndex={0}
      aria-label={`${box.code} ${box.name}：${box.rule}`}
      onClick={onOpen}
      onKeyDown={(event) => {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault()
          onOpen()
        }
      }}
    >
      <rect className="card" x={box.x} y={box.y} width={box.w} height={box.h} rx="16" />
      <text className="idx" x={box.x + 16} y={box.y + 24}>
        {box.code}
      </text>
      <text className="name" x={box.x + box.w / 2} y={box.y + 44} textAnchor="middle">
        {box.name}
      </text>
      <text
        className={box.lane ? 'lag' : 'rule'}
        x={box.x + box.w / 2}
        y={box.y + (box.lane ? 60 : 62)}
        textAnchor="middle"
      >
        {box.rule}
      </text>
      {box.lane
        ? gates.map((gate, index) => (
            <text
              className="gate"
              key={gate}
              x={box.x + box.w / 2}
              y={box.y + 76 + index * 12}
              textAnchor="middle"
            >
              {gate}
            </text>
          ))
        : null}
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
      const id = window.setTimeout(() => setPhase(BOXES.length), 0)
      return () => window.clearTimeout(id)
    }
    let step = 0
    const id = window.setInterval(() => {
      step += 1
      setPhase(step)
      if (step >= BOXES.length) window.clearInterval(id)
    }, 260)
    return () => window.clearInterval(id)
  }, [])

  const open = (key: string) => {
    if (key.includes('-')) return
    navigate(stagePath(key))
  }

  return (
    <main className="pipeline">
      <p className="claim">八步，机器走完；人只在一处过手</p>

      <svg viewBox={`0 0 ${C_W} ${C_H}`} role="img" aria-label="八阶段：规划到监控一路往下，部署分出官网与平台包两条通道，平台包要人提审">
        <defs>
          <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto">
            <path d="M0 1 L9 5 L0 9" fill="none" stroke="currentColor" strokeWidth="1.6" />
          </marker>
        </defs>

        {/* 主轴连线：站与站之间直下 */}
        {[0, 1, 2, 3, 4].map((index) => (
          <path
            key={`w${index}`}
            className={`wire${phase > index + 1 ? ' lit' : ''}`}
            d={`M${CENTER} ${TOP + index * STEP + CARD.h} L${CENTER} ${TOP + (index + 1) * STEP}`}
          />
        ))}

        {/* 部署分出两条通道 */}
        <path
          className={`wire${phase > 6 ? ' lit' : ''}`}
          d={`M${CENTER} ${TOP + 5 * STEP + CARD.h} L${CENTER} ${LANE_Y - 14} M${laneCenter(0)} ${LANE_Y - 14} L${laneCenter(1)} ${LANE_Y - 14} M${laneCenter(0)} ${LANE_Y - 14} L${laneCenter(0)} ${LANE_Y} M${laneCenter(1)} ${LANE_Y - 14} L${laneCenter(1)} ${LANE_Y}`}
        />

        {/* 两条通道汇回运维 */}
        <path
          className={`wire${phase > 8 ? ' lit' : ''}`}
          d={`M${laneCenter(0)} ${LANE_BOTTOM} L${laneCenter(0)} ${LANE_BOTTOM + 14} L${laneCenter(1)} ${LANE_BOTTOM + 14} M${CENTER} ${LANE_BOTTOM + 14} L${CENTER} ${AFTER}`}
        />

        {/* 运维到监控 */}
        <path
          className={`wire${phase > 9 ? ' lit' : ''}`}
          d={`M${CENTER} ${AFTER + CARD.h} L${CENTER} ${MONITOR_Y}`}
        />

        {/* 回流：监控的反馈回到规划 */}
        <path
          className="feedback"
          d={`M${CENTER} ${MONITOR_Y + CARD.h} L${CENTER} ${C_H - 12} L26 ${C_H - 12} L26 ${TOP + 35} L${CARD.x} ${TOP + 35}`}
          markerEnd="url(#arrow)"
        />
        <text className="feedbackLabel" x="14" y={(MONITOR_Y + CARD.h) / 2} transform={`rotate(-90 14 ${(MONITOR_Y + CARD.h) / 2})`} textAnchor="middle">
          群反馈
        </text>

        {/* 人在这一处过手：平台包提审 */}
        <g className="cursor" transform={`translate(${LANES[1].x + LANES[1].w - 34} ${LANE_Y + 56})`}>
          <path d="M0 0 l0 20 l5 -4 l4 8 l4 -2 l-4 -8 l6 0 z" />
        </g>

        {BOXES.map((box, index) => (
          <Station
            key={box.key}
            box={box}
            lit={phase > index}
            onOpen={() => open(box.key)}
          />
        ))}
      </svg>

      <p className="legend">
        <span className="legendDash" aria-hidden="true" />
        虚线是还没建的一段；7 号站的问号是欠着的指标
      </p>
    </main>
  )
}
