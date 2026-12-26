#!/bin/bash
# qtcloud-devops API 网关部署脚本（幂等）——将请求转发到 FC。
#
# 用法：
#   export ALIYUN_ACCESS_KEY_ID=...
#   export ALIYUN_ACCESS_KEY_SECRET=...
#   QTCLOUD_DEVOPS_FC=https://<fc-fn>.<region>.fcapp.run bash scripts/api-gateway/deploy.sh
#
# 对外路径统一为 /qtcloud-devops/*，provider 后端为 /*（路由直挂，不带 /api 前缀）：
# 契约 /contract、注册表 /repos/*、规划 /…/plan、修订 /…/revision、制品 /…/artifact、
# 用例 /…/use-case、部署 /…/deployment、依赖 /…/dependencies 与 /…/dependents、
# 发布记录 /releases/* 与健康检查 /healthz。
#
# 鉴权头必须显式透传：API 网关默认不透传 Authorization，需声明 RequestParameter
# (Location=HEAD) 并用 ServiceParametersMap 映射到后端同名头，否则 provider 收不到凭据。
# 查询参数同理：需要声明 RequestParameter (Location=QUERY) 并映射，否则网关会丢掉
# ?scope=...&status=...（发布记录列表按 scope / status 过滤）。
#
# 两个已知坑（改脚本时别踩）：
#   1. modify-api 是全量替换：未传的参数集合会被清空。所以对已存在的 API 一律用
#      modify-api 推送完整期望配置，而不是「路径没变就跳过」。
#   2. modify-api 不传 --auth-type 会把 AuthType 默认改成 APP，网关转而要求 X-Ca-Key。
#      必须显式 --auth-type ANONYMOUS。切勿同时传 --app-code-auth-type（CLI 参数串味会
#      报 InvalidappCodeAuthType）。
set -euo pipefail

GROUP_NAME=qtcloud
REGION=cn-hangzhou

# 后端 FC 地址（从 terraform output provider_http_url 获取，或用环境变量覆盖）
QTCLOUD_DEVOPS_FC="${QTCLOUD_DEVOPS_FC:-https://qtcloudprovider-yqmmfkuehl.cn-hangzhou.fcapp.run}"

aliyun_retry() {
  local out
  for i in $(seq 1 8); do
    out=$("$@" 2>&1) && ! echo "$out" | grep -q "i/o timeout\|lookup" && { echo "$out"; return 0; }
    sleep 2
  done
  local command_text="$*"
  echo "FAILED: $command_text" >&2
  return 1
}

