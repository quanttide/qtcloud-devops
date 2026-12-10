import './Commands.css'

const GROUPS: [string, string][] = [
  ['build', '构建状态、清理与产物审计'],
  ['test', '测试状态、覆盖率与门禁审计'],
  ['release', '版本审议、预检与三阶段发布'],
  ['deploy', '部署能力生成、就绪度与漂移审计'],
  ['code', '组件同步状态与代码质量审计'],
  ['plan', 'ROADMAP 规划进度与审计'],
  ['contract', '契约查看、校验与 scope 管理'],
  ['doctor', '环境依赖诊断'],
  ['status', '全仓状态一页聚合'],
  ['audit', '全仓审计一页聚合'],
]

function Commands() {
  return (
    <section aria-labelledby="commands-title">
      <h2 id="commands-title">十个命令组</h2>
      <ul className="groups">
        {GROUPS.map(([name, duty]) => (
          <li className="group" key={name}>
            <code className="group-name">qtcloud-devops {name}</code>
            <span className="group-duty">{duty}</span>
          </li>
        ))}
      </ul>
    </section>
  )
}

export default Commands
