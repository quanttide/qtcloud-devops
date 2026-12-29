"""仓库 / scope / 版本注册表（registry）API 契约测试。"""

from __future__ import annotations

import json

from support import (
    REPO,
    SCOPE,
    ApiClient,
    create_repo,
    create_scope,
    create_version,
    plan_path,
    revision_path,
    scope_path,
    version_path,
    versions_path,
)


def test_list_repos_empty(provider) -> None:
    resp = provider.client.get("/repos")
    assert resp.status == 200
    assert resp.json() == []


def test_create_and_get_repo(provider) -> None:
    resp = provider.client.post(
        "/repos",
        {
            "name": "qtcloud-devops",
            "description": "  DevOps 基础设施 ",
            "url": "https://example.com/qtcloud-devops",
        },
    )
    assert resp.status == 201
    repo = resp.json()
    assert repo["id"]
    assert repo["name"] == "qtcloud-devops"
    assert repo["description"] == "DevOps 基础设施"
    assert repo["url"] == "https://example.com/qtcloud-devops"
    assert repo["default_scope"] == "root"
    assert repo["created_at"] and repo["updated_at"]

    got = provider.client.get("/repos/qtcloud-devops")
    assert got.status == 200
    assert got.json() == repo

    listed = provider.client.get("/repos")
    assert listed.status == 200
    assert [r["name"] for r in listed.json()] == ["qtcloud-devops"]


def test_create_repo_conflict(provider) -> None:
    create_repo(provider.client)
    resp = provider.client.post("/repos", {"name": REPO})
    assert resp.status == 409
    assert resp.error_code() == "conflict"


def test_create_repo_validation(provider) -> None:
    for name in ["", "   ", "bad name", "a/b"]:
        resp = provider.client.post("/repos", {"name": name})
        assert resp.status == 400, f"name={name!r}"
        assert resp.error_code() == "invalid_request"

    resp = provider.client.request("POST", "/repos", raw="not-json")
    assert resp.status == 400
    assert resp.error_code() == "invalid_request"

    resp = provider.client.post("/repos", {"name": "x", "id": "server-side"})
    assert resp.status == 400
    assert resp.error_code() == "invalid_request"


def test_get_missing_repo(provider) -> None:
    resp = provider.client.get("/repos/missing")
    assert resp.status == 404
    assert resp.error_code() == "not_found"


def test_scope_lifecycle(provider) -> None:
    create_repo(provider.client)
    resp = provider.client.post(
        f"/repos/{REPO}/scopes", {"name": SCOPE, "dir": "src/cli", "language": "rust"}
    )
    assert resp.status == 201
    scope = resp.json()
    assert scope["id"]
    assert scope["repo"] == REPO
    assert scope["name"] == SCOPE
    assert scope["dir"] == "src/cli"
    assert scope["language"] == "rust"

    got = provider.client.get(scope_path())
    assert got.status == 200
    assert got.json() == scope

    listed = provider.client.get(f"/repos/{REPO}/scopes")
    assert listed.status == 200
    assert [s["name"] for s in listed.json()] == [SCOPE]

    dup = provider.client.post(f"/repos/{REPO}/scopes", {"name": SCOPE})
    assert dup.status == 409
    assert dup.error_code() == "conflict"


def test_scope_requires_existing_repo(provider) -> None:
    resp = provider.client.post("/repos/missing/scopes", {"name": SCOPE})
    assert resp.status == 404
    assert resp.error_code() == "not_found"
    assert provider.client.get("/repos/missing/scopes").status == 404
    assert provider.client.get("/repos/missing/scopes/cli").status == 404


def test_scope_validation(provider) -> None:
    create_repo(provider.client)
    for name in ["", "bad name"]:
        resp = provider.client.post(f"/repos/{REPO}/scopes", {"name": name})
        assert resp.status == 400
        assert resp.error_code() == "invalid_request"

    missing = provider.client.get("/repos/qtcloud-devops/scopes/missing")
    assert missing.status == 404
    assert missing.error_code() == "not_found"


