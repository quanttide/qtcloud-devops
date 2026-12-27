"""beta.3 云视图与审计契约测试：ledger / drift / audits / release-audits / scopes / deployments。"""

from __future__ import annotations

from support import REPO, SCOPE, create_repo, create_scope, create_version, seed_ledger

CONTRACT = """scopes:
  cli:
    dir: src/cli
    language: rust
    ci_workflow: release-cli
  provider:
    dir: src/provider
    language: go
    ci_workflow: deploy-provider
"""


def test_ledger_aggregates_and_readiness(provider) -> None:
    client = provider.client
    create_repo(client)
    create_scope(client)
    create_version(client, "v0.14.0")
    base = f"/repos/{REPO}/scopes/{SCOPE}/versions/v0.14.0"

    resp = client.get(base + "/ledger")
    assert resp.status == 200
    body = resp.json()
    assert body["plan"] is None and body["revision"] is None and body["artifact"] is None
    assert body["use_case"] is None and body["release"] is None
    assert body["readiness"] == {
        "ready": False,
        "missing": ["plan", "revision", "artifact", "use_case"],
    }

    seed_ledger(client, "v0.14.0")
    rel = client.post("/releases", {"version": "cli/v0.14.0"}).json()
    resp = client.get(base + "/ledger")
    body = resp.json()
    assert body["readiness"] == {"ready": True, "missing": []}
    assert body["plan"]["progress"] == {"done": 1, "total": 1}
    assert body["revision"]["notes"] == "seed"
    assert body["artifact"]["artifacts"][0]["name"] == "seed"
    assert body["use_case"]["summary"]["passed"] == 1
    assert body["release"]["id"] == rel["id"]

    missing = client.get(f"/repos/{REPO}/scopes/{SCOPE}/versions/v9.9.9/ledger")
    assert missing.status == 404


def test_scope_drift(provider) -> None:
    client = provider.client
    (provider.storage_dir / "contract.yaml").write_text(CONTRACT, encoding="utf-8")
    create_repo(client)
    create_scope(client, "cli", dir="src/cli", language="rust", ci_workflow="other")

    resp = client.get(f"/repos/{REPO}/scopes/drift")
    assert resp.status == 200
    report = resp.json()
    assert report["repo"] == REPO
    assert report["in_sync"] is False
    assert report["missing"] == ["provider"]
    assert report["mismatched"] == [
        {"scope": "cli", "field": "ci_workflow", "contract": "release-cli", "registry": "other"}
    ]

    # drift 是保留 scope 名。
    bad = client.post(f"/repos/{REPO}/scopes", {"name": "drift"})
    assert bad.status == 400
    assert bad.error_code() == "invalid_request"


def test_scope_drift_missing_contract(provider) -> None:
    client = provider.client
    create_repo(client)
    resp = client.get(f"/repos/{REPO}/scopes/drift")
    assert resp.status == 502
    assert resp.error_code() == "contract_unavailable"
    assert client.get("/repos/missing/scopes/drift").status == 404


def test_audits_report_and_list(provider) -> None:
    client = provider.client
    create_repo(client)
    create_scope(client)
    create_version(client, "v0.14.0")

    resp = client.post(
        "/audits",
        {
            "scope": SCOPE,
            "version": "v0.14.0",
            "kind": "test",
            "items": [{"name": "coverage", "passed": True}],
        },
    )
    assert resp.status == 201
    rep = resp.json()
    assert rep["passed"] is True
    assert rep["kind"] == "test"
    assert rep["repo"] == REPO
    assert rep["items"] == [{"name": "coverage", "passed": True}]

    resp = client.post(
        "/audits",
        {
            "scope": SCOPE,
            "version": "v0.14.0",
            "kind": "build",
            "items": [{"name": "deps", "passed": False}],
        },
    )
    assert resp.status == 201
    assert resp.json()["passed"] is False

    agg = client.get(f"/audits?scope={SCOPE}&version=v0.14.0").json()
    assert agg["total"] == 2 and agg["passed"] == 1 and agg["failed"] == 1
    assert [r["kind"] for r in agg["reports"]] == ["build", "test"]

    only_build = client.get("/audits?kind=build").json()
    assert only_build["total"] == 1 and only_build["reports"][0]["kind"] == "build"

    for body in [
        {"kind": "test"},
        {"scope": SCOPE, "kind": "code"},
        {"scope": SCOPE, "kind": "test", "items": [{"name": "a", "passed": True}, {"name": "a", "passed": True}]},
    ]:
        bad = client.post("/audits", body)
        assert bad.status == 400, f"body={body!r}"
        assert bad.error_code() == "invalid_request"

    assert client.post("/audits", {"scope": SCOPE, "version": "v9.9.9", "kind": "test"}).status == 404
    assert client.get("/audits?kind=bogus").status == 400


