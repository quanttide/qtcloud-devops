"""版本规划（plan）API 契约测试：与 docs/api-references/provider/plan.md 对齐。"""

from __future__ import annotations

from support import (
    REPO,
    SCOPE,
    create_repo,
    create_scope,
    create_version,
    plan_path,
    plans_path,
    versions_path,
)


def test_plan_requires_registered_version(provider) -> None:
    client = provider.client
    create_repo(client)
    create_scope(client)
    create_version(client, "v0.14.0")
    cases = [
        ("GET", "/repos/missing/scopes/cli/plans", None),
        ("GET", plan_path("v0.14.0", repo="missing"), None),
        ("POST", plan_path("v0.14.0", repo="missing"), {}),
        ("GET", plan_path("v0.14.0", scope="missing"), None),
        ("POST", plan_path("v9.9.9"), {}),
        ("GET", plan_path("v9.9.9"), None),
        ("DELETE", plan_path("v9.9.9"), None),
        ("POST", plan_path("v9.9.9") + "/items", {"title": "x"}),
        ("POST", plan_path("v9.9.9") + "/clean", None),
    ]
    for method, path, body in cases:
        resp = client.request(method, path, body)
        assert resp.status == 404, f"{method} {path} -> {resp.status}"
        assert resp.error_code() == "not_found"

    # plan 不创建版本：版本列表仍只有已登记的那一个
    versions = client.get(versions_path()).json()
    assert [v["version"] for v in versions] == ["v0.14.0"]


def test_create_plan_with_items_and_progress(registered) -> None:
    client = registered.client
    resp = client.post(
        plan_path("v0.14.0"),
        {
            "items": [
                {"title": " contract 消费对齐云端 ", "category": "changed"},
                {"title": "code status --json", "category": "added", "done": True},
            ]
        },
    )
    assert resp.status == 201
    plan = resp.json()
    assert plan["id"]
    assert plan["repo"] == REPO
    assert plan["scope"] == SCOPE
    assert plan["version"] == "v0.14.0"
    assert plan["prerelease"] is False
    assert plan["progress"] == {"done": 1, "total": 2}
    assert plan["created_at"] and plan["updated_at"]

    first, second = plan["items"]
    assert first["id"] and second["id"] and first["id"] != second["id"]
    assert first["title"] == "contract 消费对齐云端"
    assert first["category"] == "changed"
    assert first["done"] is False
    assert second["title"] == "code status --json"
    assert second["category"] == "added"
    assert second["done"] is True
    assert first["created_at"] and first["updated_at"]
    assert second["created_at"] and second["updated_at"]

    got = client.get(plan_path("v0.14.0"))
    assert got.status == 200
    assert got.json() == plan

    listed = client.get(plans_path())
    assert listed.status == 200
    assert listed.json() == [plan]


def test_create_empty_plan_and_prerelease(registered) -> None:
    resp = registered.client.post(plan_path("v0.14.0-rc.1"), {})
    assert resp.status == 201
    plan = resp.json()
    assert plan["prerelease"] is True
    assert plan["items"] == []
    assert plan["progress"] == {"done": 0, "total": 0}
    assert '"items":[]' in resp.text


def test_create_plan_conflict(registered) -> None:
    client = registered.client
    assert client.post(plan_path("v0.14.0"), {}).status == 201
    resp = client.post(plan_path("v0.14.0"), {})
    assert resp.status == 409
    assert resp.error_code() == "conflict"


def test_create_plan_validation(registered) -> None:
    client = registered.client
    path = plan_path("v0.14.0")

    resp = client.request("POST", path, raw="not-json")
    assert resp.status == 400
    assert resp.error_code() == "invalid_request"

    bad_bodies = [
        {"items": [{"title": ""}]},
        {"items": [{"title": "   "}]},
        {"items": [{"title": "x", "category": "bogus"}]},
        {"items": [{"title": "x", "category": "Added"}]},
        {"items": [{"title": "x", "id": "server-side"}]},
        {"items": [{"title": "x", "kind": "todo"}]},
        {"progress": {"done": 1, "total": 1}},
        {"repo": "other"},
    ]
    for body in bad_bodies:
        resp = client.post(path, body)
        assert resp.status == 400, f"body={body!r}"
        assert resp.error_code() == "invalid_request"


def test_plan_not_found_for_existing_version(registered) -> None:
    client = registered.client
    path = plan_path("v0.14.0")
    cases = [
        ("GET", path, None),
        ("DELETE", path, None),
        ("POST", path + "/items", {"title": "x"}),
        ("PATCH", path + "/items/any", {"done": True}),
        ("DELETE", path + "/items/any", None),
        ("POST", path + "/clean", None),
    ]
    for method, req_path, body in cases:
        resp = client.request(method, req_path, body)
        assert resp.status == 404, f"{method} {req_path} -> {resp.status}"
        assert resp.error_code() == "not_found"


