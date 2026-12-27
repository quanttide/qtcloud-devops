"""仓库 / scope / 版本注册表（registry）API 契约测试。"""

from __future__ import annotations

import json

from support import (
    REPO,
    SCOPE,
    create_repo,
    create_scope,
    create_version,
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
