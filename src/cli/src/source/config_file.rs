//! 从配置文件读取事实数据（版本号、语言等）。
//!
//! # 版本号
//!
//! 支持以下文件格式：
//!
//! | 文件 | 提取方式 |
//! |------|---------|
//! | `Cargo.toml` | `version = "..."` 键值对 |
//! | `pyproject.toml` | `version = "..."` 键值对 |
//! | `package.json` | `"version": "..."` JSON |
//! | `pubspec.yaml` | `version: ...` YAML |
//!
//! # 语言检测
//!
//! 根据目录下的标志文件推测编程语言，是 `contract::Contract::resolve_language`
//! 在 scope 未声明语言时的兜底方案。
//!
//! # 示例
//!
//! ```ignore
//! use qtcloud_devops_cli::source::config_file::read_config_versions;
//! let versions = read_config_versions(scope_dir);
//! ```

use crate::contract::Language;

use std::collections::BTreeSet;
use std::path::Path;

type VersionExtract = fn(&str) -> Option<String>;

// ═══════════════════════════════════════════════════════════════════════
// 语言检测
// ═══════════════════════════════════════════════════════════════════════

/// 根据目录下的标志文件推测编程语言（按优先级返回首个匹配）。
///
/// 优先级：Cargo.toml > pyproject.toml/requirements.txt > go.mod > pubspec.yaml > package.json
///
/// ⚠ **已废弃**：请使用 [`detect_languages`] 替代，它会独立检测所有语言，
/// 不丢失 monorepo 多语言信息。
///
/// ```
/// use std::path::Path;
/// use qtcloud_devops_cli::source::config_file::detect_language;
///
/// let lang = detect_language(Path::new("/tmp/nonexistent"));
/// assert!(matches!(lang, qtcloud_devops_cli::contract::Language::Unknown(_)));
/// ```
#[deprecated(note = "请使用 detect_languages，它独立检测所有语言而非按优先级返回首个")]
pub fn detect_language(dir: &Path) -> Language {
    if dir.join("Cargo.toml").exists() {
        Language::Rust
    } else if dir.join("pyproject.toml").exists() || dir.join("requirements.txt").exists() {
        Language::Python
    } else if dir.join("go.mod").exists() {
        Language::Go
    } else if dir.join("pubspec.yaml").exists() {
        Language::Dart
    } else if dir.join("package.json").exists() {
        Language::TypeScript
    } else {
        Language::Unknown("无法识别".into())
    }
}

/// 独立检测目录下的所有编程语言，不依赖优先级（每个标志文件独立检查）。
///
/// monorepo 根目录可能同时存在多种语言的配置文件（如 `Cargo.toml` + `pyproject.toml`），
/// 此函数返回所有匹配的语言，适合需要检查所有工具链的场景（如 CLI `doctor status`）。
///
/// ```
/// use std::path::Path;
/// use qtcloud_devops_cli::source::config_file::detect_languages;
///
/// let langs = detect_languages(Path::new("/tmp/nonexistent"));
/// assert!(langs.is_empty());
/// ```
pub fn detect_languages(dir: &Path) -> Vec<Language> {
    let mut result = Vec::new();
    if dir.join("Cargo.toml").exists() {
        result.push(Language::Rust);
    }
    if (dir.join("pyproject.toml").exists() || dir.join("requirements.txt").exists())
        && !result.contains(&Language::Python)
    {
        result.push(Language::Python);
    }
    if dir.join("go.mod").exists() {
        result.push(Language::Go);
    }
    if dir.join("pubspec.yaml").exists() {
        result.push(Language::Dart);
    }
    if dir.join("package.json").exists() {
        result.push(Language::TypeScript);
    }
    result
}

// ═══════════════════════════════════════════════════════════════════════
// 版本号读取
// ═══════════════════════════════════════════════════════════════════════

