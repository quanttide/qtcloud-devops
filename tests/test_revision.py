"""代码修订（revision）API 契约测试：与 docs/api-references/provider/revision.md 对齐。"""

from __future__ import annotations

from support import (
    REPO,
    SCOPE,
    create_repo,
    create_scope,
    create_version,
    revision_path,
    revisions_path,
)


def test_put_revision_creates_and_upserts(registered) -> None:
    client = registered.client
    path = revision_path("v0.14.0")
    resp = client.put(
        path,
        {
            "notes": " 新增 Revision API ",
            "scopes": [{"scope": "provider", "version": "v0.1.0"}],
            "reported_by": "ci",
        },
    )
    assert resp.status == 201
    created = resp.json()
    assert created["id"]
    assert created["repo"] == REPO
    assert created["scope"] == SCOPE
    assert created["version"] == "v0.14.0"
    assert created["prerelease"] is False
    assert created["notes"] == "新增 Revision API"
    assert created["scopes"] == [{"scope": "provider", "version": "v0.1.0"}]
    assert created["reported_by"] == "ci"
    assert created["reported_at"] and created["created_at"] and created["updated_at"]

    # 幂等 upsert：PUT 整份替换，保留 id / created_at，未提供的可选字段按清空处理
    resp = client.put(path, {"notes": "第二版"})
    assert resp.status == 200
    updated = resp.json()
    assert updated["id"] == created["id"]
    assert updated["created_at"] == created["created_at"]
    assert updated["notes"] == "第二版"
    assert updated["scopes"] == []
    assert "reported_by" not in updated


def test_put_revision_prerelease_flag(registered) -> None:
    resp = registered.client.put(revision_path("v0.14.0-rc.1"), {})
    assert resp.status == 201
    body = resp.json()
    assert body["prerelease"] is True
    assert body["scopes"] == []
    assert "notes" not in body
    assert "reported_by" not in body


def test_put_revision_validation(registered) -> None:
    client = registered.client
    path = revision_path("v0.14.0")

    resp = client.request("PUT", path, raw="not-json")
    assert resp.status == 400
    assert resp.error_code() == "invalid_request"

    bad_bodies = [
        {"commit": "abc123"},  # 与 Git 解绑：不登记 commit
        {"scopes": [{"scope": ""}]},
        {"scopes": [{"scope": "bad name"}]},
        {"scopes": [{"scope": "provider"}, {"scope": "provider"}]},
        {"scopes": [{"scope": "provider", "version": "cli/v0.1.0"}]},
    ]
    for body in bad_bodies:
        resp = client.put(path, body)
        assert resp.status == 400, f"body={body!r}"
        assert resp.error_code() == "invalid_request"

    missing = client.put(revision_path("v9.9.9"), {})
    assert missing.status == 404
    assert missing.error_code() == "not_found"


def test_get_list_and_delete_revision(registered) -> None:
    client = registered.client

    assert client.get(revision_path("v0.14.0")).status == 404
    empty = client.get(revisions_path())
    assert empty.status == 200
    assert empty.json() == []

    assert client.put(revision_path("v0.14.0"), {"notes": "a"}).status == 201
    assert client.put(revision_path("v0.14.0-rc.1"), {"notes": "b"}).status == 201

    got = client.get(revision_path("v0.14.0"))
    assert got.status == 200
    assert got.json()["notes"] == "a"

    listed = client.get(revisions_path())
    assert listed.status == 200
    assert [r["version"] for r in listed.json()] == ["v0.14.0", "v0.14.0-rc.1"]

    resp = client.delete(revision_path("v0.14.0"))
    assert resp.status == 204
    assert resp.body == b""
    assert client.get(revision_path("v0.14.0")).status == 404

    resp = client.delete(revision_path("v0.14.0"))
    assert resp.status == 404
    assert resp.error_code() == "not_found"


def test_revision_requires_registry(provider) -> None:
    client = provider.client
    create_repo(client)
    create_scope(client)
    create_version(client, "v0.14.0")

    missing = [
        ("GET", "/repos/missing/scopes/cli/revisions"),
        ("GET", revision_path("v0.14.0", repo="missing")),
        ("PUT", revision_path("v0.14.0", repo="missing")),
        ("GET", revision_path("v0.14.0", scope="missing")),
        ("PUT", revision_path("v9.9.9")),
        ("DELETE", revision_path("v9.9.9")),
    ]
    for method, path in missing:
        resp = client.request(method, path, {} if method == "PUT" else None)
        assert resp.status == 404, f"{method} {path} -> {resp.status}"
        assert resp.error_code() == "not_found"
