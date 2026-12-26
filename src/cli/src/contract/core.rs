use std::path::Path;

pub use quanttide_devops::contract::{Contract, ContractError};

/// 加载契约。
///
/// 仓库内 `.quanttide/devops/contract.yaml` 加载路径已下线，当前按仓库结构自动推断。
pub fn load(repo_path: &Path) -> Contract {
    Contract::auto_detect(repo_path)
}

/// 显示当前契约的完整状态。
pub fn status(repo_path: &Path) {
    let mut stdout = std::io::stdout();
    status_to(&mut stdout, repo_path).ok();
}

/// 写入指定 writer 的版本（可测试）。
pub fn status_to(writer: &mut impl std::io::Write, repo_path: &Path) -> std::io::Result<()> {
    let c = load(repo_path);
    let source = if c.scopes.is_empty() {
        "默认配置（未识别到 scope）"
    } else {
        "按仓库结构自动推断"
    };

    let mut o = format!("契约状态\n{}\n  来源:      {}\n\n", "-".repeat(40), source,);
    o.push_str(&format!(
        "  Stages:\n    build:    {}\n    test:     {}（阈值 {}%）\n    release:  {}（pre_publish: {:?}）\n\n",
        c.stages.build.command.as_deref().unwrap_or("—"),
        c.stages.test.command.as_deref().unwrap_or("—"),
        c.stages.test.threshold,
        c.stages.release.changelog,
        c.stages.release.pre_publish,
    ));
    o.push_str(&format!(
        "  Platform:\n    source_control:   {:?}\n    pipeline:         {:?}\n    artifact_registry: {}\n\n",
        c.platform.source_control, c.platform.pipeline, c.platform.artifact_registry,
    ));
    o.push_str(&format!(
        "  Sources:\n    version:  {:?} {:?}\n\n",
        c.sources.version.source_type, c.sources.version.path,
    ));
    if c.scopes.is_empty() {
        o.push_str("  Scopes:  0 个\n    未定义 scope\n");
    } else {
        o.push_str(&format!("  Scopes:  {} 个\n", c.scopes.len()));
        for s in &c.scopes {
            o.push_str(&format!(
                "    {:<12} dir: {:<24} {} / {}\n",
                s.name,
                s.dir,
                s.language.as_str(),
                s.build_tool.as_str()
            ));
        }
    }
    let langs = crate::contract::detect_languages(repo_path);
    if !langs.is_empty() {
        o.push_str(&format!(
            "\n  语言:      {}\n",
            langs
                .iter()
                .map(|l| l.as_str())
                .collect::<Vec<_>>()
                .join(", ")
        ));
    }
    write!(writer, "{}", o)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn tmpdir() -> tempfile::TempDir {
        tempfile::tempdir().unwrap()
    }

    #[test]
    fn test_load_default_contract() {
        let d = tmpdir();
        let c = load(d.path());
        assert!(c.scopes.is_empty());
    }

    #[test]
    fn test_status_to_empty_dir() {
        let d = tmpdir();
        let mut buf = Vec::new();
        status_to(&mut buf, d.path()).unwrap();
        let output = String::from_utf8_lossy(&buf);
        assert!(output.contains("默认配置"));
        assert!(output.contains("Scopes:"));
    }

    #[test]
    fn test_status_to_with_auto_detect_scope() {
        let d = tmpdir();
        std::fs::create_dir_all(d.path().join("src/cli")).unwrap();
        std::fs::write(
            d.path().join("src/cli/Cargo.toml"),
            "[package]\nname = \"cli\"\nversion = \"0.1.0\"\n",
        )
        .unwrap();
        let mut buf = Vec::new();
        status_to(&mut buf, d.path()).unwrap();
        let output = String::from_utf8_lossy(&buf);
        assert!(output.contains("自动推断"));
        assert!(output.contains("cli"));
    }
}