/// 读取目录下所有已知配置文件的版本号。
///
/// 返回 `[(文件名, Option<版本号>)]`，文件不存在则跳过。
///
/// ```
/// use std::path::Path;
/// use qtcloud_devops_cli::source::config_file::read_config_versions;
/// let versions = read_config_versions(Path::new("/tmp/nonexistent"));
/// assert!(versions.is_empty());
/// ```
pub fn read_config_versions(dir: &Path) -> Vec<(String, Option<String>)> {
    let checks: &[(&str, VersionExtract)] = &[
        ("Cargo.toml", |c| extract_kv_version(c, "version")),
        ("pyproject.toml", |c| extract_kv_version(c, "version")),
        ("package.json", extract_json_version),
        ("pubspec.yaml", |c| extract_kv_yaml_version(c)),
    ];
    checks
        .iter()
        .filter_map(|(name, extract)| {
            let path = dir.join(name);
            if path.exists() {
                let content = std::fs::read_to_string(&path).ok()?;
                Some((name.to_string(), extract(&content)))
            } else {
                None
            }
        })
        .collect()
}

fn extract_kv_version(content: &str, key: &str) -> Option<String> {
    let p = format!("{} = \"", key);
    for line in content.lines() {
        let t = line.trim();
        if let Some(r) = t.strip_prefix(&p) {
            if let Some(end) = r.find('"') {
                let v = r[..end].to_string();
                if !v.is_empty() {
                    return Some(v);
                }
            }
        }
    }
    None
}

fn extract_json_version(content: &str) -> Option<String> {
    let key = r#""version":"#;
    for line in content.lines() {
        if let Some(pos) = line.find(key) {
            let after_key = line[pos + 10..].trim();
            if let Some(start) = after_key.find('"') {
                let after_open = &after_key[start + 1..];
                if let Some(end) = after_open.find('"') {
                    let v = &after_open[..end];
                    if !v.is_empty() {
                        return Some(v.to_string());
                    }
                }
            }
        }
    }
    None
}

fn extract_kv_yaml_version(content: &str) -> Option<String> {
    for line in content.lines() {
        let t = line.trim();
        if let Some(r) = t.strip_prefix("version:") {
            let v = r.trim();
            if !v.is_empty() && !v.starts_with('#') {
                return Some(v.to_string());
            }
        }
    }
    None
}

// ═══════════════════════════════════════════════════════════════════════
// 包名与依赖名读取
// ═══════════════════════════════════════════════════════════════════════

/// 读取目录下清单文件的包名（发布标识）。
///
/// 依次检查 `Cargo.toml` → `pyproject.toml` → `go.mod` → `pubspec.yaml` → `package.json`，
/// 仅返回首个命中的包名。
///
/// ```
/// use std::path::Path;
/// use qtcloud_devops_cli::source::config_file::read_package_name;
/// assert_eq!(read_package_name(Path::new("/tmp/nonexistent")), None);
/// ```
pub fn read_package_name(dir: &Path) -> Option<String> {
    if let Ok(content) = std::fs::read_to_string(dir.join("Cargo.toml")) {
        if let Some(name) = extract_section_key(&content, "[package]", "name") {
            return Some(name);
        }
    }
    if let Ok(content) = std::fs::read_to_string(dir.join("pyproject.toml")) {
        if let Some(name) = extract_section_key(&content, "[project]", "name")
            .or_else(|| extract_section_key(&content, "[tool.poetry]", "name"))
        {
            return Some(name);
        }
    }
    if let Ok(content) = std::fs::read_to_string(dir.join("go.mod")) {
        for line in content.lines() {
            let t = line.trim();
            if let Some(rest) = t.strip_prefix("module ") {
                let name = rest
                    .split_whitespace()
                    .next()
                    .unwrap_or("")
                    .trim_matches('"');
                if !name.is_empty() {
                    return Some(name.to_string());
                }
            }
        }
    }
    if let Ok(content) = std::fs::read_to_string(dir.join("pubspec.yaml")) {
        for line in content.lines() {
            if line.starts_with(char::is_whitespace) {
                continue;
            }
            if let Some(rest) = line.strip_prefix("name:") {
                let name = rest.trim();
                if !name.is_empty() && !name.starts_with('#') {
                    return Some(name.to_string());
                }
            }
        }
    }
    if let Ok(content) = std::fs::read_to_string(dir.join("package.json")) {
        if let Ok(value) = serde_json::from_str::<serde_json::Value>(&content) {
            if let Some(name) = value.get("name").and_then(|v| v.as_str()) {
                let name = name.trim();
                if !name.is_empty() {
                    return Some(name.to_string());
                }
            }
        }
    }
    None
}

