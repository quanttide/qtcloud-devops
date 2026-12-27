# studio

量潮 DevOps 云客户端（Flutter），qtcloud-devops 的可视化前端。

## 定位

CLI 的**可视化视图层**：把 `qtcloud-devops develop status` 的仓库开发状态
（scope 边界、配置版本、工作区）变成人可用的界面。不做业务逻辑，全部能力来自 CLI（或经 provider 转发）。

```
桌面端（Linux/macOS/Windows）  直连本地 CLI（cli_client_io.dart）
Web 端                         扫描暂不可用（provider 已移除 /scan，见 cli_client_web.dart）
```

- 桌面端：在最近 git 仓库根下调用 `qtcloud-devops develop status`，候选顺序
  PATH → 仓库内预构建 → `cargo run`；单次调用 60s 超时。
- Web 端：扫描暂不可用——provider 已移除 `GET /scan`（不再调用 CLI）；
  待 provider 提供云端状态 API（如 `GET /scopes`）后在 `cli_client_web.dart` 接入。

## 开发

```bash
flutter pub get
flutter analyze
flutter test
```

## 目录

```
lib/
  main.dart            入口（状态驱动，无导航栈）
  app_state.dart       AppState：扫描流程 + 占位降级
  api/                 CLI 客户端（模型/解析/探测 + 平台实现）
    cli_client.dart       纯 Dart：模型、文本输出解析、仓库根探测
    cli_client_io.dart    桌面端：进程调用（超时 + 候选回退）
    cli_client_web.dart   Web 端：扫描暂不可用（待云端状态 API）
  ui/                  ScanPage：开发状态（scope）列表
```
