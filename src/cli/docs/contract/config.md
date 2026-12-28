# 契约配置

> 本地 `.quanttide/devops/contract.yaml` 的加载路径已于 v0.12.0-alpha.5 下线；
> 以下 YAML 结构仅作契约数据模型参考，CLI 当前按仓库结构自动推断（见 auto-detect.md）。

## YAML 格式

过去契约配置文件为 `.quanttide/devops/contract.yaml`（现已不再作为加载路径）。

```yaml
stages:
  build:
    command: cargo build --release
  test:
    command: cargo test
    threshold: 80
  release:
    changelog: CHANGELOG.md
    pre_publish:
      - cargo publish
    trigger:
      status: staged

platform:
  source_control: github
  pipeline: github_actions
  artifact_registry: crates

sources:
  version:
    type: cargo
  release:
    type: release

scopes:
  cli:
    dir: src/cli
    language: rust
    build_tool: cargo
    registry: crates
    test_threshold: 90
    ci_workflow: release-cli
```

所有段均可省略，省略的部分走 `Default` 值。

## 覆盖语义（浅覆盖）

Scope 有值用 scope 的，没有则用全局。不做深度合并。

| 场景 | 生效值 |
|------|--------|
| `scope.test_threshold = Some(90)` | 覆盖全局 `stages.test.threshold` |
| `scope.test_threshold = None` | 使用 `stages.test.threshold`（默认 80.0） |
| `scope.release.changelog = "src/cli/CHANGELOG.md"` | 只覆盖 changelog，pre_publish / trigger 走全局 |
| `scope.release.trigger.status = staged` | 只覆盖 trigger，changelog / pre_publish 走全局 |
| `scope.ci_workflow = None` | 按 `build-{scope}` 约定推导 |

## 公共 API

```rust
pub fn load(repo_path: &Path) -> Contract
pub fn load_scopes(repo_path: &Path) -> Vec<Scope>
pub fn status(repo_path: &Path)
pub fn status_to(writer: &mut impl Write, repo_path: &Path) -> io::Result<()>
pub fn version_status(repo_path: &Path, scope: &Scope) -> VersionStatus
pub fn detect_by_files(dir: &Path) -> Language

// 契约查询方法（impl Contract）
pub fn scopes_by_language(&self) -> BTreeMap<String, Vec<&Scope>>
pub fn shared_dependencies(&self, repo_path: &Path) -> Vec<SharedDependency>
pub fn version_consistency(&self, repo_path: &Path) -> Vec<ScopeVersionConsistency>
pub fn scope_release(&self, scope: &Scope) -> StageRelease
pub fn scope_release_trigger(&self, scope: &Scope) -> TriggerStatus
```
