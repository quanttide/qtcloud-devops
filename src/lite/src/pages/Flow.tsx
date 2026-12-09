import { Link } from 'react-router-dom'
import { STAGES } from '../models/stage'
import { stagePath } from '../routes'

// 流程图：八阶段一路往下，点一步看那一步的实况
function Flow() {
  return (
    <main>
      <h2 className="liteSectionTitle">八阶段</h2>
      <p className="liteHint">
        一道真题走查：qtgame-onet 从规划走到监控，每一步做了什么、留下什么、哪里还空着。点一步看细节。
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
                <span className="flowGist">{stage.gist}</span>
                <span className="flowOnet">{stage.oneLine}</span>
              </span>
            </Link>
          </li>
        ))}
      </ol>

      <p className="flowLoop">
        监控里的一条反馈（群里「第三关过不去」）就回到第 1 步。这条回流是人把话带回去的，不是指标自动触发。
      </p>
    </main>
  )
}

export default Flow