def test_version_lifecycle_and_prerelease(provider) -> None:
    create_repo(provider.client)
    create_scope(provider.client)

    created = create_version(provider.client, "v0.14.0")
    assert created["repo"] == REPO
    assert created["scope"] == SCOPE
    assert created["version"] == "v0.14.0"
    assert created["prerelease"] is False
    assert created["lifecycle"] == "planned"

    rc = create_version(provider.client, "v0.14.0-rc.1")
    assert rc["prerelease"] is True

    got = provider.client.get(version_path("v0.14.0"))
    assert got.status == 200
    assert got.json() == created

    listed = provider.client.get(versions_path())
    assert listed.status == 200
    # 按 version 升序（字典序）：v0.14.0 < v0.14.0-rc.1
    assert [v["version"] for v in listed.json()] == ["v0.14.0", "v0.14.0-rc.1"]


def test_create_version_validation_and_conflict(provider) -> None:
    create_repo(provider.client)
    create_scope(provider.client)

    for version in ["", "0.14.0", "v0.14", "cli/v0.14.0", "v0.14.0-"]:
        resp = provider.client.post(versions_path(), {"version": version})
        assert resp.status == 400, f"version={version!r}"
        assert resp.error_code() == "invalid_request"

    resp = provider.client.post(versions_path(), {"version": "v0.14.0", "repo": "other"})
    assert resp.status == 400
    assert resp.error_code() == "invalid_request"

    create_version(provider.client, "v0.14.0")
    dup = provider.client.post(versions_path(), {"version": "v0.14.0"})
    assert dup.status == 409
    assert dup.error_code() == "conflict"


def test_version_requires_registry_scope(provider) -> None:
    create_repo(provider.client)
    resp = provider.client.post(f"/repos/{REPO}/scopes/missing/versions", {"version": "v0.14.0"})
    assert resp.status == 404
    assert resp.error_code() == "not_found"
    assert provider.client.get("/repos/missing/scopes/cli/versions").status == 404


def test_repo_default_scope(provider) -> None:
    create_repo(provider.client, default_scope="trunk")
    got = provider.client.get(f"/repos/{REPO}")
    assert got.status == 200
    assert got.json()["default_scope"] == "trunk"

    listed = provider.client.get("/repos").json()
    assert listed[0]["default_scope"] == "trunk"

    bad = provider.client.post("/repos", {"name": "x", "default_scope": "bad name"})
    assert bad.status == 400
    assert bad.error_code() == "invalid_request"


def test_version_lifecycle_filter(provider) -> None:
    create_repo(provider.client)
    create_scope(provider.client)

    assert create_version(provider.client, "v0.14.0")["lifecycle"] == "planned"
    assert create_version(provider.client, "v0.15.0", lifecycle="released")["lifecycle"] == "released"
    assert create_version(provider.client, "v0.16.0", lifecycle="yanked")["lifecycle"] == "yanked"

    bad = provider.client.post(versions_path(), {"version": "v0.17.0", "lifecycle": "draft"})
    assert bad.status == 400
    assert bad.error_code() == "invalid_request"

    def listed(query: str) -> list[str]:
        resp = provider.client.get(versions_path() + query)
        assert resp.status == 200, resp.text
        return [v["version"] for v in resp.json()]

    assert listed("") == ["v0.14.0", "v0.15.0", "v0.16.0"]
    assert listed("?lifecycle=planned") == ["v0.14.0"]
    assert listed("?lifecycle=released") == ["v0.15.0"]
    assert listed("?lifecycle=yanked") == ["v0.16.0"]

    bad_filter = provider.client.get(versions_path() + "?lifecycle=bogus")
    assert bad_filter.status == 400
    assert bad_filter.error_code() == "invalid_request"


