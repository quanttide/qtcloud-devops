"""发布记录（release）API 契约测试。"""

from __future__ import annotations


def test_create_release_defaults_to_staged(provider) -> None:
    resp = provider.client.post("/releases", {"version": "cli/v0.14.0"})
    assert resp.status == 201
    rel = resp.json()
    assert rel["id"]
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
    root = provider.client.post("/releases", {"version": "v1.0.0"}).json()
    assert root["scope"] == "(root)"

    pre = provider.client.post("/releases", {"version": "cli/v0.15.0-rc.1"}).json()
    assert pre["scope"] == "cli"
    assert pre["prerelease"] is True


def test_create_release_validation_and_conflict(provider) -> None:
    client = provider.client
    for version in ["", "0.14.0", "cli/0.14.0", "cli/v0.14"]:
        resp = client.post("/releases", {"version": version})
        assert resp.status == 400, f"version={version!r}"
        assert resp.error_code() == "invalid_request"

    for body in [
        {"version": "cli/v0.14.0", "status": "retired"},
        {"version": "cli/v0.14.0", "commit": "abc"},
    ]:
        resp = client.post("/releases", body)
        assert resp.status == 400, f"body={body!r}"
        assert resp.error_code() == "invalid_request"

    resp = client.request("POST", "/releases", raw="not-json")
    assert resp.status == 400
    assert resp.error_code() == "invalid_request"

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
    client = provider.client
    rid = client.post("/releases", {"version": "cli/v0.14.0"}).json()["id"]

    # staged 不能直接 retire
    resp = client.post(f"/releases/{rid}/retire")
    assert resp.status == 409
    assert resp.error_code() == "conflict"

    # staged -> published
    resp = client.post(f"/releases/{rid}/publish")
    assert resp.status == 200
    assert resp.json()["status"] == "published"

    # published 不能再次 publish
    resp = client.post(f"/releases/{rid}/publish")
    assert resp.status == 409
    assert resp.error_code() == "conflict"

    # published -> retired
    resp = client.post(f"/releases/{rid}/retire")
    assert resp.status == 200
    assert resp.json()["status"] == "retired"

    # retired 是终态
    assert client.post(f"/releases/{rid}/retire").status == 409
    assert client.post(f"/releases/{rid}/publish").status == 409

    # 不存在的记录
    missing = client.post("/releases/missing/publish")
    assert missing.status == 404
    assert missing.error_code() == "not_found"
    assert client.post("/releases/missing/retire").status == 404


def test_list_releases_filters(provider) -> None:
    client = provider.client
    a = client.post("/releases", {"version": "cli/v0.14.0"}).json()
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

    bad = client.get("/releases?status=bogus")
    assert bad.status == 400
    assert bad.error_code() == "invalid_request"

    missing = client.get("/releases/missing")
    assert missing.status == 404
    assert missing.error_code() == "not_found"
