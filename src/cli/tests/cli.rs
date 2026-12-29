use std::process::Command;

fn cli() -> Command {
    let mut cmd = Command::new(env!("CARGO_BIN_EXE_qtcloud-devops"));
    // 测试默认隔离本地凭据与令牌环境变量，避免自动上报/写请求打到线上。
    cmd.env_remove("QTCLOUD_DEVOPS_TOKEN").env(
        "QTCLOUD_CREDENTIALS",
        "/nonexistent/quanttide/credentials.json",
    );
    cmd
}

#[test]
fn test_cli_help_succeeds() {
    let output = cli().arg("--help").output().unwrap();
    assert!(output.status.success());
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("release"));
    assert!(stdout.contains("deploy"));
}

#[test]
fn test_cli_version_output() {
    let output = cli().arg("--version").output().unwrap();
    assert!(output.status.success());
}

#[test]
fn test_cli_publish_help() {
    let output = cli()
        .args(["release", "publish", "--help"])
        .output()
        .unwrap();
    assert!(output.status.success());
    assert!(String::from_utf8_lossy(&output.stdout).contains("registry"));
    assert!(String::from_utf8_lossy(&output.stdout).contains("version"));
}

#[test]
fn test_cli_publish_prerelease_succeeds() {
    let d = tempfile::tempdir().unwrap();
    std::process::Command::new("git")
        .args(["init", "-b", "main"])
        .current_dir(d.path())
        .output()
        .unwrap();
    std::fs::write(d.path().join("f"), "").unwrap();
    std::process::Command::new("git")
        .args(["add", "."])
        .current_dir(d.path())
        .output()
        .unwrap();
    std::process::Command::new("git")
        .args([
            "-c",
            "user.name=t",
            "-c",
            "user.email=t@t",
            "commit",
            "-m",
            "x",
        ])
        .current_dir(d.path())
        .output()
        .unwrap();
    std::fs::write(
        d.path().join("CHANGELOG.md"),
        "## [1.0.0-rc.1]\n\ncontent\n",
    )
    .unwrap();
    let output = cli()
        .args(["release", "publish", "-v", "v1.0.0-rc.1", "-y"])
        .current_dir(d.path())
        .output()
        .unwrap();
    assert!(output.status.success());
}

#[test]
fn test_cli_publish_formal_version() {
    let d = tempfile::tempdir().unwrap();
    std::process::Command::new("git")
        .args(["init", "-b", "main"])
        .current_dir(d.path())
        .output()
        .unwrap();
    std::fs::write(d.path().join("f"), "").unwrap();
    std::process::Command::new("git")
        .args(["add", "."])
        .current_dir(d.path())
        .output()
        .unwrap();
    std::process::Command::new("git")
        .args([
            "-c",
            "user.name=t",
            "-c",
            "user.email=t@t",
            "commit",
            "-m",
            "x",
        ])
        .current_dir(d.path())
        .output()
        .unwrap();
    std::fs::write(d.path().join("CHANGELOG.md"), "## [1.0.0]\n\ncontent\n").unwrap();
    let output = cli()
        .args(["release", "publish", "-v", "v1.0.0", "-y"])
        .current_dir(d.path())
        .output()
        .unwrap();
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("已发布") || stdout.contains("失败"));
}

#[test]
fn test_cli_publish_prerelease_with_existing_changelog() {
    // 自动生成依赖 LLM_API_KEY（无本地回退），此处预置版本条目验证离线发布主链路。
    let d = tempfile::tempdir().unwrap();
    std::process::Command::new("git")
        .args(["init", "-b", "main"])
        .current_dir(d.path())
        .output()
        .unwrap();
    std::fs::write(d.path().join("f"), "").unwrap();
    std::process::Command::new("git")
        .args(["add", "."])
        .current_dir(d.path())
        .output()
        .unwrap();
    std::process::Command::new("git")
        .args([
            "-c",
            "user.name=t",
            "-c",
            "user.email=t@t",
            "commit",
            "-m",
            "x",
        ])
        .current_dir(d.path())
        .output()
        .unwrap();
    std::fs::write(
        d.path().join("CHANGELOG.md"),
        "# CHANGELOG\n\n## [1.0.0-rc.1]\n\ncontent\n",
    )
    .unwrap();
    let output = cli()
        .args(["release", "publish", "-v", "v1.0.0-rc.1", "-y"])
        .current_dir(d.path())
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "离线发布（CHANGELOG 已预置）应成功, stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
}

#[test]
fn test_cli_publish_git_not_found_err_path() {
    let d = tempfile::tempdir().unwrap();
    let empty = tempfile::tempdir().unwrap();
    let output = cli()
        .args(["release", "publish", "-v", "v1.0.0-rc.1", "-y"])
        .current_dir(d.path())
        .env("PATH", empty.path())
        .output()
        .unwrap();
    assert!(!output.status.success());
}