def test_legacy_records_are_normalized(provider) -> None:
    # 存量仓库缺 default_scope → 按 root 读取。
    repos_dir = provider.storage_dir / "repos"
    repos_dir.mkdir(parents=True, exist_ok=True)
    legacy_repo = {
        "id": "legacy-repo",
        "name": "legacy-repo",
        "created_at": "2026-01-01T00:00:00Z",
        "updated_at": "2026-01-01T00:00:00Z",
    }
    (repos_dir / "legacy-repo.json").write_text(json.dumps(legacy_repo), encoding="utf-8")
    got = provider.client.get("/repos/legacy-repo")
    assert got.status == 200
    assert got.json()["default_scope"] == "root"
    assert provider.client.get("/repos").json()[0]["default_scope"] == "root"

    # 存量版本缺 lifecycle → 按 planned 读取。
    create_repo(provider.client)
    create_scope(provider.client)
    versions_dir = provider.storage_dir / "versions"
    versions_dir.mkdir(parents=True, exist_ok=True)
    legacy_version = {
        "id": "legacy-version",
        "repo": REPO,
        "scope": SCOPE,
        "version": "v0.1.0",
        "prerelease": False,
        "created_at": "2026-01-01T00:00:00Z",
        "updated_at": "2026-01-01T00:00:00Z",
    }
    (versions_dir / "legacy-version.json").write_text(
        json.dumps(legacy_version), encoding="utf-8"
    )
    got_version = provider.client.get(version_path("v0.1.0"))
    assert got_version.status == 200
    assert got_version.json()["lifecycle"] == "planned"
    assert provider.client.get(versions_path()).json()[0]["lifecycle"] == "planned"


def test_delete_repo(provider) -> None:
    client = provider.client

    # 空仓库直接删除；重复删除 404。
    create_repo(client, "tmp-repo")
    resp = client.delete("/repos/tmp-repo")
    assert resp.status == 204
    assert client.get("/repos/tmp-repo").status == 404
    assert client.delete("/repos/tmp-repo").status == 404

    # 存在 scope 时 409 并列出阻碍。
    create_repo(client, "with-scope")
    create_scope(client, "cli", repo="with-scope")
    resp = client.delete("/repos/with-scope")
    assert resp.status == 409
    assert resp.error_code() == "conflict"
    assert "cli" in resp.json()["error"]["message"]

    # 存在 release 记录时 409 并列出阻碍。
    create_repo(client, "with-release")
    rel = client.post("/releases", {"repo": "with-release", "version": "v1.0.0"})
    assert rel.status == 201, rel.text
    resp = client.delete("/repos/with-release")
    assert resp.status == 409
    assert resp.error_code() == "conflict"
    assert "v1.0.0" in resp.json()["error"]["message"]


def test_patch_repo_rename(provider) -> None:
    client = provider.client
    create_repo(client, "old-repo", default_scope="root")
    create_scope(client, "cli", repo="old-repo")
    create_version(client, "v1.0.0", scope="cli", repo="old-repo")
    resp = client.post(
        plan_path("v1.0.0", scope="cli", repo="old-repo"),
        {"items": [{"title": "x"}]},
    )
    assert resp.status == 201, resp.text
    rel = client.post("/releases", {"repo": "old-repo", "scope": "cli", "version": "v1.0.0"})
    assert rel.status == 201, rel.text

    resp = client.patch("/repos/old-repo", {"name": " new-repo "})
    assert resp.status == 200, resp.text
    assert resp.json()["name"] == "new-repo"
    assert client.get("/repos/old-repo").status == 404
    repo = client.get("/repos/new-repo").json()
    assert repo["name"] == "new-repo" and repo["default_scope"] == "root"

    # scope / version / plan / release 引用同步。
    assert client.get("/repos/new-repo/scopes/cli").json()["repo"] == "new-repo"
    assert client.get("/repos/new-repo/scopes/cli/versions/v1.0.0").json()["repo"] == "new-repo"
    plan = client.get("/repos/new-repo/scopes/cli/versions/v1.0.0/plan")
    assert plan.status == 200 and plan.json()["repo"] == "new-repo"
    releases = client.get("/releases?repo=new-repo").json()
    assert [r["version"] for r in releases] == ["cli/v1.0.0"]
    assert client.get("/releases?repo=old-repo").json() == []

    # 重名冲突 / 非法名 / 缺失 / 未知字段。
    create_repo(client, "taken")
    assert client.patch("/repos/new-repo", {"name": "taken"}).status == 409
    assert client.patch("/repos/new-repo", {"name": "bad name"}).status == 400
    assert client.patch("/repos/missing", {"name": "x"}).status == 404
    assert client.request("PATCH", "/repos/new-repo", raw='{"unknown":1}').status == 400


