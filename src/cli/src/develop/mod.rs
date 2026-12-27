//! 开发阶段（develop）：编码阶段的仓库状态视图。
//!
//! v0.12.0-beta.1 只保留最小 `develop status`：按契约 scope 列出语言 / 构建工具、
//! 配置版本与工作区状态；`deps` / `consistency` 深化见 v0.12.0-beta.6 ～ v0.12.0-beta.7。

use std::io::Write;
use std::path::Path;

use crate::contract::{self, Contract, Scope};

/// 输出当前仓库的开发阶段状态。
pub fn status(repo_path: &Path) {
    let mut stdout = std::io::stdout();
    status_to(&mut stdout, repo_path).ok();
}

/// 输出当前仓库的开发阶段状态到指定 writer（可测试）。
pub fn status_to(writer: &mut impl Write, repo_path: &Path) -> std::io::Result<()> {
    let c = contract::load(repo_path);
    writeln!(writer, "开发状态\n{}", "-".repeat(40))?;

    if c.scopes.is_empty() {
        append_root_status(writer, repo_path, &c)?;
    } else {
        for scope in &c.scopes {
            let scope_dir = repo_path.join(&scope.dir);
            if !scope_dir.exists() {
                writeln!(writer, "  [{}]     ⚠ 目录不存在: {}", scope.name, scope.dir)?;
                continue;
            }
            append_scope_status(writer, scope, repo_path, &c)?;
        }
    }

    writeln!(writer, "{}", "-".repeat(40))?;
    if crate::source::git::is_git_repo(repo_path) {
        let dirty = crate::source::git::is_working_tree_dirty(repo_path);
        writeln!(
            writer,
            "  工作区:       {}",
            if dirty {
                "⚠ 有未提交变更"
            } else {
                "✅ 干净"
            }
        )?;
    } else {
        writeln!(writer, "  工作区:       非 git 仓库（跳过工作区检查）")?;
    }
    Ok(())
}

fn append_root_status(
    writer: &mut impl Write,
    repo_path: &Path,
    c: &Contract,
) -> std::io::Result<()> {
    let lang = contract::detect_languages(repo_path)
        .into_iter()
        .next()
        .unwrap_or_else(|| contract::Language::Unknown(String::new()));
    let root_scope = Scope {
        name: "root".into(),
        dir: ".".into(),
        language: lang,
        framework: String::new(),
        build_tool: contract::BuildTool::Unknown(String::new()),
        registry: contract::Registry::None,
        release: contract::StageRelease::default(),
        test_threshold: None,
        ci_workflow: None,
    };
    append_scope_info(writer, &root_scope, repo_path, c)
}

fn append_scope_status(
    writer: &mut impl Write,
    scope: &Scope,
    repo_path: &Path,
    c: &Contract,
) -> std::io::Result<()> {
    append_scope_info(writer, scope, repo_path, c)
}

fn append_scope_info(
    writer: &mut impl Write,
    scope: &Scope,
    repo_path: &Path,
    c: &Contract,
) -> std::io::Result<()> {
    let scope_dir = repo_path.join(&scope.dir);
    let lang = c.resolve_language(scope, &scope_dir);
    let config_version = contract::read_config_versions(&scope_dir)
        .into_iter()
        .find_map(|(_, v)| v);
    writeln!(writer, "  [{}] {}", scope.name, scope.dir)?;
    writeln!(
        writer,
        "    语言:       {} / {}",
        lang.as_str(),
        scope.build_tool.as_str()
    )?;
    writeln!(
        writer,
        "    配置版本:   {}",
        config_version.as_deref().unwrap_or("—")
    )?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_status_to_empty_dir() {
        let d = tempfile::tempdir().unwrap();
        let mut buf = Vec::new();
        status_to(&mut buf, d.path()).unwrap();
        let output = String::from_utf8_lossy(&buf);
        assert!(output.contains("开发状态"));
        assert!(output.contains("[root]"));
        assert!(output.contains("非 git 仓库"));
    }

    #[test]
    fn test_status_to_with_scope_and_version() {
        let d = tempfile::tempdir().unwrap();
        std::fs::create_dir_all(d.path().join("src/cli")).unwrap();
        std::fs::write(
            d.path().join("src/cli/Cargo.toml"),
            "[package]\nname = \"cli\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        let mut buf = Vec::new();
        status_to(&mut buf, d.path()).unwrap();
        let output = String::from_utf8_lossy(&buf);
        assert!(output.contains("[cli]"));
        assert!(output.contains("0.1.0"));
    }

    #[test]
    fn test_status_to_in_git_repo_shows_clean() {
        let d = tempfile::tempdir().unwrap();
        let out = std::process::Command::new("git")
            .args(["init", "-q"])
            .current_dir(d.path())
            .output()
            .unwrap();
        assert!(out.status.success());
        let mut buf = Vec::new();
        status_to(&mut buf, d.path()).unwrap();
        let output = String::from_utf8_lossy(&buf);
        assert!(output.contains("✅ 干净"));
    }
}
