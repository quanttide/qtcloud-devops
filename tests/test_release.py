"""发布记录（release）API 契约测试。"""

from __future__ import annotations

import json

from support import REPO, create_repo, seed_ledger


def _seed_repo(provider, name: str = REPO, **fields) -> dict:
    return create_repo(provider.client, name, **fields)


def test_create_release_defaults_to_staged(provider) -> None:
    _seed_repo(provider)
    resp = provider.client.post("/releases", {"version": "cli/v0.14.0"})
    assert resp.status == 201
    rel = resp.json()
    assert rel["id"]
    assert rel["repo"] == REPO
    assert rel["scope"] == "cli"
    assert rel["version"] == "cli/v0.14.0"
    assert rel["prerelease"] is False
    assert rel["status"] == "staged"
    assert "notes" not in rel
    assert rel["created_at"] and rel["updated_at"]

    got = provider.client.get(f"/releases/{rel['id']}")
    assert got.status == 200
    assert got.json() == rel


def test_create_release_root_scope_and_prerelease(provider) -> None:
    _seed_repo(provider)
    root = provider.client.post("/releases", {"version": "v1.0.0"}).json()
    assert root["scope"] == "root"

    pre = provider.client.post("/releases", {"version": "cli/v0.15.0-rc.1"}).json()
    assert pre["scope"] == "cli"
    assert pre["prerelease"] is True


def test_create_release_requires_registered_repo(provider) -> None:
    resp = provider.client.post("/releases", {"version": "v1.0.0"})
    assert resp.status == 404
    assert resp.error_code() == "not_found"

    resp = provider.client.post("/releases", {"repo": "missing", "version": "v1.0.0"})
    assert resp.status == 404
    assert resp.error_code() == "not_found"


def test_create_release_uses_repo_default_scope(provider) -> None:
    # 无 scope 前缀版本归属仓库 default_scope，不再硬编码 root。
    _seed_repo(provider, default_scope="trunk")
    root = provider.client.post("/releases", {"version": "v1.0.0"}).json()
    assert root["repo"] == REPO
    assert root["scope"] == "trunk"

    prefixed = provider.client.post("/releases", {"version": "cli/v1.0.0"}).json()
    assert prefixed["scope"] == "cli"


def test_create_release_multi_repo(provider) -> None:
    _seed_repo(provider)
    _seed_repo(provider, "other-repo")
    a = provider.client.post("/releases", {"version": "v1.0.0"}).json()
    b = provider.client.post("/releases", {"repo": "other-repo", "version": "v1.0.0"}).json()
    assert a["repo"] == REPO and b["repo"] == "other-repo"
    assert a["id"] != b["id"]

    listed = provider.client.get("/releases?repo=other-repo").json()
    assert [r["id"] for r in listed] == [b["id"]]


def test_create_release_validation_and_conflict(provider) -> None:
    _seed_repo(provider)
    client = provider.client
    for version in ["", "0.14.0", "cli/0.14.0", "cli/v0.14"]:
        resp = client.post("/releases", {"version": version})
        assert resp.status == 400, f"version={version!r}"
        assert resp.error_code() == "invalid_request"

    for body in [
        {"version": "cli/v0.14.0", "status": "yanked"},
        {"version": "cli/v0.14.0", "commit": "abc"},
        {"repo": "bad name", "version": "cli/v0.14.0"},
    ]:
        resp = client.post("/releases", body)
        assert resp.status == 400, f"body={body!r}"
        assert resp.error_code() == "invalid_request"

    resp = client.request("POST", "/releases", raw="not-json")
    assert resp.status == 400
    assert resp.error_code() == "invalid_request"

    # 直接创建 published 需账本四件套齐全。
    seed_ledger(client, "v0.14.0", scope="cli")
    resp = client.post(
        "/releases", {"version": "cli/v0.14.0", "status": "published", "notes": "首发"}
    )
    assert resp.status == 201
    assert resp.json()["status"] == "published"
    assert resp.json()["notes"] == "首发"

    dup = client.post("/releases", {"version": "cli/v0.14.0"})
    assert dup.status == 409
    assert dup.error_code() == "conflict"


