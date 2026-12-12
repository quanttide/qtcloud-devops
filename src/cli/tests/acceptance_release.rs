//! 验收测试：在一个多 scope 仓里真跑一次 `release publish`。
//!
//! 这里检查的是「落盘后的真实结果」，不是某个函数的返回值：
//!
//! 1. 新版本段落位 —— 必须在旧版本段之前，不能追加到文件末尾
//! 2. 版本段正文非空 —— Release 正文就取这一段，空段等于发空正文
//! 3. 内容归属 —— 只写本 scope 的提交，不混入别的 scope
//!
//! 夹具用手写的 `## Unreleased` 条目，不走 LLM，保证确定性。

use std::path::{Path, PathBuf};
use std::process::Command;

fn bin() -> PathBuf {
    PathBuf::from(env!("CARGO_BIN_EXE_qtcloud-devops"))
}

fn git(dir: &Path, args: &[&str]) {
    let out = Command::new("git")
        .args(args)
        .current_dir(dir)
        .output()
        .expect("git 不可用");
    assert!(
        out.status.success(),
        "git {:?} 失败: {}",
        args,
        String::from_utf8_lossy(&out.stderr)
    );
}

fn commit(dir: &Path, msg: &str) {
    git(dir, &["add", "."]);
    git(
        dir,
        &[
            "-c",
            "user.name=t",
            "-c",
            "user.email=t@t",
            "commit",
            "-m",
            msg,
        ],
    );
}

/// 造一个 cli + studio 双 scope 仓：两个 scope 各有 tag，之后各有一个提交。
fn multi_scope_repo() -> tempfile::TempDir {
    let d = tempfile::tempdir().unwrap();
    let root = d.path();
    std::fs::create_dir_all(root.join(".quanttide/devops")).unwrap();
    std::fs::create_dir_all(root.join("src/cli")).unwrap();
    std::fs::create_dir_all(root.join("src/studio")).unwrap();
    std::fs::write(
        root.join(".quanttide/devops/contract.yaml"),
        "scopes:\n  cli:\n    dir: src/cli\n    language: rust\n  studio:\n    dir: src/studio\n    language: dart\n",
    )
    .unwrap();
    std::fs::write(
        root.join("src/cli/Cargo.toml"),
        "[package]\nname = \"cli\"\nversion = \"0.1.0\"\n",
    )
    .unwrap();
    std::fs::write(
        root.join("src/cli/CHANGELOG.md"),
        "# CHANGELOG\n\n## Unreleased\n\n### Fixed\n- 手写条目\n\n## [0.1.0] - 2026-12-01\n\n- 旧版本\n",
    )
    .unwrap();
    std::fs::write(
        root.join("src/studio/CHANGELOG.md"),
        "# CHANGELOG\n\n## [0.1.0] - 2026-12-01\n\n- studio 旧版\n",
    )
    .unwrap();

    git(root, &["init", "-b", "main"]);
    git(root, &["add", "."]);
    git(
        root,
        &[
            "-c",
            "user.name=t",
            "-c",
            "user.email=t@t",
            "commit",
            "-m",
            "init",
        ],
    );
    git(root, &["tag", "cli/v0.1.0"]);
    git(root, &["tag", "studio/v0.1.0"]);

    std::fs::write(root.join("src/studio/pubspec.yaml"), "name: studio\n").unwrap();
    commit(root, "feat(studio): studio 页面改版");
    std::fs::write(root.join("src/cli/main.rs"), "// cli\n").unwrap();
    commit(root, "fix(cli): 修一个 CLI 缺陷");
    d
}

fn publish_cli(root: &Path, version: &str) -> std::process::Output {
    let out = Command::new(bin())
        .args(["release", "publish", "-v", version, "-y"])
        .current_dir(root)
        .output()
        .expect("执行 publish 失败");
    assert!(
        out.status.success(),
        "publish 失败: {}",
        String::from_utf8_lossy(&out.stderr)
    );
    out
}

fn section_body(raw: &str, version: &str) -> String {
    let marker = format!("## [{}]", version);
    let start = match raw.find(&marker) {
        Some(i) => i,
        None => return String::new(),
    };
    let rest = &raw[start..];
    let body_start = rest.find('\n').map(|i| start + i + 1).unwrap_or(raw.len());
    let body_end = raw[body_start..]
        .find("\n## ")
        .map(|i| body_start + i)
        .unwrap_or(raw.len());
    raw[body_start..body_end].trim().to_string()
}

#[test]
fn test_publish_multi_scope_acceptance() {
    let d = multi_scope_repo();
    let root = d.path();
    publish_cli(root, "cli/v0.1.1");

    let raw = std::fs::read_to_string(root.join("src/cli/CHANGELOG.md")).unwrap();

    // 1. 落位：新版本段在旧版本段之前（旧实现会追加到文件末尾）
    let new_ver = raw.find("## [0.1.1]").expect("应写入新版本段");
    let old_ver = raw.find("## [0.1.0]").expect("旧版本段应保留");
    assert!(new_ver < old_ver, "新版本段必须在旧版本段之前:\n{raw}");

    // 2. 正文非空：Release 正文取这一段，空段等于空正文
    let body = section_body(&raw, "0.1.1");
    assert!(!body.is_empty(), "版本段正文不能为空:\n{raw}");
    assert!(
        body.contains("手写条目"),
        "应搬入 Unreleased 的手写条目:\n{raw}"
    );

    // 3. 内容归属：studio 的提交不能出现在 cli 的版本段里
    assert!(
        !body.contains("studio"),
        "cli 版本段混入了别的 scope:\n{body}"
    );

    // 4. Unreleased 清空，不留悬挂条目
    assert_eq!(
        section_body(&raw, "Unreleased").trim(),
        "",
        "Unreleased 应清空:\n{raw}"
    );
}
