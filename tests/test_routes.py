"""路由目录（GET /routes）契约测试：provider 路由清单的单一来源。"""

from __future__ import annotations

import re
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent


def test_routes_endpoint_exports_catalog(provider) -> None:
    resp = provider.client.get("/routes")
    assert resp.status == 200
    routes = resp.json()
    assert routes

    names = [r["name"] for r in routes]
    assert len(names) == len(set(names))
    patterns = {(r["method"], r["path"]) for r in routes}
    assert len(patterns) == len(routes)
    for pattern in [
        ("GET", "/routes"),
        ("GET", "/healthz"),
        ("GET", "/contract"),
        ("GET", "/releases"),
    ]:
        assert pattern in patterns

    for r in routes:
        assert r["gateway_path"] == "/qtcloud-devops" + r["path"]

    releases = next(r for r in routes if r["method"] == "GET" and r["path"] == "/releases")
    assert releases["query"] == ["repo", "scope", "status"]
    versions = next(
        r
        for r in routes
        if r["method"] == "GET" and r["path"] == "/repos/{repo}/scopes/{scope}/versions"
    )
    assert versions["query"] == ["lifecycle"]


def test_routes_catalog_matches_terraform_outputs(provider) -> None:
    routes = provider.client.get("/routes").json()
    catalog = sorted(f'{r["method"]} {r["gateway_path"]}' for r in routes)

    raw = (REPO_ROOT / "manifests" / "terraform" / "outputs.tf").read_text(encoding="utf-8")
    listed = sorted(
        m.strip('"')
        for m in re.findall(r'"(?:GET|POST|PUT|PATCH|DELETE) /qtcloud-devops/[^"]+"', raw)
    )
    assert listed == catalog
