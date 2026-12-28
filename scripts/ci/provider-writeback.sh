#!/bin/bash
# deploy-provider CI 回写 provider：镜像构建并部署后，把本次发布的事实写回 provider，
# 不再手工从 CI 日志抄 ACR digest 再逐条 curl。
#
# 写入内容（写鉴权：Bearer 令牌；创建 / 发布类 POST 带 Idempotency-Key 便于同一次运行内重试重放）：
#   1. artifact  PUT /repos/{repo}/scopes/{scope}/versions/{version}/artifact（ACR 镜像 digest 与 location）
#   2. revision  PUT .../revision（本次版本 CHANGELOG 段作为 notes）
#   3. use-case  PUT .../use-case（仓库内能力快照 JSON；条目缺 evidence 时用 CI 运行地址补齐）
#   4. release   确保 {scope}/{version} 的 staged 记录存在，再 POST /releases/{id}/publish 回写 published
#                （账本四件套不全时 publish 返回 409：打 warning 但不让已完成的部署失败）
#
# 用法（在仓库根目录执行）：
#   PROVIDER_URL=https://<fc-url> ACCESS_TOKEN=<qtcloud-auth PAT> \
#   VERSION=v0.1.0-beta.5 IMAGE=<registry>/quanttide/qtcloud-devops-provider:v0.1.0-beta.5-abc1234 \
#   DIGEST=sha256:... RUN_URL=https://github.com/.../actions/runs/123 \
#   bash scripts/ci/provider-writeback.sh
#
# 可选环境变量：REPO（默认 qtcloud-devops）、SCOPE（默认 provider）、
#   ARTIFACT_NAME（默认 qtcloud-devops-provider）、ARTIFACT_KIND（默认 container-image）、
#   CHANGELOG_FILE（默认 src/provider/CHANGELOG.md）、USE_CASE_FILE（默认 src/provider/use-cases.json）、
#   IDEMPOTENCY_SCOPE（默认 local；CI 传 <run_id>-<run_attempt>）、DRY_RUN=1（只打印请求不发网络）。
#
# 写鉴权：CI 需配置 secret `QTCLOUD_DEVOPS_TOKEN`（qtcloud-auth 令牌）；workflow 在缺失时跳过本步骤。

set -euo pipefail

PROVIDER_URL="${PROVIDER_URL:?缺少 PROVIDER_URL（provider 直连或网关地址）}"
ACCESS_TOKEN="${ACCESS_TOKEN:?缺少 ACCESS_TOKEN（qtcloud-auth 令牌）}"
VERSION="${VERSION:?缺少 VERSION（如 v0.1.0-beta.5，不带 scope 前缀）}"

REPO="${REPO:-qtcloud-devops}"
SCOPE="${SCOPE:-provider}"
ARTIFACT_NAME="${ARTIFACT_NAME:-qtcloud-devops-provider}"
ARTIFACT_KIND="${ARTIFACT_KIND:-container-image}"
CHANGELOG_FILE="${CHANGELOG_FILE:-src/provider/CHANGELOG.md}"
USE_CASE_FILE="${USE_CASE_FILE:-src/provider/use-cases.json}"
IDEMPOTENCY_SCOPE="${IDEMPOTENCY_SCOPE:-local}"
DRY_RUN="${DRY_RUN:-0}"

IMAGE="${IMAGE:-}"
DIGEST="${DIGEST:-}"
RUN_URL="${RUN_URL:-}"

# 版本号格式与 provider versiontag 同口径（不带 scope 前缀）。
if ! [[ "$VERSION" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]]; then
  echo "ERROR: 版本号格式错误：$VERSION（期望 vX.Y.Z 或 vX.Y.Z-prerelease，不带 scope 前缀）" >&2
  exit 1
fi

PROVIDER_URL="${PROVIDER_URL%/}"
BASE_PATH="/repos/$REPO/scopes/$SCOPE/versions/$VERSION"
FULL_VERSION="$SCOPE/$VERSION"
TMP_BODY="$(mktemp)"
trap 'rm -f "$TMP_BODY"' EXIT