fn extract_section_key(content: &str, section: &str, key: &str) -> Option<String> {
    let mut in_section = false;
    for line in content.lines() {
        let t = line.trim();
        if t.starts_with('[') {
            in_section = t == section;
            continue;
        }
        if !in_section || t.is_empty() || t.starts_with('#') {
            continue;
        }
        if let Some(v) = extract_kv_value(t, key) {
            return Some(v);
        }
    }
    None
}

fn extract_kv_value(line: &str, key: &str) -> Option<String> {
    let (left, right) = line.split_once('=')?;
    if left.trim() != key {
        return None;
    }
    let right = right.trim();
    let quote = right.chars().next()?;
    if quote != '"' && quote != '\'' {
        let v = right.split('#').next().unwrap_or("").trim();
        return (!v.is_empty()).then(|| v.to_string());
    }
    let rest = &right[1..];
    let end = rest.find(quote)?;
    let v = rest[..end].trim();
    (!v.is_empty()).then(|| v.to_string())
}

/// 读取目录下清单文件中声明的依赖名（去重、升序）。
///
/// 支持 `Cargo.toml`（dependencies / dev-dependencies / build-dependencies /
/// workspace.dependencies）、`pyproject.toml`（[project].dependencies）、
/// `package.json`（dependencies / devDependencies / peerDependencies）、
/// `pubspec.yaml`（dependencies / dev_dependencies）与 `go.mod`（require）。
/// 仅抽取依赖名，不解析版本约束。
pub fn read_dependency_names(dir: &Path) -> Vec<String> {
    let mut deps = BTreeSet::new();
    if let Ok(content) = std::fs::read_to_string(dir.join("Cargo.toml")) {
        collect_cargo_dependencies(&content, &mut deps);
    }
    if let Ok(content) = std::fs::read_to_string(dir.join("pyproject.toml")) {
        collect_pyproject_dependencies(&content, &mut deps);
    }
    if let Ok(content) = std::fs::read_to_string(dir.join("package.json")) {
        collect_package_json_dependencies(&content, &mut deps);
    }
    if let Ok(content) = std::fs::read_to_string(dir.join("pubspec.yaml")) {
        collect_pubspec_dependencies(&content, &mut deps);
    }
    if let Ok(content) = std::fs::read_to_string(dir.join("go.mod")) {
        collect_gomod_dependencies(&content, &mut deps);
    }
    deps.into_iter().collect()
}

fn collect_cargo_dependencies(content: &str, deps: &mut BTreeSet<String>) {
    let mut in_deps_section = false;
    for line in content.lines() {
        let t = line.trim();
        if t.is_empty() || t.starts_with('#') {
            continue;
        }
        if t.starts_with('[') {
            let name = t.trim_matches(|c| c == '[' || c == ']').trim();
            in_deps_section = is_cargo_deps_section(name);
            for prefix in [
                "dependencies.",
                "dev-dependencies.",
                "build-dependencies.",
                "workspace.dependencies.",
            ] {
                if let Some(rest) = name.strip_prefix(prefix) {
                    let dep = rest.split('.').next().unwrap_or("").trim();
                    if !dep.is_empty() {
                        deps.insert(dep.to_string());
                    }
                }
            }
            continue;
        }
        if !in_deps_section {
            continue;
        }
        if let Some((key, _)) = t.split_once('=') {
            let key = key.trim().trim_matches('"').trim_matches('\'');
            if !key.is_empty() {
                deps.insert(key.to_string());
            }
        }
    }
}

fn is_cargo_deps_section(name: &str) -> bool {
    name == "dependencies"
        || name == "dev-dependencies"
        || name == "build-dependencies"
        || name == "workspace.dependencies"
        || name.ends_with(".dependencies")
        || name.ends_with(".dev-dependencies")
        || name.ends_with(".build-dependencies")
}

fn collect_pyproject_dependencies(content: &str, deps: &mut BTreeSet<String>) {
    let mut in_project = false;
    let mut in_array = false;
    for line in content.lines() {
        let t = line.trim();
        if t.is_empty() || t.starts_with('#') {
            continue;
        }
        if t.starts_with('[') {
            in_project = t == "[project]";
            in_array = false;
            continue;
        }
        if !in_project {
            continue;
        }
        if in_array {
            for raw in quoted_strings(t) {
                if let Some(name) = normalize_dependency_name(raw) {
                    deps.insert(name);
                }
            }
            if t.contains(']') {
                in_array = false;
            }
            continue;
        }
        if let Some(rest) = t.strip_prefix("dependencies") {
            let rest = rest.trim_start();
            if rest.starts_with('=') {
                let after = rest.trim_start_matches('=').trim_start();
                if after.starts_with('[') {
                    in_array = !after.contains(']');
                    for raw in quoted_strings(after) {
                        if let Some(name) = normalize_dependency_name(raw) {
                            deps.insert(name);
                        }
                    }
                }
            }
        }
    }
}

