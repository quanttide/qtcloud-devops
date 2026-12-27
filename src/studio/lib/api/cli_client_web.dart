/// Web 端 CLI 客户端：provider 已移除 `GET /scan`，Web 端扫描暂不可用。
///
/// Web 平台无法启动本地进程，原本经 provider 转发 CLI；
/// 迁移到云端数据面后该转发端点已删除，待 provider 提供
/// 不调用 CLI 的云端状态 API（如 `GET /scopes`）后在此接入。
library;

import 'cli_client.dart';

const _unsupportedMessage = 'Web 端扫描暂不可用：provider 已移除 /scan，待云端状态 API';

CliClient createCliClient() => const UnsupportedCliClient();

/// Web 端的占位客户端：读取状态直接抛 [CliException]，由 UI 展示错误横幅。
class UnsupportedCliClient implements CliClient {
  const UnsupportedCliClient();

  @override
  Future<DevelopReport> developStatus() async =>
      throw const CliException(_unsupportedMessage);
}
