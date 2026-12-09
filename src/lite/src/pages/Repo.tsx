// 本仓：三行说清这个端是谁、内容从哪来、怎么跑
const COMMANDS = [
  { cmd: 'npm install', what: '装依赖' },
  { cmd: 'npm run dev', what: '本地预览（--host 0.0.0.0）' },
  { cmd: 'npm run build', what: 'tsc -b && vite build' },
  { cmd: 'npm run lint', what: 'eslint .' },
  { cmd: 'npm test', what: 'vitest run' },
]

function Repo() {
  return (
    <main>
      <h2 className="liteSectionTitle">本仓</h2>

      <dl className="stageMeta">
        <dt>是谁</dt>
        <dd>量潮 DevOps 的轻端：手机上看八阶段规则，只看不写。写入在命令行与工作台。</dd>
        <dt>数据</dt>
        <dd>规则在 src/models/stage.ts，版本线在 src/models/release.ts，改数据不动页面。</dd>
        <dt>上线</dt>
        <dd>没上。桶与 CDN 域名未建，deploy-lite.yml 只认 lite/* tag。</dd>
      </dl>

      <div className="formBlock">
        <p className="formTitle">命令</p>
        <div className="formTableWrap">
          <table className="formTable">
            <thead>
              <tr>
                <th>命令</th>
                <th>做什么</th>
              </tr>
            </thead>
            <tbody>
              {COMMANDS.map((item) => (
                <tr key={item.cmd}>
                  <td>
                    <code>{item.cmd}</code>
                  </td>
                  <td>{item.what}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </main>
  )
}

export default Repo