fn quoted_strings(line: &str) -> Vec<&str> {
    let mut out = Vec::new();
    for quote in ['"', '\''] {
        let mut rest = line;
        while let Some(start) = rest.find(quote) {
            let after = &rest[start + 1..];
            let Some(end) = after.find(quote) else {
                break;
            };
            out.push(&after[..end]);
            rest = &after[end + 1..];
        }
    }
    out
}

fn normalize_dependency_name(raw: &str) -> Option<String> {
    let name: String = raw
        .trim()
        .chars()
        .take_while(|c| {
            !matches!(
                c,
                '[' | '<' | '>' | '=' | '!' | '~' | ';' | ' ' | '\t' | '('
            )
        })
        .collect();
    let name = name.trim();
    (!name.is_empty()).then(|| name.to_string())
}

fn collect_package_json_dependencies(content: &str, deps: &mut BTreeSet<String>) {
    let Ok(value) = serde_json::from_str::<serde_json::Value>(content) else {
        return;
    };
    for section in ["dependencies", "devDependencies", "peerDependencies"] {
        if let Some(map) = value.get(section).and_then(|v| v.as_object()) {
            for key in map.keys() {
                let key = key.trim();
                if !key.is_empty() {
                    deps.insert(key.to_string());
                }
            }
        }
    }
}

fn collect_pubspec_dependencies(content: &str, deps: &mut BTreeSet<String>) {
    let mut in_deps = false;
    let mut dep_indent: Option<usize> = None;
    for line in content.lines() {
        let indent = line.chars().take_while(|c| *c == ' ').count();
        let t = line.trim();
        if t.is_empty() || t.starts_with('#') {
            continue;
        }
        if indent == 0 {
            in_deps = t == "dependencies:" || t == "dev_dependencies:";
            dep_indent = None;
            continue;
        }
        if !in_deps {
            continue;
        }
        if let Some(di) = dep_indent {
            if indent > di {
                continue;
            }
            if indent < di {
                dep_indent = None;
            }
        }
        if dep_indent.is_none() {
            dep_indent = Some(indent);
        }
        if Some(indent) == dep_indent {
            if let Some((key, _)) = t.split_once(':') {
                let key = key.trim();
                if !key.is_empty() {
                    deps.insert(key.to_string());
                }
            }
        }
    }
}

fn collect_gomod_dependencies(content: &str, deps: &mut BTreeSet<String>) {
    let mut in_require_block = false;
    for line in content.lines() {
        let t = line.trim();
        if t.is_empty() || t.starts_with("//") {
            continue;
        }
        if in_require_block {
            if t == ")" {
                in_require_block = false;
                continue;
            }
            if let Some(module) = t.split_whitespace().next() {
                let module = module.trim_matches('"');
                if !module.is_empty() {
                    deps.insert(module.to_string());
                }
            }
            continue;
        }
        if t.starts_with("require (") || t == "require(" {
            in_require_block = true;
            continue;
        }
        if let Some(rest) = t.strip_prefix("require ") {
            if let Some(module) = rest.split_whitespace().next() {
                let module = module.trim_matches('"');
                if !module.is_empty() {
                    deps.insert(module.to_string());
                }
            }
        }
    }
}

// ═══════════════════════════════════════════════════════════════════════
// 包元数据完整性检查
// ═══════════════════════════════════════════════════════════════════════

/// 一个 scope 的包元数据检查结果。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct PackageMetadata {
    /// 清单文件名（如 `Cargo.toml`）。
    pub manifest: &'static str,
    /// 该语言必需的字段名。
    pub required: Vec<&'static str>,
    /// 缺失的字段名（按 `required` 顺序）。
    pub missing: Vec<&'static str>,
}