GROUP_ID=$(aliyun_retry aliyun cloudapi DescribeApiGroups --PageNumber 1 --PageSize 100 |
  python3 -c "
import json,sys
d=json.load(sys.stdin)
for g in d.get('ApiGroupAttributes',{}).get('ApiGroupAttribute',[]):
    if g['GroupName']=='$GROUP_NAME': print(g['GroupId'])
" || true)
if [ -z "$GROUP_ID" ]; then
  echo "ERROR: group $GROUP_NAME not found"
  exit 1
fi
echo "group: $GROUP_ID"

# 每行：ApiName|方法|请求路径|后端路径|是否需要鉴权头(1/0)|查询参数(逗号分隔，可空)
APIS=(
  # 健康检查与契约
  "qtcloud-devops-healthz|GET|/qtcloud-devops/healthz|/healthz|1"
  "qtcloud-devops-contract|GET|/qtcloud-devops/contract|/contract|1"
  # registry：仓库 → scope → 版本
  "qtcloud-devops-repos|GET|/qtcloud-devops/repos|/repos|1"
  "qtcloud-devops-repos-post|POST|/qtcloud-devops/repos|/repos|1"
  "qtcloud-devops-repo|GET|/qtcloud-devops/repos/{repo}|/repos/{repo}|1"
  "qtcloud-devops-repo-scopes|GET|/qtcloud-devops/repos/{repo}/scopes|/repos/{repo}/scopes|1"
  "qtcloud-devops-repo-scopes-post|POST|/qtcloud-devops/repos/{repo}/scopes|/repos/{repo}/scopes|1"
  "qtcloud-devops-repo-scope|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}|/repos/{repo}/scopes/{scope}|1"
  "qtcloud-devops-repo-scope-patch|PATCH|/qtcloud-devops/repos/{repo}/scopes/{scope}|/repos/{repo}/scopes/{scope}|1"
  "qtcloud-devops-repo-scope-versions|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions|/repos/{repo}/scopes/{scope}/versions|1"
  "qtcloud-devops-repo-scope-versions-post|POST|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions|/repos/{repo}/scopes/{scope}/versions|1"
  "qtcloud-devops-repo-scope-version|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}|/repos/{repo}/scopes/{scope}/versions/{version}|1"
  # plan：版本规划与条目
  "qtcloud-devops-repo-scope-plans|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/plans|/repos/{repo}/scopes/{scope}/plans|1"
  "qtcloud-devops-repo-scope-version-plan|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan|/repos/{repo}/scopes/{scope}/versions/{version}/plan|1"
  "qtcloud-devops-repo-scope-version-plan-post|POST|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan|/repos/{repo}/scopes/{scope}/versions/{version}/plan|1"
  "qtcloud-devops-repo-scope-version-plan-delete|DELETE|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan|/repos/{repo}/scopes/{scope}/versions/{version}/plan|1"
  "qtcloud-devops-repo-scope-version-plan-items-post|POST|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan/items|/repos/{repo}/scopes/{scope}/versions/{version}/plan/items|1"
  "qtcloud-devops-repo-scope-version-plan-item-patch|PATCH|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}|/repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}|1"
  "qtcloud-devops-repo-scope-version-plan-item-delete|DELETE|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}|/repos/{repo}/scopes/{scope}/versions/{version}/plan/items/{item_id}|1"
  "qtcloud-devops-repo-scope-version-plan-clean|POST|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/plan/clean|/repos/{repo}/scopes/{scope}/versions/{version}/plan/clean|1"
  # revision：代码修订登记
  "qtcloud-devops-repo-scope-revisions|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/revisions|/repos/{repo}/scopes/{scope}/revisions|1"
  "qtcloud-devops-repo-scope-version-revision|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/revision|/repos/{repo}/scopes/{scope}/versions/{version}/revision|1"
  "qtcloud-devops-repo-scope-version-revision-put|PUT|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/revision|/repos/{repo}/scopes/{scope}/versions/{version}/revision|1"
  "qtcloud-devops-repo-scope-version-revision-delete|DELETE|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/revision|/repos/{repo}/scopes/{scope}/versions/{version}/revision|1"
  # artifact：构建制品登记
  "qtcloud-devops-repo-scope-artifacts|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/artifacts|/repos/{repo}/scopes/{scope}/artifacts|1"
  "qtcloud-devops-repo-scope-version-artifact|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/artifact|/repos/{repo}/scopes/{scope}/versions/{version}/artifact|1"
  "qtcloud-devops-repo-scope-version-artifact-put|PUT|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/artifact|/repos/{repo}/scopes/{scope}/versions/{version}/artifact|1"
  "qtcloud-devops-repo-scope-version-artifact-delete|DELETE|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/artifact|/repos/{repo}/scopes/{scope}/versions/{version}/artifact|1"
  # use case：用例与验证结论
  "qtcloud-devops-repo-scope-use-cases|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/use-cases|/repos/{repo}/scopes/{scope}/use-cases|1"
  "qtcloud-devops-repo-scope-version-use-case|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/use-case|/repos/{repo}/scopes/{scope}/versions/{version}/use-case|1"
  "qtcloud-devops-repo-scope-version-use-case-put|PUT|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/use-case|/repos/{repo}/scopes/{scope}/versions/{version}/use-case|1"
  "qtcloud-devops-repo-scope-version-use-case-delete|DELETE|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/use-case|/repos/{repo}/scopes/{scope}/versions/{version}/use-case|1"
  # deployment：部署登记
  "qtcloud-devops-repo-scope-deployments|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/deployments|/repos/{repo}/scopes/{scope}/deployments|1"
  "qtcloud-devops-repo-scope-version-deployment|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/deployment|/repos/{repo}/scopes/{scope}/versions/{version}/deployment|1"
  "qtcloud-devops-repo-scope-version-deployment-put|PUT|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/deployment|/repos/{repo}/scopes/{scope}/versions/{version}/deployment|1"
  "qtcloud-devops-repo-scope-version-deployment-delete|DELETE|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/deployment|/repos/{repo}/scopes/{scope}/versions/{version}/deployment|1"
  # dependency：跨仓库 scope 依赖登记与反向查询
  "qtcloud-devops-repo-scope-dependencies|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/dependencies|/repos/{repo}/scopes/{scope}/dependencies|1"
  "qtcloud-devops-repo-scope-version-dependencies|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/dependencies|/repos/{repo}/scopes/{scope}/versions/{version}/dependencies|1"
  "qtcloud-devops-repo-scope-version-dependencies-put|PUT|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/dependencies|/repos/{repo}/scopes/{scope}/versions/{version}/dependencies|1"
  "qtcloud-devops-repo-scope-version-dependencies-delete|DELETE|/qtcloud-devops/repos/{repo}/scopes/{scope}/versions/{version}/dependencies|/repos/{repo}/scopes/{scope}/versions/{version}/dependencies|1"
  "qtcloud-devops-repo-scope-dependents|GET|/qtcloud-devops/repos/{repo}/scopes/{scope}/dependents|/repos/{repo}/scopes/{scope}/dependents|1"
  # release：发布记录与状态机
  "qtcloud-devops-releases|GET|/qtcloud-devops/releases|/releases|1|scope,status"
  "qtcloud-devops-releases-post|POST|/qtcloud-devops/releases|/releases|1"
  "qtcloud-devops-release|GET|/qtcloud-devops/releases/{id}|/releases/{id}|1"
  "qtcloud-devops-release-publish|POST|/qtcloud-devops/releases/{id}/publish|/releases/{id}/publish|1"
  "qtcloud-devops-release-retire|POST|/qtcloud-devops/releases/{id}/retire|/releases/{id}/retire|1"
)

# 参数映射：需要鉴权头或查询参数时，生成请求参数、服务参数与映射三段 JSON。
build_params() {
  python3 - "$1" "$2" <<'PY'
import json, sys
req, svc, mapping = [], [], []
if sys.argv[1] == "1":
    req.append({"ApiParameterName":"Authorization","Location":"HEAD","ParameterType":"String","Required":"OPTIONAL","DefaultValue":""})
    svc.append({"ServiceParameterName":"Authorization","Location":"HEAD","ParameterType":"STRING","ParameterCatalog":"REQUEST"})
    mapping.append({"ServiceParameterName":"Authorization","RequestParameterName":"Authorization"})
for name in [x for x in sys.argv[2].split(",") if x]:
    req.append({"ApiParameterName":name,"Location":"QUERY","ParameterType":"String","Required":"OPTIONAL","DefaultValue":""})
    svc.append({"ServiceParameterName":name,"Location":"QUERY","ParameterType":"STRING","ParameterCatalog":"REQUEST"})
    mapping.append({"ServiceParameterName":name,"RequestParameterName":name})
for item in (req, svc, mapping):
    print(json.dumps(item, ensure_ascii=False, separators=(",", ":")))
PY
}

for entry in "${APIS[@]}"; do
  IFS='|' read -r name method reqpath svcpath need_auth query <<< "$entry"
  SUMMARY=$(aliyun_retry aliyun cloudapi DescribeApis --GroupId "$GROUP_ID" --ApiName "$name" --PageNumber 1 --PageSize 100)
  API_ID=$(printf '%s' "$SUMMARY" | python3 -c "
import json,sys
d=json.load(sys.stdin)
for a in d.get('ApiSummarys',{}).get('ApiSummary',[]):
    if a['ApiName']=='$name': print(a['ApiId']); break
" || true)

  REQ="{\"RequestProtocol\":\"HTTPS\",\"RequestHttpMethod\":\"$method\",\"RequestPath\":\"$reqpath\",\"BodyFormat\":\"STREAM\"}"
  SVC="{\"ServiceProtocol\":\"HTTP\",\"ServiceAddress\":\"$QTCLOUD_DEVOPS_FC\",\"ServicePath\":\"$svcpath\",\"ServiceHttpMethod\":\"$method\",\"Mock\":\"FALSE\",\"ContentTypeCatagory\":\"CLIENT\",\"ServiceTimeout\":60}"

  # 需要鉴权头或查询参数时，带上三段参数映射。
  if [ "$need_auth" = "1" ] || [ -n "$query" ]; then
    mapfile -t PARAM_SETS < <(build_params "$need_auth" "$query")
    REQ_PARAMS="${PARAM_SETS[0]}"
    SVC_PARAMS="${PARAM_SETS[1]}"
    SVC_MAP="${PARAM_SETS[2]}"
    PARAMS_ARGS=(--request-parameters "$REQ_PARAMS" --service-parameters "$SVC_PARAMS" --service-parameters-map "$SVC_MAP")
  else
    PARAMS_ARGS=()
  fi

  if [ -n "$API_ID" ]; then
    # 已存在：全量推送期望配置（modify-api 全量替换，必须显式 ANONYMOUS）
    aliyun_retry aliyun cloudapi modify-api \
      --group-id "$GROUP_ID" --api-id "$API_ID" --api-name "$name" \
      --visibility PUBLIC --auth-type ANONYMOUS \
      --request-config "$REQ" --service-config "$SVC" ${PARAMS_ARGS[@]+"${PARAMS_ARGS[@]}"} > /dev/null
    echo "modified api: $name ($API_ID)"
  else
    API_ID=$(aliyun_retry aliyun cloudapi create-api \
      --group-id "$GROUP_ID" --api-name "$name" --description "$name" \
      --request-config "$REQ" --service-config "$SVC" \
      --visibility PUBLIC --auth-type ANONYMOUS --result-type JSON --result-sample '{}' \
      ${PARAMS_ARGS[@]+"${PARAMS_ARGS[@]}"} |
      python3 -c "import json,sys; print(json.load(sys.stdin)['ApiId'])")
    echo "created api: $name ($API_ID)"
  fi

  aliyun_retry aliyun cloudapi DeployApi --GroupId "$GROUP_ID" --ApiId "$API_ID" --StageName RELEASE --Description "deploy.sh" > /dev/null 2>&1 || true
done

echo "DONE"
