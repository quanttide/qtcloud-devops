import { Link } from 'react-router-dom'
import { STAGES } from '../models/stage'
import { stagePath } from '../routes'

// 流程图：八阶段的规则一路往下，点一步看那一步的规则怎么落地
function Flow() {
  return (
    <main>
      <h2 className="liteSectionTitle">八阶段规则</h2>
      <p className="liteHint">
        一条阶段一条规则：这一步做什么、留下什么、怎么算做完。点开看规则条目与判据，例证取自 qtgame-onet 走过的六版。
      </p>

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

      <p className="flowLoop">
        最后一步回到第一步：群里的一条反馈就是监控信号，收进下一版清单——这一步是人做的，不是指标自动触发。
      </p>
    </main>
  )
}

export default Flow
