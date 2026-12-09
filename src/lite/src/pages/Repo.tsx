// 本仓：只有一张命令表，不写自述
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
      <div className="formBlock">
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
