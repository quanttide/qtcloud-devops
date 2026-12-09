import { Link, Navigate, useParams } from 'react-router-dom'
import { STAGES, getStage, stageIndex, type Form } from '../models/stage'
import { ROUTE_PATHS, stagePath } from '../routes'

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

// 阶段详情：一句话规则 + 形状 + 产物 / 判据 / 例证三行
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
        {order} / {STAGES.length}
      </p>
      <h2 className="liteSectionTitle">
        {stage.name}
        <span className="flowEn">{stage.en}</span>
      </h2>
      <p className="stageRule">{stage.rule}</p>

      {stage.forms.map((form, index) => (
        <FormView key={`${form.kind}-${index}`} form={form} />
      ))}

      <dl className="stageMeta">
        <dt>留下</dt>
        <dd>{stage.outputs.join(' · ')}</dd>
        <dt>判据</dt>
        <dd>{stage.gate}</dd>
        <dt>例证</dt>
        <dd>{stage.evidence}</dd>
      </dl>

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
