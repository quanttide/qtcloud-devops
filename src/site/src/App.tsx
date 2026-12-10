import './App.css'
import Lifecycle from './Lifecycle'
import Commands from './Commands'

function App() {
  return (
    <main className="page">
      <header className="hero">
        <p className="eyebrow">QuantTide</p>
        <h1>量潮 DevOps</h1>
        <p className="lede">
          契约驱动的开发发布基础设施。一条流水线管完
          <b> build → test → release → deploy</b>，每一步可查、可审、可回放。
        </p>
        <pre className="install" aria-label="安装命令">
          <code>uv tool install qtcloud-devops-cli</code>
        </pre>
        <p className="sub">
          装完从 <code>qtcloud-devops help</code> 开始。
        </p>
      </header>

      <section aria-labelledby="lenses-title">
        <h2 id="lenses-title">三种视角看同一个仓</h2>
        <div className="lenses">
          <article className="lens">
            <h3>
              <code>status</code> <span className="lens-when">现在</span>
            </h3>
            <p>每个 scope 发到哪、还差几个未发布提交，一页聚合。</p>
          </article>
          <article className="lens">
            <h3>
              <code>audit</code> <span className="lens-when">过去</span>
            </h3>
            <p>历史 tag、Release、CHANGELOG 对契约逐条对账，违规现形：</p>
            <p className="lights" aria-label="审计三色">
              <span className="light pass">✓ 通过</span>
              <span className="light fail">✗ 违规</span>
              <span className="light warn">⚠ 警告</span>
            </p>
          </article>
          <article className="lens">
            <h3>
              <code>publish</code> <span className="lens-when">将要</span>
            </h3>
            <p>
              Plan 只读 → Confirm 确认 → Execute 只写，三阶段幂等，失败可原地重跑。
            </p>
          </article>
        </div>
      </section>

      <Lifecycle />

      <Commands />

      <footer>
        <a href="https://github.com/quanttide/qtcloud-devops" rel="noreferrer">
          github.com/quanttide/qtcloud-devops
        </a>
        <span className="foot-note">
          技能随 CLI 发布于 <code>assets/skills/</code>
        </span>
      </footer>
    </main>
  )
}

export default App
