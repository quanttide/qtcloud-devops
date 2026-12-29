"""LLM（ROADMAP / TODO）导出与导入契约测试：鉴权、503 / 502 与成功语义。"""

from __future__ import annotations

from support import (
    REPO,
    SCOPE,
    ApiClient,
    create_repo,
    create_scope,
    create_version,
    plan_path,
)

ROADMAP_PATH = f"/repos/{REPO}/scopes/{SCOPE}/roadmap"
TODO_PATH = f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.14.0/todo"


def _seed_plans(client: ApiClient) -> None:
    create_repo(client)
    create_scope(client)
    create_version(client, "v0.14.0")
    create_version(client, "v0.14.0-rc.1")
    assert client.post(plan_path("v0.14.0"), {"items": [{"title": "正式项", "done": True}]}).status == 201
    assert (
        client.post(plan_path("v0.14.0-rc.1"), {"items": [{"title": "预发布项", "done": True}]}).status
        == 201
    )


def test_llm_routes_require_token(auth_provider) -> None:
    client = auth_provider.client
    for method, path, body in [
        ("GET", ROADMAP_PATH, None),
        ("PUT", ROADMAP_PATH, {"markdown": "# ROADMAP"}),
        ("GET", TODO_PATH, None),
        ("PUT", TODO_PATH, {"markdown": "# TODO"}),
    ]:
        resp = client.request(method, path, body)
        assert resp.status == 401, f"{method} {path} -> {resp.status}"
        assert resp.error_code() == "unauthorized"


def test_llm_unavailable_returns_503(provider) -> None:
    client = provider.client
    _seed_plans(client)
    for method, path, body in [
        ("GET", ROADMAP_PATH, None),
        ("GET", TODO_PATH, None),
        ("PUT", ROADMAP_PATH, {"markdown": "# ROADMAP"}),
        ("PUT", TODO_PATH, {"markdown": "# TODO"}),
    ]:
        resp = client.request(method, path, body)
        assert resp.status == 503, f"{method} {path} -> {resp.status}: {resp.text}"
        assert resp.error_code() == "llm_unavailable"


def test_llm_export_import_and_error(llm_provider) -> None:
    client = ApiClient(llm_provider.base_url, token="good-token")
    _seed_plans(client)

    resp = client.get(ROADMAP_PATH)
    assert resp.status == 200, resp.text
    assert "# ROADMAP" in resp.text

    resp = client.get(TODO_PATH)
    assert resp.status == 200, resp.text
    assert "# TODO" in resp.text

    resp = client.put(ROADMAP_PATH, {"markdown": "# ROADMAP\n\n## [v0.14.0]"})
    assert resp.status == 200, resp.text
    plans = resp.json()
    assert any(
        p["version"] == "v0.14.0" and p["items"][0]["title"] == "导入条目" for p in plans
    )

    resp = client.put(TODO_PATH, {"markdown": "# TODO\n\n## [v0.14.0-rc.1]"})
    assert resp.status == 200, resp.text
    plans = resp.json()
    assert any(
        p["version"] == "v0.14.0-rc.1" and p["items"][0]["title"] == "导入待办" for p in plans
    )

    # LLM 上游失败 → 502 llm_error。
    resp = client.put(ROADMAP_PATH, {"markdown": "trigger_llm_error"})
    assert resp.status == 502 and resp.error_code() == "llm_error"

    # TODO 基准必须是正式版本。
    bad = client.get(f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.14.0-rc.1/todo")
    assert bad.status == 400 and bad.error_code() == "invalid_request"