def test_add_item_and_progress(registered) -> None:
    client = registered.client
    path = plan_path("v0.14.0")
    assert client.post(path, {}).status == 201

    resp = client.post(path + "/items", {"title": "  new item  ", "category": "fixed"})
    assert resp.status == 201
    plan = resp.json()
    assert len(plan["items"]) == 1
    item = plan["items"][0]
    assert item["id"] and item["title"] == "new item"
    assert item["category"] == "fixed"
    assert item["done"] is False
    assert plan["progress"] == {"done": 0, "total": 1}

    resp = client.post(path + "/items", {"title": "done item", "done": True})
    assert resp.status == 201
    plan = resp.json()
    assert plan["progress"] == {"done": 1, "total": 2}
    assert plan["items"][1]["done"] is True


def test_add_item_validation(registered) -> None:
    client = registered.client
    assert client.post(plan_path("v0.14.0"), {}).status == 201
    item_path = plan_path("v0.14.0") + "/items"

    resp = client.request("POST", item_path, raw="not-json")
    assert resp.status == 400

    for body in [
        {"title": ""},
        {"title": "   "},
        {"title": "x", "category": "bogus"},
        {"title": "x", "done": True, "id": "client-id"},
    ]:
        resp = client.post(item_path, body)
        assert resp.status == 400, f"body={body!r}"
        assert resp.error_code() == "invalid_request"

    # plan 不存在 -> 404
    resp = client.post(plan_path("v0.14.0-rc.1") + "/items", {"title": "x"})
    assert resp.status == 404
    assert resp.error_code() == "not_found"


def test_agent_marks_item_done(registered) -> None:
    """AI Agent 先读取 plan 拿到 item_id，再 PATCH done=true 更新完成状态。"""
    client = registered.client
    path = plan_path("v0.14.0")
    assert client.post(path, {"items": [{"title": "a"}, {"title": "b"}]}).status == 201

    current = client.get(path).json()
    assert current["progress"] == {"done": 0, "total": 2}
    item_id = current["items"][0]["id"]

    resp = client.patch(f"{path}/items/{item_id}", {"done": True})
    assert resp.status == 200
    plan = resp.json()
    assert plan["progress"] == {"done": 1, "total": 2}
    assert plan["items"][0]["done"] is True

    other_id = plan["items"][1]["id"]
    resp = client.patch(f"{path}/items/{other_id}", {"done": True})
    assert resp.status == 200
    assert resp.json()["progress"] == {"done": 2, "total": 2}


def test_patch_item_fields_and_validation(registered) -> None:
    client = registered.client
    path = plan_path("v0.14.0")
    created = client.post(path, {"items": [{"title": "a", "category": "added"}]}).json()
    item_id = created["items"][0]["id"]
    item_path = f"{path}/items/{item_id}"

    resp = client.patch(item_path, {"title": " renamed ", "category": "security", "done": True})
    assert resp.status == 200
    patched = resp.json()["items"][0]
    assert patched["title"] == "renamed"
    assert patched["category"] == "security"
    assert patched["done"] is True

    # category 传空字符串表示清除分类（空分类在响应中省略）
    resp = client.patch(item_path, {"category": ""})
    assert resp.status == 200
    assert "category" not in resp.json()["items"][0]

    # 空对象：不改动，原样返回（不刷新 updated_at）
    before = resp.json()
    resp = client.patch(item_path, {})
    assert resp.status == 200
    assert resp.json()["updated_at"] == before["updated_at"]

    resp = client.request("PATCH", item_path, raw="not-json")
    assert resp.status == 400
    for body in [{"title": "   "}, {"category": "bogus"}, {"done": True, "id": "x"}]:
        resp = client.patch(item_path, body)
        assert resp.status == 400, f"body={body!r}"
        assert resp.error_code() == "invalid_request"

    resp = client.patch(path + "/items/missing", {"done": True})
    assert resp.status == 404
    assert resp.error_code() == "not_found"


