#!/bin/bash
# qtcloud-devops API 网关部署脚本（幂等）——将请求转发到 FC。
#
# 用法：
#   export ALIYUN_ACCESS_KEY_ID=...
#   export ALIYUN_ACCESS_KEY_SECRET=...
#   QTCLOUD_DEVOPS_FC=https://<fc-fn>.<region>.fcapp.run bash scripts/api-gateway/deploy.sh
#
# 对外路径统一为 /qtcloud-devops/*，provider 后端为 /*（路由直挂，不带 /api 前缀）。
# 路由清单单一来源：本脚本不再手工维护 APIS，而是从 provider `GET /routes` 读取
# 路由目录（ApiName / 方法 / 网关路径 / 后端路径 / 查询参数）生成登记项；
# 可用 QTCLOUD_DEVOPS_ROUTES_URL 覆盖目录地址（默认 $QTCLOUD_DEVOPS_FC/routes）。
#
# 鉴权头必须显式透传：API 网关默认不透传 Authorization，需声明 RequestParameter
# (Location=HEAD) 并用 ServiceParametersMap 映射到后端同名头，否则 provider 收不到凭据。
# 幂等键 `Idempotency-Key` 同理：不透传则写请求的幂等键在网关层就丢了。
# 查询参数同理：需要声明 RequestParameter (Location=QUERY) 并映射，否则网关会丢掉
# ?repo=...&scope=...&status=...（发布记录列表过滤）与 ?lifecycle=...（版本列表过滤）。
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

# 路由清单从 provider `GET /routes` 读取（目录是单一来源，含网关路径、后端路径与查询参数）。
ROUTES_URL="${QTCLOUD_DEVOPS_ROUTES_URL:-$QTCLOUD_DEVOPS_FC/routes}"
ROUTES_JSON=$(curl -fsS -m 30 "$ROUTES_URL") || {
  echo "ERROR: 无法从 provider 获取路由目录（$ROUTES_URL）；请先部署含 GET /routes 的 provider 版本" >&2
  exit 1
}

# 每行：ApiName|方法|对外请求路径|后端路径|是否需要鉴权头(1/0)|查询参数(逗号分隔，可空)
mapfile -t APIS < <(printf '%s' "$ROUTES_JSON" | python3 -c '
import json, sys
for r in json.load(sys.stdin):
    q = ",".join(r.get("query") or [])
    line = "|".join([r["name"], r["method"], r["gateway_path"], r["path"], "1"])
    if q:
        line += "|" + q
    print(line)
')

# 参数映射：需要鉴权头或查询参数时，生成请求参数、服务参数与映射三段 JSON。
build_params() {
  python3 - "$1" "$2" <<'PY'
import json, sys
req, svc, mapping = [], [], []
if sys.argv[1] == "1":
    for header in ["Authorization", "Idempotency-Key"]:
        req.append({"ApiParameterName":header,"Location":"HEAD","ParameterType":"String","Required":"OPTIONAL","DefaultValue":""})
        svc.append({"ServiceParameterName":header,"Location":"HEAD","ParameterType":"STRING","ParameterCatalog":"REQUEST"})
        mapping.append({"ServiceParameterName":header,"RequestParameterName":header})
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
