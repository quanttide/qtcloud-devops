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
