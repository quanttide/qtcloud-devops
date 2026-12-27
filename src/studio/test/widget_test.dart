import 'package:flutter_test/flutter_test.dart';

import 'package:studio/api/cli_client.dart';
import 'package:studio/app_state.dart';
import 'package:studio/main.dart';

void main() {
  testWidgets('量潮 DevOps 云可渲染（占位提示）', (WidgetTester tester) async {
    await tester.pumpWidget(DevOpsApp(state: AppState()));
    await tester.pumpAndSettle();

    expect(find.text('量潮 DevOps 云'), findsOneWidget);
    expect(find.text('开发状态'), findsOneWidget);
    expect(find.text('扫描'), findsOneWidget);
    expect(find.text('未扫描'), findsOneWidget);
    expect(
      find.text('暂无开发数据——点击「扫描」调用 qtcloud-devops CLI 获取状态'),
      findsOneWidget,
    );
  });

  testWidgets('扫描成功展示开发状态列表', (WidgetTester tester) async {
    final state = AppState(cliClient: _FakeCliClient(report: _report));
    await tester.pumpWidget(DevOpsApp(state: state));

    await tester.tap(find.text('扫描'));
    await tester.pumpAndSettle();

    expect(find.textContaining('2 个 scope'), findsOneWidget);
    expect(find.textContaining('有未提交变更'), findsOneWidget);
    expect(find.text('cli'), findsOneWidget);
    expect(find.text('src/cli'), findsOneWidget);
    expect(find.text('rust / cargo'), findsOneWidget);
    expect(find.text('配置版本 0.12.0-alpha.5'), findsOneWidget);
    expect(find.text('provider'), findsOneWidget);
  });

  testWidgets('CLI 不可用时保留占位提示', (WidgetTester tester) async {
    final state = AppState(
      cliClient: _FakeCliClient(
        error: const CliException('CLI 扫描仅支持桌面端（Linux/macOS/Windows）'),
      ),
    );
    await tester.pumpWidget(DevOpsApp(state: state));

    await tester.tap(find.text('扫描'));
    await tester.pumpAndSettle();

    expect(find.textContaining('无法调用 qtcloud-devops CLI'), findsOneWidget);
    expect(find.text('未扫描'), findsOneWidget);
    expect(
      find.text('暂无开发数据——点击「扫描」调用 qtcloud-devops CLI 获取状态'),
      findsOneWidget,
    );
  });
}

const _report = DevelopReport(
  scopes: [
    DevelopScope(
      name: 'cli',
      dir: 'src/cli',
      language: 'rust',
      buildTool: 'cargo',
      configVersion: '0.12.0-alpha.5',
    ),
    DevelopScope(
      name: 'provider',
      dir: 'src/provider',
      language: 'go',
      buildTool: 'go',
      configVersion: '—',
    ),
  ],
  workspace: '⚠ 有未提交变更',
);

class _FakeCliClient implements CliClient {
  _FakeCliClient({this.report, this.error});

  final DevelopReport? report;
  final Object? error;

  @override
  Future<DevelopReport> developStatus() async {
    if (error != null) throw error!;
    return report!;
  }
}