def test_release_audits_compliance(provider) -> None:
    client = provider.client
    create_repo(client)
    create_scope(client)
    create_version(client, "v0.14.0")
    rel = client.post("/releases", {"version": "cli/v0.14.0"}).json()
    seed_ledger(client, "v0.14.0")

    audits = client.get(f"/release-audits?repo={REPO}&scope={SCOPE}").json()
    assert len(audits) == 1
    first = audits[0]
    assert first["version"] == "cli/v0.14.0"
    assert first["prerelease"] is False
    assert first["release_status"] == "staged"
    assert first["passed"] is False
    failed = {c["name"] for c in first["checks"] if not c["passed"]}
    assert failed == {"audit_test", "audit_build", "release_status"}

    client.post("/audits", {"scope": SCOPE, "version": "v0.14.0", "kind": "test", "passed": True})
    client.post("/audits", {"scope": SCOPE, "version": "v0.14.0", "kind": "build", "passed": True})
    assert client.post(f"/releases/{rel['id']}/publish").status == 200

    audits = client.get(f"/release-audits?repo={REPO}&scope={SCOPE}").json()
    assert audits[0]["passed"] is True
    assert audits[0]["release_status"] == "published"
    assert all(c["passed"] for c in audits[0]["checks"])
    assert client.get("/release-audits?repo=missing").json() == []


def test_scopes_and_deployments_views(provider) -> None:
    client = provider.client
    create_repo(client)
    create_scope(client, dir="src/cli", language="rust", ci_workflow="release-cli")
    create_version(client, "v0.14.0")
    create_version(client, "v0.13.0", lifecycle="released")
    client.post("/releases", {"version": "cli/v0.15.0"})

    scopes = client.get(f"/scopes?repo={REPO}").json()
    assert len(scopes) == 1
    item = scopes[0]
    assert item["repo"] == REPO and item["name"] == SCOPE
    assert item["dir"] == "src/cli" and item["language"] == "rust"
    assert item["ci_workflow"] == "release-cli"
    assert item["versions"] == {"total": 2, "planned": 1, "released": 1, "yanked": 0}
    assert item["latest_version"] == "v0.14.0"
    assert item["latest_release"]["version"] == "cli/v0.15.0"
    assert item["latest_release"]["status"] == "staged"
    assert client.get("/scopes?repo=missing").json() == []

    # 发布 v0.14.0 作为部署漂移的参照版本。
    seed_ledger(client, "v0.14.0")
    rel = client.post("/releases", {"version": "cli/v0.14.0"}).json()
    assert client.post(f"/releases/{rel['id']}/publish").status == 200

    base = f"/repos/{REPO}/scopes/{SCOPE}/versions/"
    assert client.put(
        base + "v0.14.0/deployment",
        {"targets": [{"name": "prod", "status": "deployed"}], "updated_by": "ci"},
    ).status == 201
    assert client.put(
        base + "v0.13.0/deployment",
        {
            "targets": [
                {"name": "prod", "status": "deployed"},
                {"name": "staging", "status": "pending"},
            ],
            "updated_by": "ci",
        },
    ).status == 201

    views = client.get(f"/deployments?repo={REPO}&scope={SCOPE}").json()
    assert [v["version"] for v in views] == ["v0.13.0", "v0.14.0"]
    old, cur = views
    assert old["ready"] is False
    assert old["drift"] == {"drifted": True, "expected_version": "v0.14.0"}
    assert cur["ready"] is True
    assert cur["drift"] == {"drifted": False}
    assert client.get("/deployments?scope=missing").json() == []