/// 按语言检查包元数据完整性：Rust（Cargo.toml）要求 `description` / `license` /
/// `repository`；Python（pyproject.toml）要求 `description` / `readme`；
/// Dart（pubspec.yaml）要求 `description` / `homepage`。
///
/// 返回 `None` 表示目录下没有上述任一清单文件（无受支持语言，调用方应跳过检查）。
pub fn check_package_metadata(dir: &Path) -> Option<PackageMetadata> {
    if let Ok(content) = std::fs::read_to_string(dir.join("Cargo.toml")) {
        let required = vec!["description", "license", "repository"];
        let missing = required
            .iter()
            .copied()
            .filter(|key| !has_cargo_package_key(&content, key))
            .collect();
        return Some(PackageMetadata {
            manifest: "Cargo.toml",
            required,
            missing,
        });
    }
    if let Ok(content) = std::fs::read_to_string(dir.join("pyproject.toml")) {
        let required = vec!["description", "readme"];
        let missing = required
            .iter()
            .copied()
            .filter(|key| {
                extract_section_key(&content, "[project]", key).is_none()
                    && extract_section_key(&content, "[tool.poetry]", key).is_none()
            })
            .collect();
        return Some(PackageMetadata {
            manifest: "pyproject.toml",
            required,
            missing,
        });
    }
    if let Ok(content) = std::fs::read_to_string(dir.join("pubspec.yaml")) {
        let required = vec!["description", "homepage"];
        let missing = required
            .iter()
            .copied()
            .filter(|key| !has_yaml_top_level_key(&content, key))
            .collect();
        return Some(PackageMetadata {
            manifest: "pubspec.yaml",
            required,
            missing,
        });
    }
    None
}

/// Cargo `[package]` 字段是否存在（支持 `key = "..."` 与 `key.workspace = true`）。
fn has_cargo_package_key(content: &str, key: &str) -> bool {
    if extract_section_key(content, "[package]", key).is_some() {
        return true;
    }
    let workspace_key = format!("{}.workspace", key);
    let mut in_section = false;
    for line in content.lines() {
        let t = line.trim();
        if t.starts_with('[') {
            in_section = t == "[package]";
            continue;
        }
        if in_section && t.starts_with(&workspace_key) && t.contains("true") {
            return true;
        }
    }
    false
}

/// YAML 顶层 key 是否存在且值非空。
fn has_yaml_top_level_key(content: &str, key: &str) -> bool {
    let prefix = format!("{}:", key);
    for line in content.lines() {
        if line.trim_start().len() != line.len() {
            continue;
        }
        let trimmed = line.trim_start();
        if trimmed.starts_with('#') {
            continue;
        }
        if let Some(rest) = trimmed.strip_prefix(&prefix) {
            let value = rest.trim();
            if !value.is_empty() && !value.starts_with('#') {
                return true;
            }
        }
    }
    false
}

#[cfg(test)]
mod tests {
    use super::*;

    // ── 语言检测 ──────────────────────────────────────────────

