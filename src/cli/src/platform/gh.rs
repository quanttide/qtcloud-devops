use std::process::Command;

/// 检查 gh CLI 是否已安装且可用。
pub fn check_gh_installed() -> bool {
    Command::new("gh")
        .args(["--version"])
        .output()
        .map(|o| o.status.success())
        .unwrap_or(false)
}

/// 创建 GitHub Release。
///
/// `prerelease` 为 true 时加 `--prerelease`，否则 GitHub 会把 `v1.0.0-alpha.1`
/// 这类版本当成正式发布。
pub fn create_release(version: &str, notes: &str, repo: &str, prerelease: bool) -> bool {
    let mut args: Vec<&str> = vec![
        "release", "create", version, "--title", version, "--notes", notes, "--repo", repo,
    ];
    if prerelease {
        args.push("--prerelease");
    }
    let out = Command::new("gh").args(&args).output();
    match out {
        Ok(out) if out.status.success() => true,
        Ok(out) => {
            let msg = String::from_utf8_lossy(&out.stderr).trim().to_string();
            if msg.contains("already exists") || msg.contains("已存在") {
                return true;
            }
            eprintln!("创建 Release 失败: {}", msg);
            false
        }
        Err(e) => {
            eprintln!("创建 Release 失败: {}", e);
            false
        }
    }
}

/// 查看 GitHub Release body 内容。
///
/// 返回 `None` 表示 Release 不存在或访问失败。
pub fn view_release_body(version: &str, repo: &str) -> Option<String> {
    let out = Command::new("gh")
        .args([
            "release", "view", version, "--repo", repo, "--json", "body", "--jq", ".body",
        ])
        .output();
    match out {
        Ok(o) if o.status.success() => Some(String::from_utf8_lossy(&o.stdout).trim().to_string()),
        _ => None,
    }
}

/// GitHub Release 摘要。
#[derive(Debug, Clone)]
pub struct ReleaseInfo {
    /// tag 名（如 `cli/v0.11.0`）。
    pub name: String,
    /// 是否为草稿（发布未完成）。
    pub is_draft: bool,
    /// Release 正文。
    pub body: String,
}

/// 列出仓库全部 GitHub Release。
///
/// 返回 `None` 表示 gh CLI 不可用或访问失败——调用方应降级（跳过对账），
/// 不把环境缺失当成违规。
pub fn list_releases(repo: &str) -> Option<Vec<ReleaseInfo>> {
    if !check_gh_installed() {
        return None;
    }
    let out = Command::new("gh")
        .args([
            "api",
            &format!("repos/{}/releases", repo),
            "--paginate",
            "--jq",
            ".[] | {tag_name, draft, body}",
        ])
        .output()
        .ok()?;
    if !out.status.success() {
        return None;
    }
    let stdout = String::from_utf8_lossy(&out.stdout);
    let mut result = Vec::new();
    for line in stdout.lines() {
        let line = line.trim();
        if line.is_empty() {
            continue;
        }
        let v: serde_json::Value = serde_json::from_str(line).ok()?;
        result.push(ReleaseInfo {
            name: v.get("tag_name")?.as_str()?.to_string(),
            is_draft: v.get("draft").and_then(|d| d.as_bool()).unwrap_or(false),
            body: v
                .get("body")
                .and_then(|b| b.as_str())
                .unwrap_or("")
                .to_string(),
        });
    }
    Some(result)
}

/// 触发 GitHub Actions `workflow_dispatch`，版本号通过 `version` 输入传入。
pub fn dispatch_workflow(workflow: &str, repo: &str, version: &str) -> Result<(), String> {
    let out = Command::new("gh")
        .args([
            "workflow",
            "run",
            workflow,
            "--repo",
            repo,
            "-f",
            &format!("version={}", version),
        ])
        .output();
    match out {
        Ok(out) if out.status.success() => Ok(()),
        Ok(out) => Err(String::from_utf8_lossy(&out.stderr).trim().to_string()),
        Err(e) => Err(e.to_string()),
    }
}

/// 删除 GitHub Release（等价于 `gh release delete <version> --yes`）。
pub fn delete_release(version: &str, repo: &str) -> bool {
    let out = Command::new("gh")
        .args(["release", "delete", version, "--yes", "--repo", repo])
        .output();
    match out {
        Ok(out) if out.status.success() => true,
        Ok(out) => {
            let msg = String::from_utf8_lossy(&out.stderr).trim().to_string();
            if msg.contains("not found") || msg.contains("404") {
                return true;
            }
            eprintln!("删除 Release 失败: {}", msg);
            false
        }
        Err(e) => {
            eprintln!("删除 Release 失败: {}", e);
            false
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_check_gh_installed_does_not_panic() {
        let _ = check_gh_installed();
    }
}