#[test]
fn test_cli_publish_gh_not_found_err_path() {
    let d = tempfile::tempdir().unwrap();
    std::process::Command::new("git")
        .args(["init", "-b", "main"])
        .current_dir(d.path())
        .output()
        .unwrap();
    std::fs::write(d.path().join("f"), "").unwrap();
    std::process::Command::new("git")
        .args(["add", "."])
        .current_dir(d.path())
        .output()
        .unwrap();
    std::process::Command::new("git")
        .args([
            "-c",
            "user.name=t",
            "-c",
            "user.email=t@t",
            "commit",
            "-m",
            "x",
        ])
        .current_dir(d.path())
        .output()
        .unwrap();
    std::fs::write(
        d.path().join("CHANGELOG.md"),
        "## [0.0.0-ghfail]\n\ncontent\n",
    )
    .unwrap();
    // Publish prerelease first (no remote, push silently skips)
    let out = cli()
        .args(["release", "publish", "-v", "v0.0.0-ghfail", "-y"])
        .current_dir(d.path())
        .output()
        .unwrap();
    assert!(out.status.success());
    // Add a dummy remote so publish's push_tag has a target
    std::process::Command::new("git")
        .args([
            "remote",
            "add",
            "origin",
            "https://github.com/test/repo.git",
        ])
        .current_dir(d.path())
        .output()
        .unwrap();
    // Publish again with PATH → empty → gh not found → Err(e) in create_release
    let empty = tempfile::tempdir().unwrap();
    let output = cli()
        .args(["release", "publish", "-v", "v0.0.0-ghfail", "-y"])
        .current_dir(d.path())
        .env("PATH", empty.path())
        .output()
        .unwrap();
    assert!(!output.status.success());
}

#[test]
fn test_cli_contract_status() {
    let d = tempfile::tempdir().unwrap();
    let output = cli()
        .args(["contract", "status"])
        .current_dir(d.path())
        .output()
        .unwrap();
    assert!(output.status.success());
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("契约状态"));
}

#[test]
fn test_cli_doctor_status() {
    let output = cli().args(["doctor", "status"]).output().unwrap();
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(
        stdout.contains("git"),
        "doctor status 应包含 git: {}",
        &stdout[..stdout.len().min(100)]
    );
}

#[test]
fn test_cli_build_status() {
    let d = tempfile::tempdir().unwrap();
    let output = cli()
        .args(["build", "status"])
        .current_dir(d.path())
        .output()
        .unwrap();
    assert!(output.status.success());
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("构建状态"));
}

#[test]
fn test_cli_status() {
    let d = tempfile::tempdir().unwrap();
    let output = cli().arg("status").current_dir(d.path()).output().unwrap();
    assert!(output.status.success());
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("系统诊断") || stdout.contains("契约状态"));
}

#[test]
fn test_cli_release_status() {
    let d = tempfile::tempdir().unwrap();
    let output = cli()
        .args(["release", "status"])
        .current_dir(d.path())
        .output()
        .unwrap();
    assert!(output.status.success());
}

#[test]
fn test_cli_test_status() {
    let d = tempfile::tempdir().unwrap();
    let output = cli()
        .args(["test", "status"])
        .current_dir(d.path())
        .output()
        .unwrap();
    assert!(output.status.success());
}

#[test]
fn test_cli_doctor_help() {
    let output = cli().args(["doctor", "--help"]).output().unwrap();
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("doctor"));
}

#[test]
fn test_cli_removed_legacy_commands() {
    let output = cli().args(["code", "--help"]).output().unwrap();
    assert!(!output.status.success(), "code 命令已下线");
    let d = tempfile::tempdir().unwrap();
    let output = cli()
        .args(["code", "status"])
        .current_dir(d.path())
        .output()
        .unwrap();
    assert!(!output.status.success(), "code status 已下线");
}

#[test]
fn test_cli_plan_help() {
    let output = cli().args(["plan", "--help"]).output().unwrap();
    assert!(output.status.success());
    let stdout = String::from_utf8_lossy(&output.stdout);
    for sub in [
        "status", "show", "export", "import", "init", "add", "update", "done", "reopen", "remove",
        "clean", "delete",
    ] {
        assert!(
            stdout.contains(sub),
            "plan --help 应包含 {}: {}",
            sub,
            stdout
        );
    }
}

#[test]
fn test_cli_develop_help() {
    let output = cli().args(["develop", "--help"]).output().unwrap();
    assert!(output.status.success());
    assert!(String::from_utf8_lossy(&output.stdout).contains("status"));
}

#[test]
fn test_cli_develop_status() {
    let d = tempfile::tempdir().unwrap();
    let output = cli()
        .args(["develop", "status"])
        .current_dir(d.path())
        .output()
        .unwrap();
    assert!(output.status.success());
    assert!(String::from_utf8_lossy(&output.stdout).contains("开发状态"));
}

/// 启动本地 mock provider，按指定次数响应同一份 JSON。
fn spawn_mock_provider(
    body: &'static str,
    requests: usize,
) -> (String, std::thread::JoinHandle<()>) {
    use std::io::{Read, Write};
    let listener = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
    listener.set_nonblocking(true).unwrap();
    let addr = listener.local_addr().unwrap();
    let handle = std::thread::spawn(move || {
        let deadline = std::time::Instant::now() + std::time::Duration::from_secs(15);
        let mut served = 0;
        while served < requests && std::time::Instant::now() < deadline {
            match listener.accept() {
                Ok((mut stream, _)) => {
                    let mut buf = [0u8; 8192];
                    let _ = stream.read(&mut buf);
                    let resp = format!(
                        "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}",
                        body.len(),
                        body
                    );
                    let _ = stream.write_all(resp.as_bytes());
                    served += 1;
                }
                Err(e) if e.kind() == std::io::ErrorKind::WouldBlock => {
                    std::thread::sleep(std::time::Duration::from_millis(10));
                }
                Err(_) => return,
            }
        }
    });
    (format!("http://{}", addr), handle)
}