    #[allow(deprecated)]
    #[test]
    fn test_detect_language_rust() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("Cargo.toml"), "").unwrap();
        assert_eq!(detect_language(d.path()), Language::Rust);
    }

    #[allow(deprecated)]
    #[test]
    fn test_detect_language_unknown() {
        let d = tempfile::tempdir().unwrap();
        assert!(matches!(detect_language(d.path()), Language::Unknown(_)));
    }

    #[allow(deprecated)]
    #[test]
    fn test_detect_language_python() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("pyproject.toml"), "").unwrap();
        assert_eq!(detect_language(d.path()), Language::Python);
    }

    #[allow(deprecated)]
    #[test]
    fn test_detect_language_python_requirements() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("requirements.txt"), "").unwrap();
        assert_eq!(detect_language(d.path()), Language::Python);
    }

    #[allow(deprecated)]
    #[test]
    fn test_detect_language_go() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("go.mod"), "").unwrap();
        assert_eq!(detect_language(d.path()), Language::Go);
    }

    #[allow(deprecated)]
    #[test]
    fn test_detect_language_dart() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("pubspec.yaml"), "").unwrap();
        assert_eq!(detect_language(d.path()), Language::Dart);
    }

    #[allow(deprecated)]
    #[test]
    fn test_detect_language_typescript() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("package.json"), "").unwrap();
        assert_eq!(detect_language(d.path()), Language::TypeScript);
    }

    // ── 多语言检测 ──────────────────────────────────────────

    #[test]
    fn test_detect_languages_single() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("Cargo.toml"), "").unwrap();
        assert_eq!(detect_languages(d.path()), vec![Language::Rust]);
    }

    #[test]
    fn test_detect_languages_multi() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("Cargo.toml"), "").unwrap();
        std::fs::write(d.path().join("pyproject.toml"), "").unwrap();
        let langs = detect_languages(d.path());
        assert!(langs.contains(&Language::Rust));
        assert!(langs.contains(&Language::Python));
        assert_eq!(langs.len(), 2);
    }

    #[test]
    fn test_detect_languages_empty() {
        let d = tempfile::tempdir().unwrap();
        assert!(detect_languages(d.path()).is_empty());
    }

    #[test]
    fn test_detect_languages_python_dedup() {
        // pyproject.toml + requirements.txt 只应产生一个 Python
        let d = tempfile::tempdir().unwrap();
        std::fs::write(d.path().join("pyproject.toml"), "").unwrap();
        std::fs::write(d.path().join("requirements.txt"), "").unwrap();
        assert_eq!(detect_languages(d.path()), vec![Language::Python]);
    }

    // ── 版本号提取 ────────────────────────────────────────────

    #[test]
    fn test_extract_kv_version_found() {
        let c = "[package]\nname = \"test\"\nversion = \"1.2.3\"\n";
        assert_eq!(extract_kv_version(c, "version"), Some("1.2.3".into()));
    }

    #[test]
    fn test_extract_kv_version_not_found() {
        assert_eq!(extract_kv_version("", "version"), None);
    }

    #[test]
    fn test_extract_json_version_found() {
        assert_eq!(
            extract_json_version(r#"{"version": "1.0.0"}"#),
            Some("1.0.0".into())
        );
    }

    #[test]
    fn test_extract_json_version_not_found() {
        assert_eq!(extract_json_version("{}"), None);
    }

    #[test]
    fn test_extract_kv_yaml_version_found() {
        assert_eq!(
            extract_kv_yaml_version("version: 0.2.0"),
            Some("0.2.0".into())
        );
    }

    #[test]
    fn test_extract_kv_yaml_version_commented() {
        assert_eq!(extract_kv_yaml_version("# version: 0.2.0"), None);
    }

    #[test]
    fn test_read_config_versions_empty_dir() {
        let d = tempfile::tempdir().unwrap();
        assert!(read_config_versions(d.path()).is_empty());
    }

    #[test]
    fn test_read_config_versions_cargo() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("Cargo.toml"),
            "[package]\nname = \"test\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        let versions = read_config_versions(d.path());
        assert_eq!(versions.len(), 1);
        assert_eq!(versions[0].1.as_deref(), Some("0.1.0"));
    }

    // ── 包名读取 ──────────────────────────────────────────────

    #[test]
    fn test_read_package_name_cargo() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("Cargo.toml"),
            "[package]\nname = \"qtcloud-devops-cli\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        assert_eq!(
            read_package_name(d.path()).as_deref(),
            Some("qtcloud-devops-cli")
        );
    }

    #[test]
    fn test_read_package_name_pyproject() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("pyproject.toml"),
            "[project]\nname = \"quanttide-core\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        assert_eq!(
            read_package_name(d.path()).as_deref(),
            Some("quanttide-core")
        );
    }

    #[test]
    fn test_read_package_name_go_and_dart_and_npm() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("go.mod"),
            "module github.com/q/demo\n\ngo 1.22\n",
        )
        .unwrap();
        assert_eq!(
            read_package_name(d.path()).as_deref(),
            Some("github.com/q/demo")
        );
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("pubspec.yaml"),
            "name: demo_app\nversion: 1.0.0\n",
        )
        .unwrap();
        assert_eq!(read_package_name(d.path()).as_deref(), Some("demo_app"));
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("package.json"),
            "{\"name\": \"@q/demo\", \"version\": \"1.0.0\"}",
        )
        .unwrap();
        assert_eq!(read_package_name(d.path()).as_deref(), Some("@q/demo"));
    }

    #[test]
    fn test_read_package_name_none() {
        let d = tempfile::tempdir().unwrap();
        assert_eq!(read_package_name(d.path()), None);
    }

    // ── 依赖名读取 ────────────────────────────────────────────

    #[test]
    fn test_read_dependency_names_cargo() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("Cargo.toml"),
            "[package]\nname = \"cli\"\n\n[dependencies]\nserde = \"1\"\nclap = { version = \"4\" }\n\n[dev-dependencies]\ntempfile = \"3\"\n\n[workspace.dependencies]\njiff = \"0.2\"\n\n[dependencies.gix]\nversion = \"0.6\"\n",
        )
        .unwrap();
        let deps = read_dependency_names(d.path());
        assert!(deps.contains(&"serde".to_string()));
        assert!(deps.contains(&"clap".to_string()));
        assert!(deps.contains(&"tempfile".to_string()));
        assert!(deps.contains(&"jiff".to_string()));
        assert!(deps.contains(&"gix".to_string()));
        assert!(!deps.contains(&"name".to_string()));
    }

    #[test]
    fn test_read_dependency_names_pyproject_and_npm() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("pyproject.toml"),
            "[project]\nname = \"demo\"\ndependencies = [\n  \"requests>=2.0\",\n  \"uvicorn[socks]==0.30\",\n]\n",
        )
        .unwrap();
        let deps = read_dependency_names(d.path());
        assert_eq!(deps, vec!["requests".to_string(), "uvicorn".to_string()]);
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("package.json"),
            r#"{"name":"demo","dependencies":{"react":"18"},"devDependencies":{"vite":"5"}}"#,
        )
        .unwrap();
        let deps = read_dependency_names(d.path());
        assert_eq!(deps, vec!["react".to_string(), "vite".to_string()]);
    }

    #[test]
    fn test_read_dependency_names_pubspec_and_gomod() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("pubspec.yaml"),
            "name: app\ndependencies:\n  flutter:\n    sdk: flutter\n  http: ^1.0.0\n",
        )
        .unwrap();
        let deps = read_dependency_names(d.path());
        assert!(deps.contains(&"flutter".to_string()));
        assert!(deps.contains(&"http".to_string()));
        assert!(!deps.contains(&"sdk".to_string()));
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("go.mod"),
            "module github.com/q/demo\n\nrequire (\n\tgithub.com/a/b v1.0.0\n)\nrequire github.com/c/d v2.0.0\n",
        )
        .unwrap();
        let deps = read_dependency_names(d.path());
        assert_eq!(
            deps,
            vec!["github.com/a/b".to_string(), "github.com/c/d".to_string()]
        );
    }

    // ── 包元数据完整性检查 ──────────────────────────────────

    #[test]
    fn test_check_package_metadata_cargo_complete() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("Cargo.toml"),
            "[package]\nname = \"x\"\ndescription = \"d\"\nlicense = \"MIT\"\nrepository = \"https://example.com/r\"\n",
        )
        .unwrap();
        let meta = check_package_metadata(d.path()).unwrap();
        assert_eq!(meta.manifest, "Cargo.toml");
        assert!(meta.missing.is_empty());
    }

    #[test]
    fn test_check_package_metadata_cargo_missing_and_workspace_license() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("Cargo.toml"),
            "[package]\nname = \"x\"\nlicense.workspace = true\n",
        )
        .unwrap();
        let meta = check_package_metadata(d.path()).unwrap();
        assert_eq!(meta.missing, vec!["description", "repository"]);
    }

    #[test]
    fn test_check_package_metadata_python() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("pyproject.toml"),
            "[project]\nname = \"x\"\ndescription = \"d\"\n",
        )
        .unwrap();
        let meta = check_package_metadata(d.path()).unwrap();
        assert_eq!(meta.manifest, "pyproject.toml");
        assert_eq!(meta.missing, vec!["readme"]);
    }

    #[test]
    fn test_check_package_metadata_dart() {
        let d = tempfile::tempdir().unwrap();
        std::fs::write(
            d.path().join("pubspec.yaml"),
            "name: demo\ndescription: demo app\nhomepage: https://example.com\n",
        )
        .unwrap();
        let meta = check_package_metadata(d.path()).unwrap();
        assert_eq!(meta.manifest, "pubspec.yaml");
        assert!(meta.missing.is_empty());

        std::fs::write(
            d.path().join("pubspec.yaml"),
            "name: demo\ndescription: demo app\n",
        )
        .unwrap();
        let meta = check_package_metadata(d.path()).unwrap();
        assert_eq!(meta.missing, vec!["homepage"]);
    }

    #[test]
    fn test_check_package_metadata_none_for_unknown() {
        let d = tempfile::tempdir().unwrap();
        assert!(check_package_metadata(d.path()).is_none());
    }
}
