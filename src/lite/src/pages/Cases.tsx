import { RELEASES } from '../models/release'

// 真题：这一版是被什么推出来的、动了什么、发到哪
function Cases() {
  return (
    <main>
      <h2 className="liteSectionTitle">qtgame-onet 版本线</h2>
      <p className="liteHint">
        八阶段走一遍是一轮，这个游戏走了六轮。每一版都写清是谁把它推出来的——反馈从哪来，就回到流程的哪一步。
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