def test_delete_item_and_empty_plan(registered) -> None:
    client = registered.client
    path = plan_path("v0.14.0")
    created = client.post(
        path, {"items": [{"title": "a", "done": True}, {"title": "b"}, {"title": "c", "done": True}]}
    ).json()

    resp = client.delete(f"{path}/items/{created['items'][1]['id']}")
    assert resp.status == 200
    after_delete = resp.json()
    assert [i["title"] for i in after_delete["items"]] == ["a", "c"]
    assert after_delete["progress"] == {"done": 2, "total": 2}

    missing = client.delete(path + "/items/missing")
    assert missing.status == 404
    assert missing.error_code() == "not_found"

    # 删除全部条目后 items 仍为 []，progress 归零
    for item in list(after_delete["items"]):
        resp = client.delete(f"{path}/items/{item['id']}")
        assert resp.status == 200
    assert resp.json()["items"] == []
    assert resp.json()["progress"] == {"done": 0, "total": 0}


def test_clean_completed_items(registered) -> None:
    client = registered.client
    path = plan_path("v0.14.0")
    created = client.post(
        path, {"items": [{"title": "a", "done": True}, {"title": "b"}, {"title": "c", "done": True}]}
    ).json()

    resp = client.post(path + "/clean")
    assert resp.status == 200
    cleaned = resp.json()
    assert [i["title"] for i in cleaned["items"]] == ["b"]
    assert cleaned["progress"] == {"done": 0, "total": 1}
    assert created["id"] == cleaned["id"]

    # 没有已完成条目时原样返回，不刷新 updated_at；plan 本身保留
    resp = client.post(path + "/clean")
    assert resp.status == 200
    assert resp.json()["updated_at"] == cleaned["updated_at"]
    assert client.get(path).status == 200


def test_delete_plan(registered) -> None:
    client = registered.client
    path = plan_path("v0.14.0")
    assert client.post(path, {"items": [{"title": "a"}]}).status == 201

    resp = client.delete(path)
    assert resp.status == 204
    assert resp.body == b""
    assert client.get(path).status == 404
    assert client.get(plans_path()).json() == []

    resp = client.delete(path)
    assert resp.status == 404
    assert resp.error_code() == "not_found"


def test_list_plans_sorted_and_scoped(registered) -> None:
    client = registered.client
    create_version(client, "v0.13.0")
    create_version(client, "v0.15.0-rc.1")
    create_scope(client, name="provider")
    create_version(client, "v0.15.0-rc.1", scope="provider")

    for version, done in [("v0.15.0-rc.1", False), ("v0.13.0", False), ("v0.14.0", True)]:
        resp = client.post(plan_path(version), {"items": [{"title": version, "done": done}]})
        assert resp.status == 201
    assert client.post(plan_path("v0.15.0-rc.1", scope="provider"), {}).status == 201

    listed = client.get(plans_path())
    assert listed.status == 200
    plans = listed.json()
    assert [p["version"] for p in plans] == ["v0.13.0", "v0.14.0", "v0.15.0-rc.1"]
    assert all(p["scope"] == SCOPE for p in plans)
    assert plans[0]["progress"] == {"done": 0, "total": 1}
    assert plans[1]["progress"] == {"done": 1, "total": 1}
    assert plans[2]["prerelease"] is True

    provider_plans = client.get(plans_path(scope="provider"))
    assert provider_plans.status == 200
    assert [p["version"] for p in provider_plans.json()] == ["v0.15.0-rc.1"]


def test_plan_docs_example_flow(registered) -> None:
    """docs/api-references/provider/plan.md §6 示例流程。"""
    client = registered.client

    resp = client.post(
        plan_path("v0.14.0"),
        {
            "items": [
                {"title": "contract 消费对齐云端", "category": "changed"},
                {"title": "code status --json", "category": "added", "done": True},
            ]
        },
    )
    assert resp.status == 201
    plan = resp.json()
    assert plan["progress"] == {"done": 1, "total": 2}

    assert client.get(plan_path("v0.14.0")).json()["progress"] == {"done": 1, "total": 2}

    pending = next(i for i in plan["items"] if not i["done"])
    patched = client.patch(f"{plan_path('v0.14.0')}/items/{pending['id']}", {"done": True})
    assert patched.status == 200
    assert patched.json()["progress"] == {"done": 2, "total": 2}

    cleaned = client.post(plan_path("v0.14.0") + "/clean")
    assert cleaned.status == 200
    assert cleaned.json()["items"] == []
    assert cleaned.json()["progress"] == {"done": 0, "total": 0}

    resp = client.post(
        plan_path("v0.14.0-rc.1"), {"items": [{"title": "rc 回归验证", "category": "fixed"}]}
    )
    assert resp.status == 201
    assert resp.json()["prerelease"] is True

    plans = client.get(plans_path()).json()
    assert [p["version"] for p in plans] == ["v0.14.0", "v0.14.0-rc.1"]
