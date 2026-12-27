/// qtcloud-devops CLI 客户端：模型、输出解析与仓库根探测（纯 Dart，无平台依赖）。
///
/// 分层对齐 qtcloud-secret/src/studio：`api/` 放外部工具客户端，
/// `ui/` 只消费 `AppState` 暴露的状态。
///
/// 桌面端（Linux/macOS/Windows）通过 `dart:io` 调用 CLI
/// （`qtcloud-devops develop status`，见 cli_client_io.dart）；
/// Web 端无法启动进程，扫描暂不可用（见 cli_client_web.dart，待云端状态 API）。
/// 具体平台由 `createCliClient()` 按 `dart.library.io` 条件导入选择。
library;

import 'cli_client_web.dart' if (dart.library.io) 'cli_client_io.dart' as impl;

/// 创建当前平台的 CLI 客户端。
CliClient createCliClient() => impl.createCliClient();

/// CLI 客户端抽象：读取 develop 阶段的仓库状态。
abstract class CliClient {
  /// 读取各 scope 的开发状态与工作区状态。
  ///
  /// 无法调用 CLI 时抛出 [CliException]，由调用方降级为占位提示。
  Future<DevelopReport> developStatus();
}

/// 单个 scope 的开发状态（对齐 CLI `develop status` 输出）。
class DevelopScope {
  const DevelopScope({
    required this.name,
    required this.dir,
    required this.language,
    required this.buildTool,
    required this.configVersion,
    this.missing = false,
  });

  final String name;
  final String dir;
  final String language;
  final String buildTool;
  final String configVersion;
  final bool missing;
}

/// 开发状态报告（对齐 CLI `develop status` 输出）。
class DevelopReport {
  const DevelopReport({required this.scopes, required this.workspace});

  final List<DevelopScope> scopes;

  /// 工作区状态文案（如 `✅ 干净` / `⚠ 有未提交变更` / `非 git 仓库…`）；未识别时为空。
  final String workspace;
}

/// CLI 调用失败：进程无法启动、非零退出码、平台不支持等。
class CliException implements Exception {
  const CliException(this.message);

  final String message;

  @override
  String toString() => message;
}

// ═══════════════════════════════════════════════════════════════════════
// 输出解析（对齐 src/cli/src/develop/mod.rs `status_to`）
// ═══════════════════════════════════════════════════════════════════════
//
// `qtcloud-devops develop status` 输出示例：
//   开发状态
//   ----------------------------------------
//     [cli] src/cli
//       语言:       rust / cargo
//       配置版本:   0.12.0-alpha.5
//   ----------------------------------------
//     工作区:       ⚠ 有未提交变更
// 目录不存在的 scope 只输出一行：`  [site]     ⚠ 目录不存在: src/site`。

/// 解析 `develop status` 文本输出为 [DevelopReport]。
///
/// 未知行跳过（向前兼容），无法识别的 scope 行忽略。
DevelopReport parseDevelopReport(String output) {
  final scopes = <DevelopScope>[];
  var workspace = '';

  var inScope = false;
  var name = '';
  var dir = '';
  var missing = false;
  var language = '';
  var buildTool = '';
  var configVersion = '';

  void flush() {
    if (!inScope) return;
    scopes.add(
      DevelopScope(
        name: name,
        dir: dir,
        language: language,
        buildTool: buildTool,
        configVersion: configVersion,
        missing: missing,
      ),
    );
    inScope = false;
    name = '';
    dir = '';
    missing = false;
    language = '';
    buildTool = '';
    configVersion = '';
  }

  for (final rawLine in output.split('\n')) {
    final trimmed = rawLine.trim();
    if (trimmed.isEmpty || trimmed.startsWith('---')) continue;

    if (trimmed.startsWith('[')) {
      final close = trimmed.indexOf(']');
      if (close <= 0) continue;
      flush();
      inScope = true;
      name = trimmed.substring(1, close);
      final rest = trimmed.substring(close + 1).trim();
      if (rest.startsWith('⚠') || rest.startsWith('目录不存在')) {
        missing = true;
        final match = RegExp(r'目录不存在:\s*(.+)$').firstMatch(rest);
        dir = match?.group(1)?.trim() ?? rest;
      } else {
        dir = rest;
      }
    } else if (trimmed.startsWith('语言:')) {
      final rest = trimmed.substring('语言:'.length).trim();
      final parts = rest.split('/');
      language = parts.isNotEmpty ? parts[0].trim() : '';
      buildTool = parts.length > 1 ? parts[1].trim() : '';
    } else if (trimmed.startsWith('配置版本:')) {
      configVersion = trimmed.substring('配置版本:'.length).trim();
    } else if (trimmed.startsWith('工作区:')) {
      workspace = trimmed.substring('工作区:'.length).trim();
    }
  }
  flush();
  return DevelopReport(scopes: scopes, workspace: workspace);
}

// ═══════════════════════════════════════════════════════════════════════
// 仓库根探测
// ═══════════════════════════════════════════════════════════════════════

/// 返回 [start] 所属的 git 仓库根；不在任何 git 仓库中时返回 [start] 本身。
String gitRootOf(String start, {required bool Function(String dir) isGitRoot}) {
  var current = start;
  while (!isGitRoot(current)) {
    final parent = parentOf(current);
    if (parent == null) return start;
    current = parent;
  }
  return current;
}

/// 返回 [dir] 的父目录；已是文件系统根（POSIX `/` 或 Windows 盘符根如
/// `C:\`）时返回 null。
String? parentOf(String dir) {
  var d = dir;
  while (d.endsWith('/') || d.endsWith('\\')) {
    d = d.substring(0, d.length - 1);
  }
  if (d.isEmpty || d == '/') return null;
  if (RegExp(r'^[A-Za-z]:$').hasMatch(d)) return null;
  final slash = d.lastIndexOf('/');
  final backslash = d.lastIndexOf('\\');
  final index = slash > backslash ? slash : backslash;
  if (index < 0) return null;
  final parent = d.substring(0, index);
  return parent.isEmpty ? '/' : parent;
}
