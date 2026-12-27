"""契约（contract）下发 API 契约测试：GET /contract。"""

from __future__ import annotations

CONTRACT_YAML = """\
stages:
  test:
    threshold: 80
scopes:
  cli:
    dir: src/cli
    language: rust
  provider:
    dir: src/provider
    language: go
"""


def test_contract_missing_returns_404(provider) -> None:
    resp = provider.client.get("/contract")
    assert resp.status == 404
    assert resp.error_code() == "not_found"


def test_contract_served_from_storage(provider) -> None:
    (provider.storage_dir / "contract.yaml").write_text(CONTRACT_YAML, encoding="utf-8")
    resp = provider.client.get("/contract")
    assert resp.status == 200
    body = resp.json()
    assert body["stages"]["test"]["threshold"] == 80
    assert body["scopes"] == [
        {"name": "cli", "dir": "src/cli", "language": "rust"},
        {"name": "provider", "dir": "src/provider", "language": "go"},
    ]


def test_contract_without_scopes_returns_empty_list(provider) -> None:
    (provider.storage_dir / "contract.yaml").write_text(
        "stages:\n  test:\n    threshold: 80\n", encoding="utf-8"
    )
    resp = provider.client.get("/contract")
    assert resp.status == 200
    assert resp.json()["scopes"] == []


def test_contract_reloaded_each_request(provider) -> None:
    path = provider.storage_dir / "contract.yaml"
    path.write_text("stages:\n  test:\n    threshold: 80\n", encoding="utf-8")
    assert provider.client.get("/contract").json()["stages"]["test"]["threshold"] == 80

    path.write_text("stages:\n  test:\n    threshold: 90\n", encoding="utf-8")
    assert provider.client.get("/contract").json()["stages"]["test"]["threshold"] == 90


def test_contract_invalid_yaml_returns_502(provider) -> None:
    (provider.storage_dir / "contract.yaml").write_text(
        "scopes:\n  - not-a-mapping\n", encoding="utf-8"
    )
    resp = provider.client.get("/contract")
    assert resp.status == 502
    assert resp.error_code() == "contract_unavailable"


def test_contract_release_fields(provider) -> None:
    contract = """\
stages:
  release:
    changelog: CHANGELOG.md
    trigger:
      status: staged
sources:
  version:
    type: cargo
  release:
    type: release
scopes:
  cli:
    dir: src/cli
    release:
      trigger:
        status: published
"""
    (provider.storage_dir / "contract.yaml").write_text(contract, encoding="utf-8")
    resp = provider.client.get("/contract")
    assert resp.status == 200
    body = resp.json()
    assert body["sources"]["release"]["type"] == "release"
    assert body["stages"]["release"]["trigger"]["status"] == "staged"
    assert body["scopes"][0]["release"]["trigger"]["status"] == "published"
    assert "warnings" not in body


def test_contract_unknown_keys_warnings(provider) -> None:
    contract = """\
stages:
  test:
    threshhold: 80
sources:
  release:
    type: release
    extra: x
scopes:
  cli:
    dir: src/cli
    release:
      trigger:
        stauts: staged
"""
    (provider.storage_dir / "contract.yaml").write_text(contract, encoding="utf-8")
    resp = provider.client.get("/contract")
    assert resp.status == 200
    body = resp.json()
    assert body["warnings"] == [
        "stages.test.threshhold",
        "sources.release.extra",
        "scopes.cli.release.trigger.stauts",
    ]


def test_contract_invalid_enum_returns_502(provider) -> None:
    path = provider.storage_dir / "contract.yaml"
    invalid = [
        "sources:\n  release:\n    type: git\n",
        "stages:\n  release:\n    trigger:\n      status: draft\n",
        "scopes:\n  cli:\n    release:\n      trigger:\n        status: draft\n",
    ]
    for yaml in invalid:
        path.write_text(yaml, encoding="utf-8")
        resp = provider.client.get("/contract")
        assert resp.status == 502, yaml
        assert resp.error_code() == "contract_unavailable"
