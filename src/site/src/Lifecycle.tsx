import './Lifecycle.css'

const STAGES = [
  {
    name: 'build',
    duty: '编译与产物',
    cmd: 'cargo build --release',
    tone: 'tone-blue',
  },
  {
    name: 'test',
    duty: '测试与覆盖率门禁',
    cmd: 'cargo test',
    tone: 'tone-green',
  },
  {
    name: 'release',
    duty: '版本审议与三阶段发布',
    cmd: 'release publish',
    tone: 'tone-amber',
  },
  {
    name: 'deploy',
    duty: '部署能力与漂移审计',
    cmd: 'deploy init · audit',
    tone: 'tone-red',
  },
]

function Lifecycle() {
  return (
    <section aria-labelledby="lifecycle-title">
      <h2 id="lifecycle-title">一条流水线</h2>
      <ol className="stages">
        {STAGES.map((s, i) => (
          <li className={`stage ${s.tone}`} key={s.name}>
            <span className="stage-index">{i + 1}</span>
            <h3>{s.name}</h3>
            <p className="stage-duty">{s.duty}</p>
            <code className="stage-cmd">{s.cmd}</code>
          </li>
        ))}
      </ol>
      <p className="lifecycle-note">
        四段共享同一份契约：<code>.quanttide/devops/contract.yaml</code> 定义 scope、
        阶段与阈值——工具不满足需求时先扩展工具，再通过工具执行。
      </p>
    </section>
  )
}

export default Lifecycle
