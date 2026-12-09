import { Link } from 'react-router-dom'
import { STAGES } from '../models/stage'
import { stagePath } from '../routes'

// 流程图：八条规则一路往下，末端回到第一步
function Flow() {
  return (
    <main>
      <h2 className="liteSectionTitle">八阶段规则</h2>

      <ol className="flow">
        {STAGES.map((stage, index) => (
          <li key={stage.key} className="flowStep">
            <Link to={stagePath(stage.key)} className="flowCard">
              <span className="flowNo">{index + 1}</span>
              <span className="flowBody">
                <span className="flowName">
                  {stage.name}
                  <span className="flowEn">{stage.en}</span>
                </span>
                <span className="flowRule">{stage.rule}</span>
              </span>
            </Link>
          </li>
        ))}
      </ol>

      <Link to={stagePath('plan')} className="flowLoop">
        <span className="flowNo flowNo--loop">↺</span>
        <span className="flowBody">
          <span className="flowName">⑧ → ①</span>
          <span className="flowRule">群里的反馈就是监控信号，直接回到规划</span>
        </span>
      </Link>
    </main>
  )
}

export default Flow
