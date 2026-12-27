# 开发阶段（develop）CLI 参考

`qtcloud-devops develop` 覆盖编码阶段；原 `code` 命令已随 Git 子模块与 `code audit` 下线而退役。

> v0.12.0-beta.1 只提供最小 `develop status`：按 scope 展示语言 / 构建工具、配置版本与工作区状态；
> `deps` / `consistency` 等架构健康深化见 v0.12.0-beta.6 ～ v0.12.0-beta.7。

## develop status — 查看开发阶段状态

```bash
qtcloud-devops develop status
```

在仓库内执行（按当前目录定位仓库）：

```
开发状态
----------------------------------------
  [cli] src/cli
    语言:       rust / cargo
    配置版本:   0.12.0-alpha.5
----------------------------------------
  工作区:       ✅ 干净
```

- scope 来自 `contract::load`：配置 `QTCLOUD_DEVOPS_API_BASE_URL` 时走 provider `GET /contract`（失败回退本地缓存 / 仓库结构自动推断），未配置时按仓库结构自动推断。
- `配置版本` 取 scope 目录清单文件（`Cargo.toml` / `pyproject.toml` / `package.json` / `pubspec.yaml`）中的版本号；无则显示 `—`。
- 工作区状态需要 git 仓库；非 git 目录显示 `非 git 仓库（跳过工作区检查）`。
- 目录不存在的 scope 只输出一行：`  [name]     ⚠ 目录不存在: dir`。

## 与 Studio 的关系

Studio 的 `cli_client` 调用 `qtcloud-devops develop status` 并解析其文本输出（scope 列表 + 工作区状态）。
