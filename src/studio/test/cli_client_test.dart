import 'package:flutter_test/flutter_test.dart';

import 'package:studio/api/cli_client.dart';

void main() {
  group('parseDevelopReport', () {
    test('解析 develop status 输出（两个 scope 与工作区状态）', () {
      const output = '''
开发状态
----------------------------------------
  [cli] src/cli
    语言:       rust / cargo
    配置版本:   0.12.0-alpha.5
  [provider] src/provider
    语言:       go / go
    配置版本:   —
----------------------------------------
  工作区:       ⚠ 有未提交变更
''';
      final report = parseDevelopReport(output);
      expect(report.scopes, hasLength(2));
      expect(report.workspace, '⚠ 有未提交变更');
      expect(report.scopes[0].name, 'cli');
      expect(report.scopes[0].dir, 'src/cli');
      expect(report.scopes[0].language, 'rust');
      expect(report.scopes[0].buildTool, 'cargo');
      expect(report.scopes[0].configVersion, '0.12.0-alpha.5');
      expect(report.scopes[0].missing, isFalse);
      expect(report.scopes[1].name, 'provider');
      expect(report.scopes[1].configVersion, '—');
    });

    test('解析目录不存在的 scope 行', () {
      const output = '''
开发状态
----------------------------------------
  [site]     ⚠ 目录不存在: src/site
  [cli] src/cli
    语言:       rust / cargo
    配置版本:   0.12.0-alpha.5
----------------------------------------
  工作区:       ✅ 干净
''';
      final report = parseDevelopReport(output);
      expect(report.scopes, hasLength(2));
      expect(report.scopes[0].name, 'site');
      expect(report.scopes[0].dir, 'src/site');
      expect(report.scopes[0].missing, isTrue);
      expect(report.scopes[1].name, 'cli');
      expect(report.workspace, '✅ 干净');
    });

    test('非 git 仓库的工作区文案与空输出', () {
      const output = '''
开发状态
----------------------------------------
  [root] .
    语言:       python / uv
    配置版本:   —
----------------------------------------
  工作区:       非 git 仓库（跳过工作区检查）
''';
      final report = parseDevelopReport(output);
      expect(report.scopes, hasLength(1));
      expect(report.scopes[0].name, 'root');
      expect(report.workspace, '非 git 仓库（跳过工作区检查）');

      final empty = parseDevelopReport('');
      expect(empty.scopes, isEmpty);
      expect(empty.workspace, '');
    });
  });

  group('parentOf', () {
    test('POSIX 路径', () {
      expect(parentOf('/a/b'), '/a');
      expect(parentOf('/a'), '/');
      expect(parentOf('/'), isNull);
      expect(parentOf('/a/b/'), '/a');
    });

    test('Windows 路径', () {
      expect(parentOf(r'C:\a\b'), r'C:\a');
      expect(parentOf(r'C:\'), isNull);
      expect(parentOf(r'C:'), isNull);
    });

    test('相对路径与无分隔符路径', () {
      expect(parentOf('a'), isNull);
      expect(parentOf(''), isNull);
    });
  });

  group('gitRootOf', () {
    test('向上找到最近的 git 仓库根', () {
      const gitRoots = {'/mono/apps/qtcloud-devops'};
      final root = gitRootOf(
        '/mono/apps/qtcloud-devops/src/studio',
        isGitRoot: gitRoots.contains,
      );
      expect(root, '/mono/apps/qtcloud-devops');
    });

    test('自身即 git 根时直接返回自身', () {
      const gitRoots = {'/repo'};
      expect(gitRootOf('/repo/sub', isGitRoot: gitRoots.contains), '/repo');
    });

    test('不在任何 git 仓库中时返回起始目录', () {
      expect(gitRootOf('/plain/dir', isGitRoot: (_) => false), '/plain/dir');
    });
  });
}
