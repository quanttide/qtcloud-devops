"""provider HTTP API 契约测试的公共支持：最小 HTTP 客户端与注册表登记辅助。"""

from __future__ import annotations

import json
import urllib.error
import urllib.request
from typing import Any

REPO = "qtcloud-devops"
SCOPE = "cli"


class Response:
    """一次 HTTP 响应：状态码 + 原始响应体。"""

    def __init__(self, status: int, body: bytes) -> None:
        self.status = status
        self.body = body

    @property
    def text(self) -> str:
        return self.body.decode("utf-8")

    def json(self) -> Any:
        return json.loads(self.text)

    def error_code(self) -> str:
        return self.json()["error"]["code"]


class ApiClient:
    """provider HTTP API 的最小客户端（只用标准库，不引入第三方依赖）。"""

    def __init__(self, base_url: str, token: str | None = None) -> None:
        self.base_url = base_url.rstrip("/")
        self.token = token

    def request(self, method: str, path: str, body: Any = None, *, raw: str | None = None) -> Response:
        data = None
        if raw is not None:
            data = raw.encode("utf-8")
        elif body is not None:
            data = json.dumps(body).encode("utf-8")
        req = urllib.request.Request(self.base_url + path, data=data, method=method)
        if data is not None:
            req.add_header("Content-Type", "application/json")
        if self.token:
            req.add_header("Authorization", "Bearer " + self.token)
        try:
            with urllib.request.urlopen(req, timeout=5) as resp:
                return Response(resp.status, resp.read())
        except urllib.error.HTTPError as err:
            return Response(err.code, err.read())

    def get(self, path: str) -> Response:
        return self.request("GET", path)

    def post(self, path: str, body: Any = None) -> Response:
        return self.request("POST", path, body)

    def put(self, path: str, body: Any = None) -> Response:
        return self.request("PUT", path, body)

    def patch(self, path: str, body: Any = None) -> Response:
        return self.request("PATCH", path, body)

    def delete(self, path: str) -> Response:
        return self.request("DELETE", path)


def scope_path(scope: str = SCOPE, repo: str = REPO) -> str:
    return f"/repos/{repo}/scopes/{scope}"


def versions_path(scope: str = SCOPE, repo: str = REPO) -> str:
    return f"{scope_path(scope, repo)}/versions"


def version_path(version: str, scope: str = SCOPE, repo: str = REPO) -> str:
    return f"{versions_path(scope, repo)}/{version}"


def plans_path(scope: str = SCOPE, repo: str = REPO) -> str:
    return f"{scope_path(scope, repo)}/plans"


def plan_path(version: str, scope: str = SCOPE, repo: str = REPO) -> str:
    return f"{version_path(version, scope, repo)}/plan"


def revisions_path(scope: str = SCOPE, repo: str = REPO) -> str:
    return f"{scope_path(scope, repo)}/revisions"


def revision_path(version: str, scope: str = SCOPE, repo: str = REPO) -> str:
    return f"{version_path(version, scope, repo)}/revision"


def create_repo(client: ApiClient, name: str = REPO, **fields: Any) -> dict:
    resp = client.post("/repos", {"name": name, **fields})
    assert resp.status == 201, resp.text
    return resp.json()


def create_scope(client: ApiClient, name: str = SCOPE, repo: str = REPO, **fields: Any) -> dict:
    resp = client.post(f"/repos/{repo}/scopes", {"name": name, **fields})
    assert resp.status == 201, resp.text
    return resp.json()


def create_version(
    client: ApiClient, version: str, scope: str = SCOPE, repo: str = REPO, **fields: Any
) -> dict:
    resp = client.post(f"/repos/{repo}/scopes/{scope}/versions", {"version": version, **fields})
    assert resp.status == 201, resp.text
    return resp.json()


def seed_scope_version(
    client: ApiClient, version: str, scope: str = SCOPE, repo: str = REPO
) -> None:
    """登记 scope 与版本（已存在按成功处理）。"""
    resp = client.post(f"/repos/{repo}/scopes", {"name": scope})
    assert resp.status in (201, 409), resp.text
    resp = client.post(f"/repos/{repo}/scopes/{scope}/versions", {"version": version})
    assert resp.status in (201, 409), resp.text


def seed_ledger(
    client: ApiClient, version: str, scope: str = SCOPE, repo: str = REPO
) -> None:
    """为版本补齐账本四件套（plan 完成 + revision / artifact / use-case 已登记）。"""
    seed_scope_version(client, version, scope, repo)
    base = f"/repos/{repo}/scopes/{scope}/versions/{version}"
    resp = client.post(base + "/plan", {"items": [{"title": "seed", "done": True}]})
    assert resp.status == 201, resp.text
    resp = client.put(base + "/revision", {"notes": "seed"})
    assert resp.status == 201, resp.text
    resp = client.put(base + "/artifact", {"artifacts": [{"name": "seed", "digest": "sha256:seed"}]})
    assert resp.status == 201, resp.text
    resp = client.put(
        base + "/use-case",
        {"cases": [{"key": "seed", "title": "seed", "status": "passed"}]},
    )
    assert resp.status == 201, resp.text
