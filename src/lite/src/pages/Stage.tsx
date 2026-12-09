import { Link, Navigate, useParams } from 'react-router-dom'
import { STAGES, getStage, stageIndex } from '../models/stage'
import { ROUTE_PATHS, stagePath } from '../routes'

// 阶段详情：规则条目、要留下的东西、判据，末尾一句例证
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
      <p className="stageRule">{stage.rule}</p>

      <section className="stageBlock">
        <h3 className="stageLabel">规则</h3>
        <ol className="stageList">
          {stage.acts.map((act) => (
            <li key={act}>{act}</li>
          ))}
        </ol>
      </section>

      <section className="stageBlock">
        <h3 className="stageLabel">留下什么</h3>
        <ul className="stageList">
          {stage.outputs.map((item) => (
            <li key={item}>{item}</li>
          ))}
        </ul>
      </section>

      {stage.targets ? (
        <section className="stageBlock">
          <h3 className="stageLabel">交付目标（各走各的门）</h3>
          <ul className="targetList">
            {stage.targets.map((target) => (
              <li key={target.name} className="target">
                <p className="targetName">{target.name}</p>
                <p className="targetLine">
                  <span className="targetTag">怎么上线</span>
                  {target.how}
                </p>
                <p className="targetLine">
                  <span className="targetTag">准入</span>
                  {target.gate}
                </p>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      <section className="stageBlock">
        <h3 className="stageLabel">怎么算做完</h3>
        <p className="stageText">{stage.gate}</p>
      </section>

      <section className="stageBlock stageBlock--evidence">
        <h3 className="stageLabel">例证</h3>
        <p className="stageText">{stage.evidence}</p>
      </section>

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
