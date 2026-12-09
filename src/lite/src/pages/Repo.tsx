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
        <dd>八条规则在 src/models/stage.ts，改数据不动页面；图是 pages/Flow.tsx。</dd>
        <dt>上线</dt>
        <dd>lite.devops.cloud.quanttide.com，推 lite/* tag 由 CI 发；图与配色照 product.cloud 的发布图。</dd>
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
