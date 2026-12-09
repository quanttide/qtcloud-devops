import { Link } from 'react-router-dom'
import { STAGES } from '../models/stage'
import { stagePath } from '../routes'

// 流程图：一根主轴串八步，部署在轴上分成两条通道，末端一条回流箭头回到第一步
function Flow() {
  return (
    <main>
      <ol className="pipe">
        {STAGES.map((stage, index) => (
          <li key={stage.key} className={`pipeStep${stage.key === 'monitor' ? ' pipeStep--hollow' : ''}`}>
            <span className="pipeNo">{index + 1}</span>

            <Link to={stagePath(stage.key)} className="pipeNode">
              <span className="pipeName">{stage.name}</span>
              <span className="pipeRule">{stage.rule}</span>
            </Link>

            {stage.lanes ? (
              <ul className="pipeLanes">
                {stage.lanes.map((lane) => (
                  <li key={lane.name} className="pipeLane">
                    <span className="laneName">{lane.name}</span>
                    <span className="laneLag">{lane.lag}</span>
                    <span className="laneGate">{lane.gate}</span>
                  </li>
                ))}
              </ul>
            ) : null}
          </li>
        ))}
      </ol>

      <div className="pipeLoop">
        <span className="pipeNo pipeNo--loop">↺</span>
        <span className="pipeLoopText">⑧ → ① 群里的反馈就是信号</span>
      </div>
    </main>
  )
}

export default Flow
