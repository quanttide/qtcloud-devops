import { RELEASES } from '../models/release'

// 真题：规划规则的例证——每一版是被哪条反馈推出来的、动了什么、发到哪
function Cases() {
  return (
    <main>
      <h2 className="liteSectionTitle">qtgame-onet 版本线</h2>
      <p className="liteHint">
        八阶段走一遍是一轮，这个游戏走了六轮。每一版都写清是谁把它推出来的——规划那条规则（把反馈收成本版清单）就是在这六轮里立住的。
      </p>

      <ol className="releaseList">
        {RELEASES.map((release) => (
          <li key={release.version} className="release">
            <p className="releaseHead">
              <span className="releaseVersion">{release.version}</span>
              <span className="releaseShipped">{release.shipped}</span>
            </p>
            <p className="releaseLine">
              <span className="releaseTag">谁推的</span>
              {release.trigger}
            </p>
            <p className="releaseLine">
              <span className="releaseTag">动了什么</span>
              {release.change}
            </p>
          </li>
        ))}
      </ol>
    </main>
  )
}

export default Cases