#[test]
fn test_cli_plan_status_against_local_provider() {
    let body = r#"[{"id":"p1","repo":"qtcloud-devops","scope":"cli","version":"v0.14.0","prerelease":false,"items":[{"id":"i1","title":"t","category":"added","done":true,"created_at":"","updated_at":""}],"progress":{"done":1,"total":1},"created_at":"","updated_at":""}]"#;
    let (base, handle) = spawn_mock_provider(body, 2);
    let d = tempfile::tempdir().unwrap();

    let output = cli()
        .args([
            "plan",
            "status",
            "--repo",
            "qtcloud-devops",
            "--scope",
            "cli",
            "--json",
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    assert!(String::from_utf8_lossy(&output.stdout).contains("v0.14.0"));

    let output = cli()
        .args([
            "plan",
            "status",
            "--repo",
            "qtcloud-devops",
            "--scope",
            "cli",
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .output()
        .unwrap();
    assert!(output.status.success());
    assert!(String::from_utf8_lossy(&output.stdout).contains("规划状态 — qtcloud-devops/cli"));

    handle.join().unwrap();
}

#[test]
fn test_cli_plan_export_roadmap_and_todo_with_output() {
    let roadmap = "# ROADMAP\n\n## [v0.12.0]\n\n- [ ] 交付项\n";
    let todo = "# TODO\n\n## [v0.12.0-beta.6]\n";
    let (base, handle) = spawn_mock_http(2, move |req| {
        if req.path.contains("/versions/v0.12.0/todo") {
            (200, todo.to_string())
        } else {
            (200, roadmap.to_string())
        }
    });
    let d = tempfile::tempdir().unwrap();

    let output = cli()
        .args([
            "plan",
            "export",
            "--repo",
            "qtcloud-devops",
            "--scope",
            "cli",
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    assert_eq!(String::from_utf8_lossy(&output.stdout), roadmap);

    let file = d.path().join("TODO.md");
    let output = cli()
        .args([
            "plan",
            "export",
            "-v",
            "v0.12.0",
            "--repo",
            "qtcloud-devops",
            "--scope",
            "cli",
            "-o",
            file.to_str().unwrap(),
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    assert_eq!(std::fs::read_to_string(&file).unwrap(), todo);
    assert!(String::from_utf8_lossy(&output.stdout).contains("已导出到"));

    let requests = handle.join().unwrap();
    assert_eq!(requests[0].path, "/repos/qtcloud-devops/scopes/cli/roadmap");
    assert_eq!(
        requests[1].path,
        "/repos/qtcloud-devops/scopes/cli/versions/v0.12.0/todo"
    );
}

#[test]
fn test_cli_plan_export_json_uses_format_json() {
    let body = r##"{"markdown":"# ROADMAP\n"}"##;
    let (base, handle) = spawn_mock_http(1, move |_req| (200, body.to_string()));
    let d = tempfile::tempdir().unwrap();
    let output = cli()
        .args([
            "plan",
            "export",
            "--repo",
            "qtcloud-devops",
            "--scope",
            "cli",
            "--json",
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    assert_eq!(String::from_utf8_lossy(&output.stdout).trim(), body);
    let requests = handle.join().unwrap();
    assert_eq!(
        requests[0].path,
        "/repos/qtcloud-devops/scopes/cli/roadmap?format=json"
    );
}

#[test]
fn test_cli_plan_export_errors_hint() {
    let d = tempfile::tempdir().unwrap();

    // 401：未登录（GET 不重试 401）
    let (base, handle) = spawn_mock_http(1, |_req| {
        (
            401,
            r#"{"error":{"code":"invalid_token","message":"令牌无效或已过期"}}"#.to_string(),
        )
    });
    let output = cli()
        .args(["plan", "export", "--repo", "r", "--scope", "cli"])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .output()
        .unwrap();
    assert!(!output.status.success());
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("401"), "{stderr}");
    assert!(stderr.contains("auth login"), "{stderr}");
    assert_eq!(handle.join().unwrap().len(), 1, "401 不应重试");

    // 400：TODO 传了预发布版本（不重试）
    let (base, handle) = spawn_mock_http(1, |_req| {
        (
            400,
            r#"{"error":{"code":"invalid_request","message":"TODO 仅支持正式版本作为基准：v0.12.0-rc.1 是预发布版本"}}"#
                .to_string(),
        )
    });
    let output = cli()
        .args([
            "plan",
            "export",
            "-v",
            "v0.12.0-rc.1",
            "--repo",
            "r",
            "--scope",
            "cli",
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .output()
        .unwrap();
    assert!(!output.status.success());
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("预发布版本"), "{stderr}");
    assert!(stderr.contains("正式版"), "{stderr}");
    assert_eq!(handle.join().unwrap().len(), 1, "400 不应重试");

    // 502：LLM 上游失败（GET 重试至耗尽）
    let (base, handle) = spawn_mock_http(12, |_req| {
        (
            502,
            r#"{"error":{"code":"llm_error","message":"上游失败"}}"#.to_string(),
        )
    });
    let output = cli()
        .args(["plan", "export", "--repo", "r", "--scope", "cli"])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .output()
        .unwrap();
    assert!(!output.status.success());
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("llm_error"), "{stderr}");
    assert!(stderr.contains("上游失败"), "{stderr}");
    assert_eq!(handle.join().unwrap().len(), 12);

    // 503：LLM 未配置（GET 重试至耗尽）
    let (base, handle) = spawn_mock_http(12, |_req| {
        (
            503,
            r#"{"error":{"code":"llm_unavailable","message":"LLM 未配置"}}"#.to_string(),
        )
    });
    let output = cli()
        .args(["plan", "export", "--repo", "r", "--scope", "cli"])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .output()
        .unwrap();
    assert!(!output.status.success());
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("llm_unavailable"), "{stderr}");
    assert!(stderr.contains("DeepSeek"), "{stderr}");
    assert_eq!(handle.join().unwrap().len(), 12);
}

#[test]
fn test_cli_plan_import_roadmap_and_todo() {
    let plan_body = r#"[{"id":"p1","repo":"qtcloud-devops","scope":"cli","version":"v0.12.0","prerelease":false,"items":[{"id":"i1","title":"t","category":"added","done":false,"created_at":"","updated_at":""}],"progress":{"done":0,"total":1}}]"#;
    let (base, handle) = spawn_mock_http(2, move |_req| (200, plan_body.to_string()));
    let d = tempfile::tempdir().unwrap();

    let roadmap = d.path().join("ROADMAP.md");
    std::fs::write(&roadmap, "# ROADMAP\n\n## [v0.12.0]\n\n- [ ] t\n").unwrap();
    let output = cli()
        .args([
            "plan",
            "import",
            "--file",
            roadmap.to_str().unwrap(),
            "--repo",
            "qtcloud-devops",
            "--scope",
            "cli",
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("已导入 1 个版本"), "{stdout}");
    assert!(stdout.contains("v0.12.0"), "{stdout}");

    let todo = d.path().join("TODO.md");
    std::fs::write(&todo, "# TODO\n\n## [v0.12.0-beta.6]\n").unwrap();
    let output = cli()
        .args([
            "plan",
            "import",
            "-v",
            "v0.12.0",
            "--file",
            todo.to_str().unwrap(),
            "--repo",
            "qtcloud-devops",
            "--scope",
            "cli",
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );

    let requests = handle.join().unwrap();
    assert_eq!(requests[0].method, "PUT");
    assert_eq!(requests[0].path, "/repos/qtcloud-devops/scopes/cli/roadmap");
    assert!(
        requests[0].body.contains("# ROADMAP"),
        "{}",
        requests[0].body
    );
    assert_eq!(requests[1].method, "PUT");
    assert_eq!(
        requests[1].path,
        "/repos/qtcloud-devops/scopes/cli/versions/v0.12.0/todo"
    );
    assert!(requests[1].body.contains("# TODO"), "{}", requests[1].body);
}

#[test]
fn test_cli_plan_import_stdin() {
    let plan_body = r#"[{"id":"p1","repo":"r","scope":"cli","version":"v0.12.0","prerelease":false,"items":[],"progress":{"done":0,"total":0}}]"#;
    let (base, handle) = spawn_mock_http(1, move |_req| (200, plan_body.to_string()));
    let d = tempfile::tempdir().unwrap();
    let mut child = cli()
        .args([
            "plan", "import", "--file", "-", "--repo", "r", "--scope", "cli",
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .stdin(std::process::Stdio::piped())
        .stdout(std::process::Stdio::piped())
        .stderr(std::process::Stdio::piped())
        .spawn()
        .unwrap();
    {
        use std::io::Write;
        child
            .stdin
            .as_mut()
            .unwrap()
            .write_all(b"# ROADMAP\n\n## [v0.12.0]\n")
            .unwrap();
    }
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let requests = handle.join().unwrap();
    assert!(
        requests[0].body.contains("# ROADMAP"),
        "{}",
        requests[0].body
    );
}

#[test]
fn test_cli_plan_import_json() {
    let body = r#"[{"id":"p1","repo":"r","scope":"cli","version":"v0.12.0","items":[],"progress":{"done":0,"total":0}}]"#;
    let (base, handle) = spawn_mock_http(1, move |_req| (200, body.to_string()));
    let d = tempfile::tempdir().unwrap();
    let file = d.path().join("ROADMAP.md");
    std::fs::write(&file, "# ROADMAP\n").unwrap();
    let output = cli()
        .args([
            "plan",
            "import",
            "--file",
            file.to_str().unwrap(),
            "--repo",
            "r",
            "--scope",
            "cli",
            "--json",
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    assert_eq!(String::from_utf8_lossy(&output.stdout).trim(), body);
    let requests = handle.join().unwrap();
    assert!(requests[0].body.contains("\"markdown\""));
}

#[test]
fn test_cli_plan_import_errors() {
    let d = tempfile::tempdir().unwrap();
    let file = d.path().join("ROADMAP.md");
    std::fs::write(&file, "# ROADMAP\n").unwrap();
    let path = file.to_str().unwrap().to_string();

    // --file 不存在：本地报错，不发请求
    let missing = d.path().join("missing.md");
    let output = cli()
        .args([
            "plan",
            "import",
            "--file",
            missing.to_str().unwrap(),
            "--repo",
            "r",
            "--scope",
            "cli",
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", "http://127.0.0.1:9")
        .output()
        .unwrap();
    assert!(!output.status.success());
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("missing.md"), "{stderr}");

    let run_case = |status: u16, body: &str| {
        let body = body.to_string();
        let (base, handle) = spawn_mock_http(1, move |_req| (status, body.clone()));
        let output = cli()
            .args([
                "plan", "import", "--file", &path, "--repo", "r", "--scope", "cli",
            ])
            .current_dir(d.path())
            .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
            .output()
            .unwrap();
        assert!(!output.status.success());
        let requests = handle.join().unwrap();
        assert_eq!(requests.len(), 1, "写请求不应自动重试");
        String::from_utf8_lossy(&output.stderr).to_string()
    };

    // 401：未登录
    let stderr = run_case(
        401,
        r#"{"error":{"code":"invalid_token","message":"令牌无效或已过期"}}"#,
    );
    assert!(stderr.contains("401"), "{stderr}");
    assert!(stderr.contains("auth login"), "{stderr}");

    // 400：透传版本 / 条目定位信息
    let stderr = run_case(
        400,
        r#"{"error":{"code":"invalid_request","message":"版本 v9.9.9 未登记"}}"#,
    );
    assert!(stderr.contains("v9.9.9"), "{stderr}");

    // 502：LLM 上游失败（写请求不重试）
    let stderr = run_case(
        502,
        r#"{"error":{"code":"llm_error","message":"上游失败"}}"#,
    );
    assert!(stderr.contains("llm_error"), "{stderr}");
    assert!(stderr.contains("上游失败"), "{stderr}");

    // 503：LLM 未配置
    let stderr = run_case(
        503,
        r#"{"error":{"code":"llm_unavailable","message":"LLM 未配置"}}"#,
    );
    assert!(stderr.contains("llm_unavailable"), "{stderr}");
    assert!(stderr.contains("DeepSeek"), "{stderr}");

    // 504：写请求不自动重试，提示直连 / Idempotency-Key
    let stderr = run_case(504, "gateway timeout");
    assert!(stderr.contains("504"), "{stderr}");
    assert!(stderr.contains("Idempotency-Key"), "{stderr}");
}

#[test]
fn test_cli_plan_delete_requires_yes_noninteractive() {
    let d = tempfile::tempdir().unwrap();
    let output = cli()
        .args([
            "plan",
            "delete",
            "-v",
            "v0.14.0",
            "--repo",
            "qtcloud-devops",
            "--scope",
            "cli",
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", "http://127.0.0.1:9")
        .output()
        .unwrap();
    assert!(!output.status.success());
    assert!(String::from_utf8_lossy(&output.stderr).contains("-y"));
}

#[test]
fn test_cli_contract_help() {
    let output = cli().args(["contract", "--help"]).output().unwrap();
    assert!(output.status.success());
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("contract"));
}

#[test]
fn test_cli_release_help() {
    let output = cli().args(["release", "--help"]).output().unwrap();
    assert!(output.status.success());
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("publish"));
}

// ── build audit ────────────────────────────────────────────────

#[test]
fn test_cli_build_audit() {
    let d = tempfile::tempdir().unwrap();
    std::fs::write(
        d.path().join("Cargo.toml"),
        "[package]\nname = \"test\"\nversion = \"0.1.0\"\n",
    )
    .unwrap();
    let output = cli()
        .args(["build", "audit"])
        .current_dir(d.path())
        .output()
        .unwrap();
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("编译器"), "应显示编译器检查: {}", stdout);
}

// ── auth / 鉴权 e2e ────────────────────────────────────────────

#[derive(Debug, Clone)]
struct MockRequest {
    method: String,
    path: String,
    headers: Vec<(String, String)>,
    body: String,
}

impl MockRequest {
    fn header(&self, name: &str) -> Option<&str> {
        self.headers
            .iter()
            .find(|(key, _)| key.eq_ignore_ascii_case(name))
            .map(|(_, value)| value.as_str())
    }
}

fn find_bytes(haystack: &[u8], needle: &[u8]) -> Option<usize> {
    haystack.windows(needle.len()).position(|w| w == needle)
}

fn read_http_request(stream: &mut std::net::TcpStream) -> Vec<u8> {
    use std::io::Read;
    let mut raw = Vec::new();
    let mut buf = [0u8; 4096];
    loop {
        match stream.read(&mut buf) {
            Ok(0) => break,
            Ok(n) => {
                raw.extend_from_slice(&buf[..n]);
                if let Some(split) = find_bytes(&raw, b"\r\n\r\n") {
                    let head = String::from_utf8_lossy(&raw[..split]).to_lowercase();
                    let content_length = head
                        .lines()
                        .find_map(|line| {
                            line.strip_prefix("content-length:")
                                .and_then(|v| v.trim().parse::<usize>().ok())
                        })
                        .unwrap_or(0);
                    if raw.len() >= split + 4 + content_length {
                        break;
                    }
                }
            }
            Err(_) => break,
        }
    }
    raw
}

fn parse_http_request(raw: &[u8]) -> MockRequest {
    let split = find_bytes(raw, b"\r\n\r\n").unwrap_or(raw.len());
    let head = String::from_utf8_lossy(&raw[..split]).to_string();
    let body = if split + 4 <= raw.len() {
        String::from_utf8_lossy(&raw[split + 4..]).to_string()
    } else {
        String::new()
    };
    let mut lines = head.split("\r\n");
    let request_line = lines.next().unwrap_or("");
    let mut parts = request_line.split_whitespace();
    let method = parts.next().unwrap_or("").to_string();
    let path = parts.next().unwrap_or("").to_string();
    let headers = lines
        .filter_map(|line| {
            let (key, value) = line.split_once(':')?;
            Some((key.trim().to_string(), value.trim().to_string()))
        })
        .collect();
    MockRequest {
        method,
        path,
        headers,
        body,
    }
}

/// 启动本地 mock HTTP 服务，按 handler 响应指定次数的请求，结束后返回捕获的请求列表。
fn spawn_mock_http<F>(
    requests: usize,
    handler: F,
) -> (String, std::thread::JoinHandle<Vec<MockRequest>>)
where
    F: Fn(&MockRequest) -> (u16, String) + Send + 'static,
{
    use std::io::Write;
    let listener = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
    listener.set_nonblocking(true).unwrap();
    let addr = listener.local_addr().unwrap();
    let handle = std::thread::spawn(move || {
        let deadline = std::time::Instant::now() + std::time::Duration::from_secs(20);
        let mut served = 0;
        let mut captured = Vec::new();
        while served < requests && std::time::Instant::now() < deadline {
            match listener.accept() {
                Ok((mut stream, _)) => {
                    let _ = stream.set_nonblocking(false);
                    let _ = stream.set_read_timeout(Some(std::time::Duration::from_secs(2)));
                    let raw = read_http_request(&mut stream);
                    let req = parse_http_request(&raw);
                    let (status, body) = handler(&req);
                    let reason = match status {
                        200 => "OK",
                        201 => "Created",
                        204 => "No Content",
                        400 => "Bad Request",
                        401 => "Unauthorized",
                        403 => "Forbidden",
                        404 => "Not Found",
                        409 => "Conflict",
                        500 => "Internal Server Error",
                        503 => "Service Unavailable",
                        _ => "Status",
                    };
                    let resp = format!(
                        "HTTP/1.1 {status} {reason}\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}",
                        body.len()
                    );
                    let _ = stream.write_all(resp.as_bytes());
                    let _ = stream.flush();
                    captured.push(req);
                    served += 1;
                }
                Err(e) if e.kind() == std::io::ErrorKind::WouldBlock => {
                    std::thread::sleep(std::time::Duration::from_millis(10));
                }
                Err(_) => break,
            }
        }
        captured
    });
    (format!("http://{addr}"), handle)
}

#[test]
fn test_cli_auth_help() {
    let output = cli().args(["auth", "--help"]).output().unwrap();
    assert!(output.status.success());
    let stdout = String::from_utf8_lossy(&output.stdout);
    for sub in ["login", "status", "logout"] {
        assert!(stdout.contains(sub), "auth --help 应包含 {sub}: {stdout}");
    }
}

#[test]
fn test_cli_auth_login_status_logout_against_mock_auth() {
    let (base, handle) = spawn_mock_http(8, |req| {
        match (req.method.as_str(), req.path.as_str()) {
        ("POST", "/oauth/device_authorization") => (
            200,
            r#"{"device_code":"dc","user_code":"BCDF-GHJK","verification_uri":"https://auth.example/activate","verification_uri_complete":"https://auth.example/activate?user_code=BCDFGHJK","expires_in":600,"interval":1}"#.to_string(),
        ),
        ("POST", "/oauth/token") => (200, r#"{"access_token":"login-jwt"}"#.to_string()),
        ("POST", "/tokens") => (
            200,
            r#"{"id":"t1","name":"dev","prefix":"qtpat_12345678","token":"qtpat_12345678secret","expires_at":null}"#.to_string(),
        ),
        ("GET", "/userinfo") => (
            200,
            r#"{"sub":"u1","preferred_username":"alice","name":"Alice","email":"alice@example.com","role":"admin"}"#.to_string(),
        ),
        ("GET", "/tokens") => (
            200,
            r#"{"tokens":[{"id":"t1","prefix":"qtpat_12345678","expires_at":null,"revoked_at":null}]}"#.to_string(),
        ),
        ("DELETE", "/tokens/t1") => (200, String::new()),
        _ => (404, r#"{"error":"not_found"}"#.to_string()),
    }
    });
    let d = tempfile::tempdir().unwrap();
    let cred = d.path().join("credentials.json");
    let run = |args: &[&str]| {
        cli()
            .args(args)
            .env("QTCLOUD_CREDENTIALS", &cred)
            .env("QTCLOUD_AUTH_BASE_URL", &base)
            .env_remove("QTCLOUD_DEVOPS_TOKEN")
            .output()
            .unwrap()
    };

    let output = run(&["auth", "login", "--name", "dev"]);
    assert!(
        output.status.success(),
        "login stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("BCDF-GHJK"), "{stdout}");
    assert!(stdout.contains("已登录"), "{stdout}");
    assert!(!stdout.contains("qtpat_12345678secret"));

    let saved: serde_json::Value =
        serde_json::from_str(&std::fs::read_to_string(&cred).unwrap()).unwrap();
    assert_eq!(saved[base.as_str()]["token"], "qtpat_12345678secret");
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        let mode = std::fs::metadata(&cred).unwrap().permissions().mode() & 0o777;
        assert_eq!(mode, 0o600, "凭据文件权限应为 0600");
    }

    let output = run(&["auth", "status"]);
    assert!(
        output.status.success(),
        "status stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("alice（Alice）"), "{stdout}");
    assert!(stdout.contains("永不过期"), "{stdout}");
    assert!(stdout.contains("本地凭据"), "{stdout}");
    assert!(!stdout.contains("qtpat_12345678secret"));

    let output = run(&["auth", "logout"]);
    assert!(
        output.status.success(),
        "logout stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    assert!(String::from_utf8_lossy(&output.stdout).contains("已退出"));
    let after: serde_json::Value =
        serde_json::from_str(&std::fs::read_to_string(&cred).unwrap()).unwrap();
    assert!(after.get(base.as_str()).is_none(), "logout 应清除本地凭据");

    let output = run(&["auth", "status"]);
    assert!(!output.status.success());
    assert!(String::from_utf8_lossy(&output.stderr).contains("auth login"));

    let requests = handle.join().unwrap();
    assert_eq!(requests.len(), 8);
    assert_eq!(requests[0].path, "/oauth/device_authorization");
    assert!(requests[0].body.contains("client_id=qtcloud-devops-cli"));
    assert_eq!(requests[2].path, "/tokens");
    assert_eq!(
        requests[2].header("authorization"),
        Some("Bearer login-jwt")
    );
    assert_eq!(requests[3].path, "/userinfo");
    assert_eq!(
        requests[3].header("authorization"),
        Some("Bearer qtpat_12345678secret")
    );
    assert_eq!(requests[7].method, "DELETE");
    assert_eq!(requests[7].path, "/tokens/t1");
}

#[test]
fn test_cli_auth_status_not_logged_in() {
    let d = tempfile::tempdir().unwrap();
    let cred = d.path().join("missing.json");
    let output = cli()
        .args(["auth", "status"])
        .env("QTCLOUD_CREDENTIALS", &cred)
        .env_remove("QTCLOUD_DEVOPS_TOKEN")
        .output()
        .unwrap();
    assert!(!output.status.success());
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("auth login"), "{stderr}");
}

#[test]
fn test_cli_plan_write_without_token_reports_login_hint() {
    let (base, handle) = spawn_mock_http(2, |req| {
        // 无论请求内容是什么都回 401，并记录是否带过 Authorization。
        let _ = req;
        (
            401,
            r#"{"error":{"code":"invalid_token","message":"令牌无效或已过期"}}"#.to_string(),
        )
    });
    let d = tempfile::tempdir().unwrap();
    let cred = d.path().join("missing.json");
    let run = |args: &[&str]| {
        cli()
            .args(args)
            .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
            .env("QTCLOUD_CREDENTIALS", &cred)
            .env_remove("QTCLOUD_DEVOPS_TOKEN")
            .output()
            .unwrap()
    };

    let output = run(&[
        "plan", "add", "-v", "v0.1.0", "--repo", "r", "--scope", "cli", "--title", "x",
    ]);
    assert!(!output.status.success());
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("401"), "{stderr}");
    assert!(stderr.contains("auth login"), "{stderr}");

    let output = run(&[
        "plan", "add", "-v", "v0.1.0", "--repo", "r", "--scope", "cli", "--title", "x", "--json",
    ]);
    assert!(!output.status.success());
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("invalid_token"), "{stderr}");
    assert!(
        stderr.contains("{\"error\":"),
        "--json 应保留 provider 错误体: {stderr}"
    );

    let requests = handle.join().unwrap();
    assert_eq!(requests.len(), 2, "写请求遇到 401 不应自动重试");
    assert!(requests.iter().all(|r| r.header("authorization").is_none()));
}

#[test]
fn test_cli_plan_write_sends_token_from_env_then_file() {
    let plan_body = r#"{"id":"p1","repo":"r","scope":"cli","version":"v0.1.0","prerelease":false,"items":[{"id":"i1","title":"x","category":"","done":false,"created_at":"","updated_at":""}],"progress":{"done":0,"total":1}}"#;
    let (base, handle) = spawn_mock_http(2, move |req| match req.header("authorization") {
        Some("Bearer qtpat_env") | Some("Bearer qtpat_file") => (201, plan_body.to_string()),
        _ => (
            401,
            r#"{"error":{"code":"unauthorized","message":"缺少访问令牌"}}"#.to_string(),
        ),
    });
    let d = tempfile::tempdir().unwrap();
    let cred = d.path().join("credentials.json");
    std::fs::write(
        &cred,
        r#"{"http://auth.test":{"token":"qtpat_file","name":"t","created_at":"1"}}"#,
    )
    .unwrap();
    let args = [
        "plan", "add", "-v", "v0.1.0", "--repo", "r", "--scope", "cli", "--title", "x",
    ];

    let output = cli()
        .args(args)
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .env("QTCLOUD_CREDENTIALS", &cred)
        .env("QTCLOUD_AUTH_BASE_URL", "http://auth.test")
        .env("QTCLOUD_DEVOPS_TOKEN", "qtpat_env")
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "env token 写入失败: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    assert!(String::from_utf8_lossy(&output.stdout).contains("已添加"));

    let output = cli()
        .args(args)
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .env("QTCLOUD_CREDENTIALS", &cred)
        .env("QTCLOUD_AUTH_BASE_URL", "http://auth.test")
        .env_remove("QTCLOUD_DEVOPS_TOKEN")
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "file token 写入失败: {}",
        String::from_utf8_lossy(&output.stderr)
    );

    let requests = handle.join().unwrap();
    assert_eq!(requests.len(), 2);
    assert_eq!(
        requests[0].header("authorization"),
        Some("Bearer qtpat_env")
    );
    assert_eq!(
        requests[1].header("authorization"),
        Some("Bearer qtpat_file")
    );
}

// ── 阶段产出上报 / 审计上报 ──────────────────────────────────

#[test]
fn test_cli_build_report_reports_artifact_and_revision() {
    let (base, handle) = spawn_mock_http(3, |req| match (req.method.as_str(), req.path.as_str()) {
        ("GET", "/contract") => (
            404,
            r#"{"error":{"code":"not_found","message":"契约不存在"}}"#.to_string(),
        ),
        ("PUT", "/repos/r/scopes/cli/versions/v0.12.0-beta.4/artifact") => (201, "{}".to_string()),
        ("PUT", "/repos/r/scopes/cli/versions/v0.12.0-beta.4/revision") => (200, "{}".to_string()),
        _ => (
            404,
            r#"{"error":{"code":"not_found","message":"unexpected"}}"#.to_string(),
        ),
    });
    let d = tempfile::tempdir().unwrap();
    std::fs::create_dir_all(d.path().join("src/cli")).unwrap();
    std::fs::write(
        d.path().join("src/cli/Cargo.toml"),
        "[package]\nname = \"cli\"\nversion = \"0.12.0-beta.4\"\n",
    )
    .unwrap();
    let file = d.path().join("artifacts.json");
    std::fs::write(
        &file,
        r#"{"artifacts":[{"name":"cli-linux","kind":"binary","digest":"sha256:abc"}]}"#,
    )
    .unwrap();
    let output = cli()
        .args([
            "build",
            "report",
            "--repo",
            "r",
            "--scope",
            "cli",
            "-v",
            "v0.12.0-beta.4",
            "--file",
            file.to_str().unwrap(),
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .env("QTCLOUD_DEVOPS_CACHE_DIR", d.path().join("cache"))
        .env("QTCLOUD_CREDENTIALS", d.path().join("missing.json"))
        .env("QTCLOUD_DEVOPS_TOKEN", "qtpat_test")
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("已上报 artifact"), "{stdout}");
    assert!(
        stdout.contains("已上报 build 阶段完成 revision"),
        "{stdout}"
    );

    let requests = handle.join().unwrap();
    assert_eq!(
        requests.len(),
        3,
        "expected contract probe + artifact + revision"
    );
    assert_eq!(requests[0].path, "/contract");
    assert_eq!(requests[1].method, "PUT");
    assert_eq!(
        requests[1].path,
        "/repos/r/scopes/cli/versions/v0.12.0-beta.4/artifact"
    );
    assert_eq!(
        requests[1].header("authorization"),
        Some("Bearer qtpat_test")
    );
    assert!(
        requests[1].body.contains("cli-linux"),
        "{}",
        requests[1].body
    );
    assert_eq!(
        requests[2].path,
        "/repos/r/scopes/cli/versions/v0.12.0-beta.4/revision"
    );
    assert!(requests[2].body.contains("build 阶段完成"));
}

#[test]
fn test_cli_test_report_reports_use_case_and_revision() {
    let (base, handle) = spawn_mock_http(3, |req| match (req.method.as_str(), req.path.as_str()) {
        ("GET", "/contract") => (
            404,
            r#"{"error":{"code":"not_found","message":"契约不存在"}}"#.to_string(),
        ),
        ("PUT", "/repos/r/scopes/cli/versions/v0.1.0/use-case") => (201, "{}".to_string()),
        ("PUT", "/repos/r/scopes/cli/versions/v0.1.0/revision") => (200, "{}".to_string()),
        _ => (
            404,
            r#"{"error":{"code":"not_found","message":"unexpected"}}"#.to_string(),
        ),
    });
    let d = tempfile::tempdir().unwrap();
    let file = d.path().join("use-cases.json");
    std::fs::write(
        &file,
        r#"{"cases":[{"key":"plan.show","title":"查看规划","status":"passed"}]}"#,
    )
    .unwrap();
    let output = cli()
        .args([
            "test",
            "report",
            "--repo",
            "r",
            "--scope",
            "cli",
            "-v",
            "v0.1.0",
            "--file",
            file.to_str().unwrap(),
        ])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .env("QTCLOUD_DEVOPS_CACHE_DIR", d.path().join("cache"))
        .env("QTCLOUD_CREDENTIALS", d.path().join("missing.json"))
        .env("QTCLOUD_DEVOPS_TOKEN", "qtpat_test")
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("已上报 use-case"), "{stdout}");
    assert!(stdout.contains("已上报 test 阶段完成 revision"), "{stdout}");
    let requests = handle.join().unwrap();
    assert_eq!(requests.len(), 3);
    assert_eq!(
        requests[1].path,
        "/repos/r/scopes/cli/versions/v0.1.0/use-case"
    );
    assert!(requests[1].body.contains("plan.show"));
    assert_eq!(
        requests[2].path,
        "/repos/r/scopes/cli/versions/v0.1.0/revision"
    );
    assert!(requests[2].body.contains("test 阶段完成"));
}

#[test]
fn test_cli_build_audit_auto_reports_when_token_present() {
    let (base, handle) = spawn_mock_http(2, |req| match (req.method.as_str(), req.path.as_str()) {
        ("GET", "/contract") => (
            404,
            r#"{"error":{"code":"not_found","message":"契约不存在"}}"#.to_string(),
        ),
        ("POST", "/audits") => (201, "{}".to_string()),
        _ => (
            404,
            r#"{"error":{"code":"not_found","message":"unexpected"}}"#.to_string(),
        ),
    });
    let d = tempfile::tempdir().unwrap();
    let output = cli()
        .args(["build", "audit"])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .env("QTCLOUD_DEVOPS_CACHE_DIR", d.path().join("cache"))
        .env("QTCLOUD_CREDENTIALS", d.path().join("missing.json"))
        .env("QTCLOUD_DEVOPS_TOKEN", "qtpat_test")
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let requests = handle.join().unwrap();
    assert_eq!(requests.len(), 2);
    assert_eq!(requests[1].method, "POST");
    assert_eq!(requests[1].path, "/audits");
    assert_eq!(
        requests[1].header("authorization"),
        Some("Bearer qtpat_test")
    );
    assert!(
        requests[1].body.contains("\"kind\":\"build\""),
        "{}",
        requests[1].body
    );
    assert!(requests[1].body.contains("compiler"));
}

#[test]
fn test_cli_test_audit_auto_reports_when_token_present() {
    let (base, handle) = spawn_mock_http(2, |req| match (req.method.as_str(), req.path.as_str()) {
        ("GET", "/contract") => (
            404,
            r#"{"error":{"code":"not_found","message":"契约不存在"}}"#.to_string(),
        ),
        ("POST", "/audits") => (201, "{}".to_string()),
        _ => (
            404,
            r#"{"error":{"code":"not_found","message":"unexpected"}}"#.to_string(),
        ),
    });
    let d = tempfile::tempdir().unwrap();
    let output = cli()
        .args(["test", "audit"])
        .current_dir(d.path())
        .env("QTCLOUD_DEVOPS_API_BASE_URL", &base)
        .env("QTCLOUD_DEVOPS_CACHE_DIR", d.path().join("cache"))
        .env("QTCLOUD_CREDENTIALS", d.path().join("missing.json"))
        .env("QTCLOUD_DEVOPS_TOKEN", "qtpat_test")
        .output()
        .unwrap();
    assert!(
        output.status.success(),
        "stderr: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let requests = handle.join().unwrap();
    assert_eq!(requests.len(), 2);
    assert_eq!(requests[1].path, "/audits");
    assert!(
        requests[1].body.contains("\"kind\":\"test\""),
        "{}",
        requests[1].body
    );
    assert!(requests[1].body.contains("fn_coverage"));
}
