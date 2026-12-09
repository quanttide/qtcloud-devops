import { Link, Navigate, useParams } from 'react-router-dom'
import { STAGES, getStage, stageIndex } from '../models/stage'
import { ROUTE_PATHS, stagePath } from '../routes'

// 阶段详情：这一步 qtgame-onet 实际做了什么、留下什么、缺什么
function Stage() {
  const { key } = useParams()
  const stage = key ? getStage(key) : undefined
  if (!stage) return <Navigate to={ROUTE_PATHS.flow} replace />

  const order = stageIndex(stage.key)
  const prev = STAGES[order - 2]
  const next = STAGES[order]

  return (
    <main>
      <p className="stageCrumb">
        第 {order} / {STAGES.length} 步
      </p>
      <h2 className="liteSectionTitle">
        {stage.name}
        <span className="flowEn">{stage.en}</span>
      </h2>
      <p className="liteHint">{stage.gist}</p>

      <section className="stageBlock">
        <h3 className="stageLabel">qtgame-onet 实际怎么做的</h3>
        <p className="stageText">{stage.onet}</p>
      </section>

      <section className="stageBlock">
        <h3 className="stageLabel">留下什么</h3>
        <ul className="stageList">
          {stage.outputs.map((item) => (
            <li key={item}>{item}</li>
          ))}
        </ul>
      </section>

      <section className="stageBlock">
        <h3 className="stageLabel">靠什么跑</h3>
        <ul className="stageList">
          {stage.tools.map((item) => (
            <li key={item}>
              <code>{item}</code>
            </li>
          ))}
        </ul>
      </section>

      {stage.gap ? (
        <section className="stageBlock stageBlock--gap">
          <h3 className="stageLabel">还空着</h3>
          <p className="stageText">{stage.gap}</p>
        </section>
      ) : null}

      <nav className="stageNav" aria-label="相邻阶段">
        {prev ? (
          <Link to={stagePath(prev.key)} className="stageNavLink">
            ← {prev.name}
          </Link>
        ) : (
          <span />
        )}
        {next ? (
          <Link to={stagePath(next.key)} className="stageNavLink">
            {next.name} →
          </Link>
        ) : (
          <span />
        )}
      </nav>
    </main>
  )
}

export default Stage