def test_delete_scope_cascade(provider) -> None:
    client = provider.client
    create_repo(client)
    create_scope(client, "cli")
    create_scope(client, "keep")
    create_version(client, "v1.0.0", scope="cli")
    create_version(client, "v1.1.0", scope="cli")
    for version in ("v1.0.0", "v1.1.0"):
        resp = client.post(plan_path(version, scope="cli"), {"items": [{"title": "x"}]})
        assert resp.status == 201, resp.text

    resp = client.delete(scope_path("cli"))
    assert resp.status == 204
    assert client.get(scope_path("cli")).status == 404
    assert client.get(versions_path("cli")).status == 404
    assert client.get(plan_path("v1.0.0", scope="cli")).status == 404
    assert client.get(plan_path("v1.1.0", scope="cli")).status == 404
    # 其它 scope 不受影响。
    assert client.get(scope_path("keep")).status == 200
    assert client.delete(scope_path("missing")).status == 404


def test_delete_scope_blockers(provider) -> None:
    client = provider.client
    create_repo(client)
    create_scope(client, "target")
    create_scope(client, "consumer")
    create_version(client, "v1.0.0", scope="consumer")

    def seed_release(name: str) -> None:
        resp = client.post("/releases", {"repo": REPO, "scope": name, "version": "v1.0.0"})
        assert resp.status == 201, resp.text

    def seed_revision(name: str) -> None:
        resp = client.put(revision_path("v1.0.0", scope=name), {"notes": "n"})
        assert resp.status == 201, resp.text

    def seed_artifact(name: str) -> None:
        path = f"/repos/{REPO}/scopes/{name}/versions/v1.0.0/artifact"
        resp = client.put(path, {"artifacts": [{"name": "a", "digest": "sha256:x"}]})
        assert resp.status == 201, resp.text

    def seed_use_case(name: str) -> None:
        path = f"/repos/{REPO}/scopes/{name}/versions/v1.0.0/use-case"
        resp = client.put(path, {"cases": [{"key": "k", "title": "t", "status": "passed"}]})
        assert resp.status == 201, resp.text

    def seed_deployment(name: str) -> None:
        path = f"/repos/{REPO}/scopes/{name}/versions/v1.0.0/deployment"
        resp = client.put(path, {"targets": [{"name": "prod", "status": "pending"}]})
        assert resp.status == 201, resp.text

    def seed_dependency_source(name: str) -> None:
        path = f"/repos/{REPO}/scopes/{name}/versions/v1.0.0/dependencies"
        resp = client.put(path, {"deps": [{"repo": REPO, "scope": "target", "type": "code"}]})
        assert resp.status == 201, resp.text

    def seed_dependency_target(name: str) -> None:
        path = f"/repos/{REPO}/scopes/consumer/versions/v1.0.0/dependencies"
        resp = client.put(
            path, {"deps": [{"repo": REPO, "scope": name, "type": "code", "version": "v1.0.0"}]}
        )
        assert resp.status == 201, resp.text

    def seed_audit(name: str) -> None:
        resp = client.post(
            "/audits",
            {
                "scope": name,
                "version": "v1.0.0",
                "kind": "test",
                "items": [{"name": "a", "passed": True}],
            },
        )
        assert resp.status == 201, resp.text

    cases = [
        ("rel", seed_release),
        ("rev", seed_revision),
        ("art", seed_artifact),
        ("uc", seed_use_case),
        ("dep", seed_deployment),
        ("depsrc", seed_dependency_source),
        ("deptgt", seed_dependency_target),
        ("aud", seed_audit),
    ]
    for suffix, seed in cases:
        name = f"blk-{suffix}"
        create_scope(client, name)
        create_version(client, "v1.0.0", scope=name)
        seed(name)
        resp = client.delete(scope_path(name))
        assert resp.status == 409, f"{suffix}: {resp.status} {resp.text}"
        assert resp.error_code() == "conflict"
        assert name in resp.json()["error"]["message"]
        assert client.get(scope_path(name)).status == 200


