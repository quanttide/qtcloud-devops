"""健康检查与路由约定：/healthz、路径直挂不带 /api 前缀。"""

from __future__ import annotations


def test_healthz_returns_ok(provider) -> None:
    resp = provider.client.get("/healthz")
    assert resp.status == 200
    body = resp.json()
    assert body["status"] == "ok"
    assert body["version"]


def test_unknown_route_returns_404(provider) -> None:
    assert provider.client.get("/no-such-route").status == 404


def test_routes_have_no_api_prefix(provider) -> None:
    for path in [
        "/api/repos",
        "/api/releases",
        "/api/contract",
        "/api/repos/qtcloud-devops/scopes/cli/plans",
    ]:
        resp = provider.client.get(path)
        assert resp.status == 404, f"GET {path} 不应存在（API 路径禁止 /api 前缀）"
