# 量潮DevOps云

DevOps 基础设施仓库，封装量潮发布规范为可执行命令。

## 安装

```bash
pip install qtcloud-devops-cli
```

也支持 `cargo install` 和 GitHub Releases。

## 快速开始

```bash
# 聚合状态
qtcloud-devops status

# 代码质量审计
qtcloud-devops code audit

# 预发布版本
qtcloud-devops release stage -v cli/v0.4.1-rc.1

# 正式发布
qtcloud-devops release publish -v cli/v0.4.1 -y
```

## 文档

- [用户指南](user-guide/index.md) — 完整 DevOps 八步流程
- [CLI 参考](api-references/cli/index.md) — release / code / plan
- [发布管理](api-references/cli/release.md) — release stage / publish / retire / status
- [代码质量审计](api-references/cli/code.md) — code audit
- [版本规划](api-references/cli/plan.md) — plan status / show / init / add / done / clean / delete
- [安装指南](api-references/cli/install.md) — pip / cargo / GitHub Releases
- [Provider API](api-references/provider/plan.md) — plan / revision / artifact / use-case
