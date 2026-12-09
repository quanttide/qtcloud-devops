// 本仓：这个轻端自己是谁、内容从哪来、怎么跑
const COMMANDS = [
  { cmd: 'npm install', what: '装依赖' },
  { cmd: 'npm run dev', what: '本地预览（带 --host 0.0.0.0，手机同网段可看）' },
  { cmd: 'npm run build', what: 'tsc -b && vite build，产物在 dist/' },
  { cmd: 'npm run lint', what: 'eslint .' },
  { cmd: 'npm test', what: 'vitest run' },
]

function Repo() {
  return (
    <main>
      <h2 className="liteSectionTitle">这个端是什么</h2>
      <p className="liteHint">
        量潮 DevOps 的轻端入口：手机上一屏一屏看八阶段规则，只看不写。写入仍然在 qtcloud-devops 的命令行与工作台里做。
      </p>

      <section className="stageBlock">
        <h3 className="stageLabel">内容从哪来</h3>
        <p className="stageText">
          规则是从 qtgame-onet 六版实践里读出来的，不是通用教程：每条规则挂一句例证，取自那个仓的 README、CHANGELOG
          与 workflow。改规则或换例证，只改数据文件（<code>src/models/</code>），页面不动。
        </p>
      </section>

      <section className="stageBlock">
        <h3 className="stageLabel">命令</h3>
        <ul className="stageList">
          {COMMANDS.map((item) => (
            <li key={item.cmd}>
              <code>{item.cmd}</code> — {item.what}
            </li>
          ))}
        </ul>
      </section>

      <section className="stageBlock">
        <h3 className="stageLabel">发布了没有</h3>
        <p className="stageText">
          没有。桶与 CDN 域名还没建，<code>deploy-lite.yml</code> 先写好：推 <code>lite/*</code> tag 才构建上传。
        </p>
      </section>
    </main>
  )
}

export default Repo