def test_patch_scope_rename_sync(provider) -> None:
    client = provider.client
    create_repo(client)
    create_scope(client, "cli")
    create_scope(client, "app")
    create_version(client, "v1.0.0", scope="cli")
    create_version(client, "v1.0.0", scope="app")

    assert client.post(plan_path("v1.0.0", scope="cli"), {"items": [{"title": "x"}]}).status == 201
    rel = client.post("/releases", {"repo": REPO, "scope": "cli", "version": "v1.0.0"})
    assert rel.status == 201, rel.text
    rev = client.put(
        revision_path("v1.0.0", scope="cli"),
        {"notes": "n", "scopes": [{"scope": "cli", "version": "v1.0.0"}]},
    )
    assert rev.status == 201, rev.text
    base = f"/repos/{REPO}/scopes/cli/versions/v1.0.0"
    assert client.put(
        base + "/artifact", {"artifacts": [{"name": "a", "digest": "sha256:x"}]}
    ).status == 201
    assert client.put(
        base + "/use-case", {"cases": [{"key": "k", "title": "t", "status": "passed"}]}
    ).status == 201
    assert client.put(base + "/deployment", {"targets": [{"name": "prod", "status": "pending"}]}).status == 201
    audit = client.post(
        "/audits",
        {"scope": "cli", "version": "v1.0.0", "kind": "test", "items": [{"name": "a", "passed": True}]},
    )
    assert audit.status == 201, audit.text
    dep = client.put(
        f"/repos/{REPO}/scopes/app/versions/v1.0.0/dependencies",
        {"deps": [{"repo": REPO, "scope": "cli", "type": "code", "version": "v1.0.0"}]},
    )
    assert dep.status == 201, dep.text

    resp = client.patch(scope_path("cli"), {"name": "client"})
    assert resp.status == 200, resp.text
    assert resp.json()["name"] == "client"
    assert client.get(scope_path("cli")).status == 404
    assert client.get(scope_path("client")).json()["name"] == "client"

    # version / plan / revision / artifact / use-case / deployment / audit 引用同步。
    assert client.get(version_path("v1.0.0", scope="client")).status == 200
    plan = client.get(plan_path("v1.0.0", scope="client"))
    assert plan.status == 200 and plan.json()["scope"] == "client"
    rev_got = client.get(revision_path("v1.0.0", scope="client"))
    assert rev_got.status == 200
    rev_body = rev_got.json()
    assert rev_body["scope"] == "client" and rev_body["scopes"][0]["scope"] == "client"
    new_base = f"/repos/{REPO}/scopes/client/versions/v1.0.0"
    assert client.get(new_base + "/artifact").status == 200
    assert client.get(new_base + "/use-case").status == 200
    assert client.get(new_base + "/deployment").status == 200
    audits = client.get(f"/audits?repo={REPO}&scope=client&version=v1.0.0").json()
    assert audits["total"] == 1

    # release scope 与 scope 前缀 version 同步。
    releases = client.get(f"/releases?repo={REPO}&scope=client").json()
    assert len(releases) == 1 and releases[0]["version"] == "client/v1.0.0"
    assert client.get(f"/releases?repo={REPO}&scope=cli").json() == []

    # 依赖目标 scope 引用同步。
    got_dep = client.get(f"/repos/{REPO}/scopes/app/versions/v1.0.0/dependencies")
    assert got_dep.status == 200
    assert got_dep.json()["deps"][0]["scope"] == "client"

    # 重名冲突 / 保留名 / 非法名 / 缺失。
    assert client.patch(scope_path("client"), {"name": "app"}).status == 409
    assert client.patch(scope_path("client"), {"name": "drift"}).status == 400
    assert client.patch(scope_path("client"), {"name": "bad name"}).status == 400
    assert client.patch(scope_path("missing"), {"name": "x"}).status == 404