# api <method> <path> [body] [idempotency_key]
# 结果落在 API_STATUS / API_BODY；curl 失败直接退出。
api() {
  local method="$1" path="$2" body="${3:-}" idem="${4:-}"
  local -a args=(-sS -m 60 -o "$TMP_BODY" -w '%{http_code}' -X "$method" "$PROVIDER_URL$path")
  if [ -n "$body" ]; then
    args+=(-H 'Content-Type: application/json' --data-binary "$body")
  fi
  if [ -n "$idem" ]; then
    args+=(-H "Idempotency-Key: $idem")
  fi
  args+=(-H "Authorization: Bearer $ACCESS_TOKEN")
  if [ "$DRY_RUN" = "1" ]; then
    echo "[dry-run] $method $path${body:+ body=$body}${idem:+ idempotency-key=$idem}"
    API_STATUS=200
    API_BODY='{}'
    return 0
  fi
  if ! API_STATUS="$(curl "${args[@]}")"; then
    echo "ERROR: 请求 $method $path 失败（provider 不可达）" >&2
    exit 1
  fi
  API_BODY="$(cat "$TMP_BODY")"
}

# 幂等键按次运行隔离：同一次运行内重试可重放，跨运行 / 跨 attempt 不复用（避免重放旧 409）。
idem_key() {
  printf 'provider-writeback:%s:%s:%s' "$VERSION" "$IDEMPOTENCY_SCOPE" "$1"
}

# 取 CHANGELOG 中该版本的段落正文（去掉标题行）；找不到时输出空。
extract_notes() {
  python3 - "$CHANGELOG_FILE" "$VERSION" <<'PY'
import sys

path, version = sys.argv[1], sys.argv[2]
title = "## [" + version.lstrip("v") + "]"
try:
    lines = open(path, encoding="utf-8").read().splitlines()
except OSError:
    sys.exit(0)
out, inside = [], False
for line in lines:
    if line.startswith(title):
        inside = True
        continue
    if inside and line.startswith("## ["):
        break
    if inside:
        out.append(line)
print("\n".join(out).strip())
PY
}

NOTES="$(extract_notes)"
if [ -z "$NOTES" ]; then
  echo "::warning::未在 $CHANGELOG_FILE 找到版本 $VERSION 的段落，跳过 revision 与 release 说明的写入"
fi

# ---- 1. artifact：ACR 镜像 digest 与 location ----
if [ -z "$DIGEST" ] || [ -z "$IMAGE" ]; then
  echo "::warning::缺少 DIGEST 或 IMAGE，跳过 artifact 上报"
else
  artifact_body="$(python3 - "$ARTIFACT_NAME" "$ARTIFACT_KIND" "$DIGEST" "$IMAGE" <<'PY'
import json, sys

name, kind, digest, image = sys.argv[1:5]
print(json.dumps({
    "artifacts": [{"name": name, "kind": kind, "digest": digest, "location": image}],
    "reported_by": "ci",
}, ensure_ascii=False))
PY
)"
  api PUT "$BASE_PATH/artifact" "$artifact_body"
  if [ "$API_STATUS" -ge 400 ]; then
    echo "ERROR: artifact 上报失败（$API_STATUS）：$API_BODY" >&2
    exit 1
  fi
  echo "artifact 已上报（$API_STATUS）：$ARTIFACT_NAME@${DIGEST:0:19}…"
fi

# ---- 2. revision：本次版本 CHANGELOG 段作为 notes ----
if [ -n "$NOTES" ]; then
  revision_body="$(python3 - "$NOTES" <<'PY'
import json, sys

print(json.dumps({"notes": sys.argv[1], "reported_by": "ci"}, ensure_ascii=False))
PY
)"
  api PUT "$BASE_PATH/revision" "$revision_body"
  if [ "$API_STATUS" -ge 400 ]; then
    echo "ERROR: revision 上报失败（$API_STATUS）：$API_BODY" >&2
    exit 1
  fi
  echo "revision 已上报（$API_STATUS）"
fi

# ---- 3. use-case：仓库内能力快照（缺 evidence 时用 CI 运行地址补齐） ----
if [ ! -f "$USE_CASE_FILE" ]; then
  echo "::warning::未找到能力快照 $USE_CASE_FILE，跳过 use-case 上报"
else
  USE_CASE_ERR=0
  use_case_body="$(python3 - "$USE_CASE_FILE" "$RUN_URL" <<'PY'
import json, sys

path, run_url = sys.argv[1], sys.argv[2]
try:
    data = json.load(open(path, encoding="utf-8"))
except (OSError, ValueError):
    sys.exit(2)
