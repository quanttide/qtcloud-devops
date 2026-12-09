import { RELEASES } from '../models/release'

// 真题：六轮，每轮谁推的、动了什么、发到哪
function Cases() {
  return (
    <main>
      <h2 className="liteSectionTitle">六轮</h2>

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
