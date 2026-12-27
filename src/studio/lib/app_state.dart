/// 应用状态（参考 qtcloud-secret 的 AppState 模式——状态驱动页面）。
///
/// 扫描流程：点击「扫描」→ `CliClient.developStatus()` 调用 qtcloud-devops CLI
/// 的 `develop status` → 解析出各 scope 的开发状态与工作区状态。
/// CLI 不可用（web 平台、未安装且无预构建产物）时记录错误，保留占位。
library;

import 'package:flutter/foundation.dart';

import 'api/cli_client.dart';

class AppState extends ChangeNotifier {
  AppState({CliClient? cliClient})
    : _cliClient = cliClient ?? createCliClient();

  final CliClient _cliClient;

  bool _scanning = false;
  String? _lastScanSummary;
  String? _lastScanError;
  List<DevelopScope> _scopes = const [];

  bool get scanning => _scanning;
  String? get lastScanSummary => _lastScanSummary;
  String? get lastScanError => _lastScanError;
  List<DevelopScope> get scopes => _scopes;

  /// 扫描开发状态：调用 qtcloud-devops CLI 并展示 scope 列表。
  ///
  /// CLI 不可用时不抛异常，而是记录 [lastScanError] 保留占位提示。
  Future<void> scan() async {
    _scanning = true;
    _lastScanError = null;
    notifyListeners();
    try {
      final report = await _cliClient.developStatus();
      _scopes = report.scopes;
      final workspaceSuffix = report.workspace.isEmpty
          ? ''
          : '（工作区 ${report.workspace}）';
      _lastScanSummary = report.scopes.isEmpty
          ? '扫描完成：未识别到 scope$workspaceSuffix'
          : '扫描完成：${report.scopes.length} 个 scope$workspaceSuffix';
    } catch (e) {
      _scopes = const [];
      _lastScanSummary = null;
      _lastScanError = '无法调用 qtcloud-devops CLI：$e';
    } finally {
      _scanning = false;
      notifyListeners();
    }
  }
}