if not isinstance(data, dict) or not isinstance(data.get("cases"), list):
    sys.exit(3)
for case in data["cases"]:
    if isinstance(case, dict) and not case.get("evidence") and run_url:
        case["evidence"] = run_url
data["reported_by"] = "ci"
print(json.dumps(data, ensure_ascii=False))
PY
)" || USE_CASE_ERR=$?
  if [ "$USE_CASE_ERR" -ne 0 ]; then
    echo "::warning::$USE_CASE_FILE 不是合法的能力快照（{cases: [...]}），跳过 use-case 上报"
  else
    api PUT "$BASE_PATH/use-case" "$use_case_body"
    if [ "$API_STATUS" -ge 400 ]; then
      echo "ERROR: use-case 上报失败（$API_STATUS）：$API_BODY" >&2
      exit 1
    fi
    echo "use-case 已上报（$API_STATUS）"
  fi
fi

# ---- 4. release：确保 staged 记录存在，再回写 published ----
release_notes="$NOTES"
if [ -z "$release_notes" ]; then
  release_notes="CI 构建并部署 $VERSION"
fi

api GET "/releases?repo=$REPO&scope=$SCOPE"
if [ "$API_STATUS" != "200" ]; then
  echo "::warning::读取发布记录失败（$API_STATUS）：$API_BODY"
else
  find_release() {
    python3 - "$API_BODY" "$FULL_VERSION" <<'PY'
import json, sys

try:
    records = json.loads(sys.argv[1])
except ValueError:
    records = []
for rec in records if isinstance(records, list) else []:
    if rec.get("version") == sys.argv[2]:
        print(rec.get("id", ""), rec.get("status", ""))
        break
PY
  }
  read -r RELEASE_ID RELEASE_STATUS <<< "$(find_release)" || true

  if [ -z "${RELEASE_STATUS:-}" ]; then
    create_body="$(python3 - "$REPO" "$SCOPE" "$FULL_VERSION" "$release_notes" <<'PY'
import json, sys

repo, scope, version, notes = sys.argv[1:5]
print(json.dumps({
    "repo": repo, "scope": scope, "version": version,
    "notes": notes, "status": "staged", "reported_by": "ci",
}, ensure_ascii=False))
PY
)"
    api POST "/releases" "$create_body" "$(idem_key release-create)"
    if [ "$API_STATUS" -eq 200 ] || [ "$API_STATUS" -eq 201 ]; then
      RELEASE_ID="$(python3 - "$API_BODY" <<'PY'
import json, sys

try:
    print(json.loads(sys.argv[1]).get("id", ""))
except ValueError:
    print("")
PY
)"
      RELEASE_STATUS="staged"
      echo "release 记录已创建（$API_STATUS）：$FULL_VERSION（$RELEASE_ID）"
    elif [ "$API_STATUS" -eq 409 ]; then
      # 并发创建：回读一次拿 id。
      api GET "/releases?repo=$REPO&scope=$SCOPE"
      read -r RELEASE_ID RELEASE_STATUS <<< "$(find_release)" || true
    else
      echo "::warning::创建发布记录失败（$API_STATUS）：$API_BODY"
    fi
  fi

  case "${RELEASE_STATUS:-}" in
    published)
      echo "release 已是 published：$FULL_VERSION（$RELEASE_ID）"
      ;;
    yanked)
      echo "::warning::release 记录已 yanked，跳过发布回写：$FULL_VERSION（$RELEASE_ID）"
      ;;
    staged)
      if [ -n "${RELEASE_ID:-}" ]; then
        api POST "/releases/$RELEASE_ID/publish" "" "$(idem_key release-publish)"
        if [ "$API_STATUS" -eq 200 ]; then
          echo "release 已回写 published：$FULL_VERSION（$RELEASE_ID）"
        elif [ "$API_STATUS" -eq 409 ]; then
          echo "::warning::release 发布就绪检查未通过（$API_STATUS）：$API_BODY（补齐账本后重试 POST /releases/$RELEASE_ID/publish）"
        else
          echo "::warning::release 发布回写失败（$API_STATUS）：$API_BODY"
        fi
      fi
      ;;
    *)
      echo "::warning::未取得发布记录（$FULL_VERSION），跳过 release 状态回写"
      ;;
  esac
fi

echo "provider 回写完成：$REPO/$SCOPE/$VERSION"
