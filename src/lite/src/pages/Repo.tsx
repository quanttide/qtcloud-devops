import { EDGE, PROJECTS, TRIGGER } from '../models/project'
import './Repo.css'

// 本页只有一个内容：每个项目一张卡——仓库是源，边（GitHub Actions）分到官网与 TapTap
function Repo() {
  return (
    <main className="repoList">
      {PROJECTS.map((p) => (
        <section className="projCard" key={p.key}>
          <header className="projHead">
            <h2>{p.name}</h2>
            <span className="projRepo">{p.repo}</span>
          </header>

          <div className="fork">
            <a className="node nodeRepo" href={p.url} target="_blank" rel="noreferrer">
              <span className="nodeRole">GitHub 仓库</span>
              <span className="nodeAddr">{p.url.replace('https://', '')}</span>
            </a>

            <div className="edge" aria-hidden="true">
              <span className="edgeLine" />
              <span className="edgeLabel">
                {EDGE}
                <span className="edgeTrigger">触发：{TRIGGER}</span>
              </span>
            </div>

            <div className="targets">
              {p.targets.map((t) => (
                <a className="node nodeTarget" href={t.url} target="_blank" rel="noreferrer" key={t.label}>
                  <span className="nodeRole">{t.label}</span>
                  <span className="nodeAddr">{t.url.replace(/^https?:\/\//, '')}</span>
                  {t.note && <span className="nodeNote">{t.note}</span>}
                </a>
              ))}
            </div>
          </div>
        </section>
      ))}
    </main>
  )
}

export default Repo
