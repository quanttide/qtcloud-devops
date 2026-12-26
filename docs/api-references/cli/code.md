# code 命令

`qtcloud-devops` CLI 的 `code` 子命令集提供代码质量审计（DevOps 生命周期的门禁检查）。

> Git 子模块（`code status` / `code sync`）能力已于 v0.12.0-alpha.5 下线；跨仓库协作改由 provider registry / dependency 承载。

## 安装

通过 `pip install qtcloud-devops-cli` 或 `cargo install qtcloud-devops-cli` 安装。详见 [安装文档](install.md)。

## CLI 快速参考

```
qtcloud-devops code <COMMAND> [选项] [参数]
```

## 命令详解

### `audit` — 代码质量审计

```bash
qtcloud-devops code audit [path]
qtcloud-devops code audit --json
```

- `path` 省略时默认为当前目录 `.`。
- 按契约（当前由仓库结构自动推断）遍历所有 scope 的源码，做 9 项文本级门禁检查
  （Scope 目录完整性、TODO/FIXME 密度、函数长度、API 文档覆盖率、结构复杂度、
  导入数、文件长度、模块文档、语法检查）。
- `--json` 输出结构化审计结果，供 CI / agent 消费。
- 均为读操作，不做 AST 级深度分析（归 `qtcloud-code review`）。
