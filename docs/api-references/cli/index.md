# qtcloud-devops-cli

量潮DevOps CLI 命令参考。

## 命令组

| 组 | 说明 |
|------|------|
| `auth` | 身份认证（login / status / logout，对接 qtcloud-auth 设备授权） |
| `build` | 构建状态与上报（status / clean / audit / report） |
| `test` | 测试状态与上报（status / clean / audit / report） |
| `develop` | 开发阶段状态（status） |
| `plan` | 版本规划管理（status / show / export / import / init / add / update / done / reopen / remove / clean / delete） |
| `release` | 发布管理（audit / publish / status） |
| `deploy` | 部署能力（init / status / audit） |
| `contract` | 契约状态（status；在线时同步 registry `Scope.package`） |

## 快速开始

```bash
# 安装
pip install qtcloud-devops-cli
# 或 cargo install qtcloud-devops-cli

# 登录（写操作需要；读操作公开）
qtcloud-devops auth login
qtcloud-devops auth status

# 查看帮助
qtcloud-devops --help
qtcloud-devops release --help

# 预发布版本
qtcloud-devops release stage -v cli/v0.4.1-rc.1

# 正式发布
qtcloud-devops release publish -v cli/v0.4.1 -y

# 版本规划（provider plan API）
qtcloud-devops plan status --scope cli
qtcloud-devops plan show -v v0.14.0 --scope cli
qtcloud-devops plan export --scope cli -o ROADMAP.md
qtcloud-devops plan import --file ROADMAP.md --scope cli

# 开发状态
qtcloud-devops develop status
```

## 文档

| 文档 | 说明 |
|------|------|
| [auth](auth.md) | 认证（登录 / 状态 / 退出）命令详解 |
| [release](release.md) | 发布管理命令详解 |
| [plan](plan.md) | 版本规划（云端 plan）命令详解 |
| [develop](develop.md) | 开发阶段（develop status）命令详解 |
| [install](install.md) | 安装方式说明 |