def test_patch_default_scope_rename(provider) -> None:
    client = provider.client
    create_repo(client, default_scope="root")
    create_scope(client, "root")
    create_version(client, "v1.0.0", scope="root")
    rel = client.post("/releases", {"repo": REPO, "version": "v1.0.0"})
    assert rel.status == 201, rel.text

    resp = client.patch(scope_path("root"), {"name": "trunk"})
    assert resp.status == 200, resp.text
    repo = client.get(f"/repos/{REPO}").json()
    assert repo["default_scope"] == "trunk"
    releases = client.get(f"/releases?repo={REPO}&scope=trunk").json()
    assert len(releases) == 1 and releases[0]["version"] == "v1.0.0"
    assert client.get(version_path("v1.0.0", scope="trunk")).status == 200


def test_delete_version_cascade_and_conflicts(provider) -> None:
    client = provider.client
    create_repo(client)
    create_scope(client)
    create_version(client, "v1.0.0")
    create_version(client, "v1.1.0")
    for version in ("v1.0.0", "v1.1.0"):
        assert client.post(plan_path(version), {"items": [{"title": "x"}]}).status == 201

    resp = client.delete(version_path("v1.0.0"))
    assert resp.status == 204
    assert client.get(version_path("v1.0.0")).status == 404
    assert client.get(plan_path("v1.0.0")).status == 404
    # 其它版本与其 plan 保留。
    assert client.get(version_path("v1.1.0")).status == 200
    assert client.get(plan_path("v1.1.0")).status == 200
    assert client.delete(version_path("v9.9.9")).status == 404

    # release 记录阻断（预发布版本按独立记录处理）。
    create_version(client, "v2.0.0-rc.1")
    rel = client.post("/releases", {"repo": REPO, "scope": SCOPE, "version": "v2.0.0-rc.1"})
    assert rel.status == 201, rel.text
    resp = client.delete(version_path("v2.0.0-rc.1"))
    assert resp.status == 409
    assert resp.error_code() == "conflict"
    assert "v2.0.0-rc.1" in resp.json()["error"]["message"]
    assert client.get(version_path("v2.0.0-rc.1")).status == 200

    # 其它账本证据同样阻断。
    create_version(client, "v3.0.0")
    art = client.put(
        version_path("v3.0.0") + "/artifact",
        {"artifacts": [{"name": "a", "digest": "sha256:x"}]},
    )
    assert art.status == 201, art.text
    assert client.delete(version_path("v3.0.0")).status == 409


def test_registry_write_auth(auth_provider) -> None:
    client = auth_provider.client
    # 读端点公开。
    assert client.get("/repos").status == 200
    for method, path, body in [
        ("PATCH", "/repos/missing", {"name": "x"}),
        ("DELETE", "/repos/missing", None),
        ("DELETE", "/repos/missing/scopes/cli", None),
        ("DELETE", "/repos/missing/scopes/cli/versions/v1.0.0", None),
    ]:
        resp = client.request(method, path, body)
        assert resp.status == 401, f"{method} {path} -> {resp.status}"
        assert resp.error_code() == "unauthorized"

    # 有效令牌放行；无效令牌 401。
    authed = ApiClient(auth_provider.base_url, token="good-token")
    assert authed.post("/repos", {"name": "authed-repo"}).status == 201
    assert authed.delete("/repos/authed-repo").status == 204
    bad = ApiClient(auth_provider.base_url, token="bad-token")
    assert bad.delete("/repos/missing").status == 401
