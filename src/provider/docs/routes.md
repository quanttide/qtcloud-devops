# 路由目录（routes）设计

> 路由清单单一来源：各服务在代码里声明路由表，provider 聚合后经 `GET /routes` 导出；
> API 网关脚本与 Terraform 审计清单都由这份目录生成 / 校验，不再手工维护三份清单。
> 路由直挂，**不带 `/api` 前缀**。

## 1. 单一来源的位置

- 每个服务的 `Routes() []routes.Route` 声明自己的路由表项：
  `Name`（网关 ApiName，如 `qtcloud-devops-repos`）、`Method`、`Path`（provider 路径）、
  `Query`（需网关透传的查询参数，可选）与 `Handler`。
- 服务的 `Register(mux)` 由同一个 `Routes()` 驱动（`routes.Register` 统一挂载）；
  `handler.NewApp` 把所有服务的 `Routes()` 聚合为目录，并用它注册 `GET /routes`。
- 新增或删除路由只改服务内的路由表（以及必要的处理函数 / 测试），不再分别改网关脚本与审计清单。

## 2. GET /routes

路径直挂，读端点（鉴权开启时也公开）。返回路由目录数组（顺序为服务注册顺序：

```
healthz → contract → registry → plan → revision → artifact → usecase → deployment → dependency → release → ledger → drift → audit → view → routes
```）：

```json
[
  {
    "name": "qtcloud-devops-releases",
    "method": "GET",
    "path": "/releases",
    "gateway_path": "/qtcloud-devops/releases",
    "query": ["repo", "scope", "status"]
  },
  {
    "name": "qtcloud-devops-healthz",
    "method": "GET",
    "path": "/healthz",
    "gateway_path": "/qtcloud-devops/healthz"
  }
]
```

| 字段 | 说明 |
|------|------|
| `name` | API 网关 ApiName（沿用既有命名，避免重复创建网关 API） |
| `method` | HTTP 方法 |
| `path` | provider 后端路径（网关 ServicePath） |
| `gateway_path` | 网关对外路径（`/qtcloud-devops` + `path`） |
| `query?` | 需要网关透传的查询参数（`GET /releases`：`repo` / `scope` / `status`；`GET .../versions`：`lifecycle`；`GET /audits`：`repo` / `scope` / `version` / `kind`；`GET /release-audits`：`repo` / `scope`；`GET /scopes`：`repo`；`GET /deployments`：`repo` / `scope`） |

## 3. 消费方

- **网关脚本** `scripts/api-gateway/deploy.sh` 运行时请求 `GET /routes`
  （默认 `$QTCLOUD_DEVOPS_FC/routes`，可用 `QTCLOUD_DEVOPS_ROUTES_URL` 覆盖），
  按目录生成每条网关 API 的登记项（ApiName / 方法 / 请求路径 / 后端路径 / 查询参数），
  不再在脚本里手工列路由。
- **Terraform 审计清单** `manifests/terraform/outputs.tf` 的 `apigateway_apis` 仍是静态列（不进 state），
  由 `go test ./internal/handler`（`TestRouteCatalogMatchesTerraformOutputs`）与 `GET /routes` 校验，
  不一致时测试直接列出差异。

## 4. 新增路由的步骤

1. 在对应服务的 `Routes()` 加一项（`Name` 沿用 `qtcloud-devops-` 前缀；通道查询参数写进 `Query`），
   并在 `Register` 之外挂好处理函数；
2. 更新 `manifests/terraform/outputs.tf` 的 `apigateway_apis` 审计清单；
3. `cd src/provider && go vet ./... && go test ./...`（含目录 / 网关一致性测试）；
4. 发布 provider（`provider/**` tag 触发 `deploy-provider.yml`）；
5. 运行 `bash scripts/api-gateway/deploy.sh` 把新路由登记并发布到网关 `RELEASE`
   （脚本从新版本 provider 的 `GET /routes` 读取目录）。