def test_release_lifecycle_state_machine(provider) -> None:
    _seed_repo(provider)
    client = provider.client
    rid = client.post("/releases", {"version": "cli/v0.14.0"}).json()["id"]
    seed_ledger(client, "v0.14.0", scope="cli")

    # staged 不能直接 yank
    resp = client.post(f"/releases/{rid}/yank")
    assert resp.status == 409
    assert resp.error_code() == "conflict"

    # staged -> published（需账本四件套齐全）
    resp = client.post(f"/releases/{rid}/publish")
    assert resp.status == 200
    assert resp.json()["status"] == "published"
    assert client.get(f"/repos/{REPO}/scopes/cli/versions/v0.14.0").json()["lifecycle"] == "released"

    # published 不能再次 publish
    resp = client.post(f"/releases/{rid}/publish")
    assert resp.status == 409
    assert resp.error_code() == "conflict"

    # published -> yanked
    resp = client.post(f"/releases/{rid}/yank")
    assert resp.status == 200
    assert resp.json()["status"] == "yanked"
    assert client.get(f"/repos/{REPO}/scopes/cli/versions/v0.14.0").json()["lifecycle"] == "yanked"

    # yanked 是终态
    assert client.post(f"/releases/{rid}/yank").status == 409
    assert client.post(f"/releases/{rid}/publish").status == 409

    # 不存在的记录
    missing = client.post("/releases/missing/publish")
    assert missing.status == 404
    assert missing.error_code() == "not_found"
    assert client.post("/releases/missing/yank").status == 404


def test_publish_requires_ledger_readiness(provider) -> None:
    _seed_repo(provider)
    client = provider.client
    rid = client.post("/releases", {"version": "cli/v0.13.0"}).json()["id"]

    resp = client.post(f"/releases/{rid}/publish")
    assert resp.status == 409
    assert resp.error_code() == "conflict"

    resp = client.post("/releases", {"version": "cli/v0.13.1", "status": "published"})
    assert resp.status == 409
    assert resp.error_code() == "conflict"

    seed_ledger(client, "v0.13.0", scope="cli")
    resp = client.post(f"/releases/{rid}/publish")
    assert resp.status == 200
    assert resp.json()["status"] == "published"


def test_list_releases_filters(provider) -> None:
    _seed_repo(provider)
    client = provider.client
    a = client.post("/releases", {"version": "cli/v0.14.0"}).json()
    seed_ledger(client, "v0.15.0", scope="cli")
    b = client.post("/releases", {"version": "cli/v0.15.0", "status": "published"}).json()
    c = client.post("/releases", {"version": "provider/v0.1.0"}).json()

    all_ids = {r["id"] for r in client.get("/releases").json()}
    assert all_ids == {a["id"], b["id"], c["id"]}

    cli = client.get("/releases?scope=cli").json()
    assert {r["id"] for r in cli} == {a["id"], b["id"]}

    staged = client.get("/releases?status=staged").json()
    assert {r["id"] for r in staged} == {a["id"], c["id"]}

    combo = client.get("/releases?scope=cli&status=published").json()
    assert [r["id"] for r in combo] == [b["id"]]

    assert len(client.get(f"/releases?repo={REPO}").json()) == 3
    assert client.get("/releases?repo=missing").json() == []

    bad = client.get("/releases?status=bogus")
    assert bad.status == 400
    assert bad.error_code() == "invalid_request"

    missing = client.get("/releases/missing")
    assert missing.status == 404
    assert missing.error_code() == "not_found"


def test_legacy_release_without_repo_reads_default(provider) -> None:
    # 存量记录缺少 repo 字段：读取时按 qtcloud-devops 归属。
    releases_dir = provider.storage_dir / "releases"
    releases_dir.mkdir(parents=True, exist_ok=True)
    legacy = {
        "id": "legacy-release",
        "scope": "root",
        "version": "v0.0.1",
        "prerelease": False,
        "status": "published",
        "created_at": "2026-01-01T00:00:00Z",
        "updated_at": "2026-01-01T00:00:00Z",
    }
    (releases_dir / "legacy-release.json").write_text(json.dumps(legacy), encoding="utf-8")

    got = provider.client.get("/releases/legacy-release")
    assert got.status == 200
    assert got.json()["repo"] == REPO

    listed = provider.client.get("/releases").json()
    assert len(listed) == 1
    assert listed[0]["repo"] == REPO
