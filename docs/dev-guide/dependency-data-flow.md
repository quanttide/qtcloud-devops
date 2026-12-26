# 依赖关系的数据来源与消费方

`dependency` API 只持有登记（见 [依赖关系 API](../api-references/provider/dependency.md)）；上报与消费由 provider 之外的组件完成，provider 不重算就绪度。

## 数据来源

- **CLI 上报（`code`）**：扫描各 scope 清单（`go.mod` / `package.json` / `Cargo.toml` /
  `pubspec.yaml` / `pyproject.toml`）中的量潮依赖 → 以 registry `Scope.package` 反查 `(repo, scope)`
  → `PUT` 本 scope 该版本的依赖登记（`type=code`）；解析不出已解析版本时省略 `version`；映射不到的
  量潮包告警「先登记 repo / scope / package」；三方依赖直接跳过。
- **API 依赖上报（`api`）**：不在任何清单里，由调用方（CLI / agent / CI）显式上报调用关系与对位版本
  （如 `qtcloud-auth/studio` → `qtcloud-auth/provider` 的管理端点）。
- **CI 回写**：发版构建后随 revision / artifact / use-case 一并上报当前版本的 dependencies。

## 消费侧

- 按 `type` 分图——`code` 用于升级漂移 / 构建拓扑（目标版本已发布 / 未退役）；`api` 用于
  兼容矩阵 / 破坏性影响面 / 协调发版顺序（先客户端适配、服务端后收紧，目标版本已部署 / 契约兼容）；
  均由消费方读 `dependencies` / `dependents` + registry 计算，provider 不提供就绪度判定。
- **环检测**在 provider 写入侧且只针对 `code` 边（见 API 文档「校验与约定」）。
