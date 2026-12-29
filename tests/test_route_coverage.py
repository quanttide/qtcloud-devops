"""路由全量覆盖契约测试：以 GET /routes 为清单，对每条路由做最小请求断言。

- 成功路径：覆盖全部 63 条路由（含 README / 注册表 / 规划 / 账本证据 / 发布 / LLM 导出入 / 云视图）。
- 错误路径：`400`（非法参数 / LLM 范围错误）、`404`（不存在资源）、`409`（冲突 / 就绪校验）、
  `502`（LLM 上游错误）；`401` 写鉴权由 auth_provider 对全部写路由逐条断言。
- 未覆盖路由数为 0：测试末尾把已调用路由集合与 `GET /routes` 目录做双向差集，缺一即失败。
"""

from __future__ import annotations

from support import (
    REPO,
    SCOPE,
    ApiClient,
    plan_path,
    plans_path,
    revision_path,
    revisions_path,
    scope_path,
    version_path,
    versions_path,
)

SCOPE_T = "/repos/{repo}/scopes/{scope}"
VER_T = SCOPE_T + "/versions/{version}"
PLAN_T = VER_T + "/plan"


def test_all_routes_have_minimal_probe(llm_provider) -> None:
    provider = llm_provider
    (provider.storage_dir / "contract.yaml").write_text(
        "scopes:\n  cli:\n    dir: src/cli\n    language: rust\n    ci_workflow: release-cli\n",
        encoding="utf-8",
    )
    client = ApiClient(provider.base_url, token="good-token")
    covered: set[tuple[str, str]] = set()

    def probe(method: str, template: str, path: str, body=None, expect=(200,)):
        resp = client.request(method, path, body)
        assert resp.status in expect, f"{method} {template} ({path}) -> {resp.status}: {resp.text}"
        covered.add((method, template))
        return resp

    # 基础与契约
    probe("GET", "/healthz", "/healthz")
    probe("GET", "/routes", "/routes")
    probe("GET", "/contract", "/contract")

    # 注册表：仓库
    probe("POST", "/repos", "/repos", {"name": REPO, "default_scope": "root"}, expect=(201,))
    probe("GET", "/repos", "/repos")
    probe("GET", "/repos/{repo}", f"/repos/{REPO}")
    probe("POST", "/repos", "/repos", {"name": "tmp-repo"}, expect=(201,))
    probe("PATCH", "/repos/{repo}", "/repos/tmp-repo", {"name": "tmp-repo2"})
    probe("DELETE", "/repos/{repo}", "/repos/tmp-repo2", expect=(204,))
    assert client.get("/repos/missing").status == 404
    assert client.post("/repos", {"name": REPO}).status == 409

    # 注册表：scope
    probe(
        "POST",
        "/repos/{repo}/scopes",
        f"/repos/{REPO}/scopes",
        {
            "name": SCOPE,
            "dir": "src/cli",
            "language": "rust",
            "ci_workflow": "release-cli",
            "package": "qtcloud-devops-cli",
        },
        expect=(201,),
    )
    probe("POST", "/repos/{repo}/scopes", f"/repos/{REPO}/scopes", {"name": "lib"}, expect=(201,))
    probe("GET", "/repos/{repo}/scopes", f"/repos/{REPO}/scopes")
    probe("GET", SCOPE_T, scope_path())
    probe("PATCH", SCOPE_T, scope_path(), {"ci_workflow": "release-cli"})
    assert client.patch(scope_path(), {"name": "bad name"}).status == 400

    probe("POST", "/repos", "/repos", {"name": "scope-tmp"}, expect=(201,))
    probe("POST", "/repos/{repo}/scopes", "/repos/scope-tmp/scopes", {"name": "s"}, expect=(201,))
    probe("DELETE", SCOPE_T, "/repos/scope-tmp/scopes/s", expect=(204,))

    # 注册表：版本
    for version in ("v0.14.0", "v0.14.0-rc.1", "v0.15.0", "v9.9.9"):
        probe("POST", SCOPE_T + "/versions", versions_path(), {"version": version}, expect=(201,))
    probe("GET", SCOPE_T + "/versions", versions_path())
    probe("GET", VER_T, version_path("v0.14.0"))
    probe("DELETE", VER_T, version_path("v9.9.9"), expect=(204,))

    # 规划：v0.14.0 保持四件套 ready；v0.14.0-rc.1 供 TODO 使用；v0.15.0 做条目 CRUD
    probe(
        "POST",
        PLAN_T,
        plan_path("v0.14.0"),
        {"items": [{"title": "完成项", "category": "added", "done": True}]},
        expect=(201,),
    )
    probe(
        "POST",
        PLAN_T,
        plan_path("v0.14.0-rc.1"),
        {"items": [{"title": "预发布项", "done": True}]},
        expect=(201,),
    )
    plan_resp = probe(
        "POST",
        PLAN_T,
        plan_path("v0.15.0"),
        {"items": [{"title": "i1", "done": True}, {"title": "i2", "done": False}]},
        expect=(201,),
    )
    item_ids = [it["id"] for it in plan_resp.json()["items"]]
    probe("GET", SCOPE_T + "/plans", plans_path())
    probe("GET", PLAN_T, plan_path("v0.14.0"))
    add_resp = probe(
        "POST", PLAN_T + "/items", plan_path("v0.15.0") + "/items", {"title": "i3"}, expect=(201,)
    )
    new_item_id = add_resp.json()["items"][-1]["id"]
    probe(
        "PATCH",
        PLAN_T + "/items/{item_id}",
        plan_path("v0.15.0") + "/items/" + new_item_id,
        {"title": "i3改", "done": False},
    )
    probe(
        "DELETE",
        PLAN_T + "/items/{item_id}",
        plan_path("v0.15.0") + "/items/" + item_ids[1],
        expect=(200,),
    )
    probe("POST", PLAN_T + "/clean", plan_path("v0.15.0") + "/clean", None)
    probe("DELETE", PLAN_T, plan_path("v0.15.0"), None, expect=(204,))

    # 账本四件套（v0.14.0 供 ledger readiness 与发布）
    probe("PUT", VER_T + "/revision", revision_path("v0.14.0"), {"notes": "seed"}, expect=(201,))
    probe("GET", VER_T + "/revision", revision_path("v0.14.0"))
    probe("GET", SCOPE_T + "/revisions", revisions_path())
    probe("PUT", VER_T + "/revision", revision_path("v0.15.0"), {"notes": "tmp"}, expect=(201,))
    probe("DELETE", VER_T + "/revision", revision_path("v0.15.0"), None, expect=(204,))

    probe(
        "PUT",
        VER_T + "/artifact",
        f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.14.0/artifact",
        {"artifacts": [{"name": "app", "digest": "sha256:seed"}]},
        expect=(201,),
    )
    probe("GET", SCOPE_T + "/artifacts", f"/repos/{REPO}/scopes/{SCOPE}/artifacts")
    probe(
        "GET",
        VER_T + "/artifact",
        f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.14.0/artifact",
    )
    probe(
        "PUT",
        VER_T + "/artifact",
        f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.15.0/artifact",
        {"artifacts": [{"name": "tmp", "digest": "sha256:tmp"}]},
        expect=(201,),
    )
    probe(
        "DELETE",
        VER_T + "/artifact",
        f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.15.0/artifact",
        None,
        expect=(204,),
    )

    probe(
        "PUT",
        VER_T + "/use-case",
        f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.14.0/use-case",
        {"cases": [{"key": "core.flow", "title": "核心流程", "status": "passed"}]},
        expect=(201,),
    )
    probe("GET", SCOPE_T + "/use-cases", f"/repos/{REPO}/scopes/{SCOPE}/use-cases")
    probe("GET", SCOPE_T + "/use-cases/catalog", f"/repos/{REPO}/scopes/{SCOPE}/use-cases/catalog")
    probe(
        "GET",
        VER_T + "/use-case",
        f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.14.0/use-case",
    )
    probe(
        "PUT",
        VER_T + "/use-case",
        f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.15.0/use-case",
        {"cases": [{"key": "tmp.key", "title": "临时", "status": "planned"}]},
        expect=(201,),
    )
    probe(
        "DELETE",
        VER_T + "/use-case",
        f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.15.0/use-case",
        None,
        expect=(204,),
    )

    # 部署与依赖（v0.15.0 做登记与删除）
    tmp_base = f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.15.0"
    probe(
        "PUT",
        VER_T + "/deployment",
        tmp_base + "/deployment",
        {"targets": [{"name": "prod", "status": "pending"}]},
        expect=(201,),
    )
    probe("GET", SCOPE_T + "/deployments", f"/repos/{REPO}/scopes/{SCOPE}/deployments")
    probe("GET", VER_T + "/deployment", tmp_base + "/deployment")
    probe("DELETE", VER_T + "/deployment", tmp_base + "/deployment", None, expect=(204,))

    probe(
        "PUT",
        VER_T + "/dependencies",
        tmp_base + "/dependencies",
        {"deps": [{"repo": REPO, "scope": "lib", "type": "code"}]},
        expect=(201,),
    )
    probe("GET", SCOPE_T + "/dependencies", f"/repos/{REPO}/scopes/{SCOPE}/dependencies")
    probe("GET", VER_T + "/dependencies", tmp_base + "/dependencies")
    probe("GET", SCOPE_T + "/dependents", f"/repos/{REPO}/scopes/lib/dependents")
    probe("DELETE", VER_T + "/dependencies", tmp_base + "/dependencies", None, expect=(204,))

    # 发布记录、审计、账本
    rel = probe(
        "POST",
        "/releases",
        "/releases",
        {"repo": REPO, "scope": SCOPE, "version": "v0.14.0"},
        expect=(201,),
    ).json()
    rid = rel["id"]
    probe("GET", "/releases", "/releases")
    probe("GET", "/releases/{id}", f"/releases/{rid}")
    probe("GET", VER_T + "/ledger", f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.14.0/ledger")
    probe(
        "POST",
        "/audits",
        "/audits",
        {
            "repo": REPO,
            "scope": SCOPE,
            "version": "v0.14.0",
            "kind": "test",
            "items": [{"name": "coverage", "passed": True}],
        },
        expect=(201,),
    )
    probe("GET", "/audits", "/audits?repo=qtcloud-devops&scope=cli")
    probe("GET", "/release-audits", f"/release-audits?repo={REPO}&scope={SCOPE}")
    probe("POST", "/releases/{id}/publish", f"/releases/{rid}/publish")
    probe("POST", "/releases/{id}/yank", f"/releases/{rid}/yank")

    # 409：无账本记录的 release 不能 publish
    rel2 = client.post("/releases", {"repo": REPO, "scope": SCOPE, "version": "v0.15.0"})
    assert rel2.status == 201
    bust = client.post(f"/releases/{rel2.json()['id']}/publish")
    assert bust.status == 409 and bust.error_code() == "conflict"

    # 漂移与云视图
    probe("GET", "/repos/{repo}/scopes/drift", f"/repos/{REPO}/scopes/drift")
    probe("GET", "/scopes", "/scopes")
    probe("GET", "/deployments", "/deployments")

    # LLM 导出 / 导入（auth + 假 DeepSeek）：成功、502、400
    probe("GET", SCOPE_T + "/roadmap", f"/repos/{REPO}/scopes/{SCOPE}/roadmap")
    probe("GET", VER_T + "/todo", f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.14.0/todo")
    probe(
        "PUT",
        SCOPE_T + "/roadmap",
        f"/repos/{REPO}/scopes/{SCOPE}/roadmap",
        {"markdown": "# ROADMAP\n\n## [v0.14.0]\n\n### Added\n- [ ] 条目"},
        expect=(200,),
    )
    probe(
        "PUT",
        VER_T + "/todo",
        f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.14.0/todo",
        {"markdown": "# TODO\n\n## [v0.14.0-rc.1]\n\n### Fixed\n- [ ] 待办"},
        expect=(200,),
    )
    llm_err = client.put(f"/repos/{REPO}/scopes/{SCOPE}/roadmap", {"markdown": "trigger_llm_error"})
    assert llm_err.status == 502 and llm_err.error_code() == "llm_error"
    bad_scope = client.get(f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.14.0-rc.1/todo")
    assert bad_scope.status == 400 and bad_scope.error_code() == "invalid_request"

    catalog = {(r["method"], r["path"]) for r in client.get("/routes").json()}
    assert len(catalog) == 63
    missing = sorted(catalog - covered)
    extra = sorted(covered - catalog)
    assert not missing, f"未覆盖路由: {missing}"
    assert not extra, f"覆盖了目录之外的路由（模板可能写错）: {extra}"


def test_all_write_routes_require_token(auth_provider) -> None:
    client = auth_provider.client
    routes = client.get("/routes").json()
    write_routes = [(r["method"], r["path"]) for r in routes if r["method"] != "GET"]
    assert write_routes
    for method, template in write_routes:
        path = (
            template.replace("{repo}", REPO)
            .replace("{scope}", SCOPE)
            .replace("{version}", "v0.14.0")
            .replace("{item_id}", "item")
            .replace("{id}", "release-id")
        )
        resp = client.request(method, path, None)
        assert resp.status == 401, f"{method} {template} -> {resp.status}: {resp.text}"
        assert resp.error_code() == "unauthorized"
