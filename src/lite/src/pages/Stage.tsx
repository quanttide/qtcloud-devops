import { Link, Navigate, useParams } from 'react-router-dom'
import {
  STAGES,
  doneOf,
  getInstance,
  getStage,
  lanesOf,
  outputsOf,
  ruleOf,
  stageIndex,
  type Form,
} from '../models/stage'
import { flowPath, stagePath } from '../routes'

// 每条规则按最贴的形状摆出来：对照用表、搬运用链条、格式用原样片段
function FormView({ form }: { form: Form }) {
  if (form.kind === 'table') {
    return (
      <div className="formBlock">
        {form.title ? <p className="formTitle">{form.title}</p> : null}
        <div className="formTableWrap">
          <table className="formTable">
            <thead>
              <tr>
                {form.head.map((cell) => (
                  <th key={cell}>{cell}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {form.rows.map((row) => (
                <tr key={row.join('|')}>
                  {row.map((cell) => (
                    <td key={cell}>{cell}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    )
  }

  if (form.kind === 'chain') {
    return (
      <div className="formBlock">
        {form.title ? <p className="formTitle">{form.title}</p> : null}
        <ol className="formChain">
          {form.nodes.map((node) => (
            <li key={node}>{node}</li>
          ))}
        </ol>
      </div>
    )
  }

  return (
    <div className="formBlock">
      {form.title ? <p className="formTitle">{form.title}</p> : null}
      <pre className="formSnippet">{form.text}</pre>
    </div>
  )
}

// 阶段详情：这一步在某个实例里的规则与通道
function Stage() {
  const { scope, key } = useParams()
  const instance = getInstance(scope)
  const stage = key ? getStage(key) : undefined
  if (!stage) return <Navigate to={flowPath(instance.key)} replace />

  const order = stageIndex(stage.key)
  const prev = STAGES[order - 2]
  const next = STAGES[order]
  const lanes = lanesOf(instance, stage)
  const outputs = outputsOf(instance, stage)
  const done = doneOf(instance, stage)

  return (
    <main>
      <p className="stageCrumb">
        {instance.name} · {order} / {STAGES.length}
      </p>
      <h2 className="liteSectionTitle">
        {stage.name}
        <span className="stageEn">{stage.en}</span>
      </h2>
      <p className="stageRule">{ruleOf(instance, stage)}</p>

      {lanes.length > 0 ? (
        <div className="formBlock">
          <div className="formTableWrap">
            <table className="formTable">
              <thead>
                <tr>
                  <th>通道</th>
                  <th>怎么成或多久生效</th>
                  <th>准入</th>
                </tr>
              </thead>
              <tbody>
                {lanes.map((lane) => (
                  <tr key={lane.name}>
                    <td>{lane.pending ? `${lane.name} ?` : lane.name}</td>
                    <td>{lane.how}</td>
                    <td>{lane.gate}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      ) : null}

      {/* 形状只挂了有实证的那一套（游戏），别的实例不拿它顶数 */}
      {instance.key === 'game'
        ? stage.forms.map((form, index) => <FormView key={`${form.kind}-${index}`} form={form} />)
        : null}

      {outputs.length > 0 || done ? (
        <dl className="stageMeta">
          {outputs.length > 0 ? (
            <>
              <dt>产出</dt>
              <dd>{outputs.join(' · ')}</dd>
            </>
          ) : null}
          {done ? (
            <>
              <dt>怎么算做完</dt>
              <dd>{done}</dd>
            </>
          ) : null}
        </dl>
      ) : null}

      <nav className="stageNav" aria-label="相邻阶段">
        {prev ? (
          <Link to={stagePath(instance.key, prev.key)} className="stageNavLink">
            ← {prev.name}
          </Link>
        ) : (
          <span />
        )}
        {next ? (
          <Link to={stagePath(instance.key, next.key)} className="stageNavLink">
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
