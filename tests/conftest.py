"""pytest 夹具：编译 provider，并为每个用例启动一个隔离的 provider 进程。

每个用例使用独立的临时目录作为 file 存储（QDEV_OPS_STORAGE_PATH），用例之间互不共享状态；
provider 二进制整个 session 只编译一次。
"""

from __future__ import annotations

import os
import socket
import subprocess
import time
import urllib.error
import urllib.request
from pathlib import Path

import pytest

from support import ApiClient, create_repo, create_scope, create_version

REPO_ROOT = Path(__file__).resolve().parent.parent
PROVIDER_DIR = REPO_ROOT / "src" / "provider"


class Provider:
    """一个运行中的 provider 进程：HTTP 客户端 + 存储目录。"""

    def __init__(self, client: ApiClient, storage_dir: Path) -> None:
        self.client = client
        self.storage_dir = storage_dir


@pytest.fixture(scope="session")
def provider_binary(tmp_path_factory: pytest.TempPathFactory) -> Path:
    """编译 provider 二进制（整个 session 只编译一次）。"""
    binary = tmp_path_factory.mktemp("provider-bin") / "qtcloud-devops-provider"
    subprocess.run(
        ["go", "build", "-o", str(binary), "./cmd/server"],
        cwd=PROVIDER_DIR,
        check=True,
    )
    return binary


def _free_port() -> int:
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def _wait_ready(base_url: str, proc: subprocess.Popen, timeout: float = 15.0) -> None:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if proc.poll() is not None:
            output = proc.stdout.read().decode("utf-8", "replace") if proc.stdout else ""
            raise RuntimeError(f"provider 启动失败（退出码 {proc.returncode}）：\n{output}")
        try:
            with urllib.request.urlopen(base_url + "/healthz", timeout=1) as resp:
                if resp.status == 200:
                    return
        except (urllib.error.URLError, ConnectionError):
            time.sleep(0.05)
    raise RuntimeError(f"provider 在 {timeout} 秒内未就绪：{base_url}")


@pytest.fixture
def provider(provider_binary: Path, tmp_path: Path) -> Provider:
    storage_dir = tmp_path / "storage"
    storage_dir.mkdir()
    port = _free_port()
    env = os.environ.copy()
    env.update(
        {
            "QDEV_OPS_ADDR": f"127.0.0.1:{port}",
            "QDEV_OPS_STORAGE_DRIVER": "file",
            "QDEV_OPS_STORAGE_PATH": str(storage_dir),
            "QDEV_OPS_CONTRACT_KEY": "contract.yaml",
            "QDEV_OPS_ALLOWED_ORIGINS": "",
        }
    )
    proc = subprocess.Popen(
        [str(provider_binary)],
        cwd=tmp_path,
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
    )
    base_url = f"http://127.0.0.1:{port}"
    try:
        _wait_ready(base_url, proc)
        yield Provider(ApiClient(base_url), storage_dir)
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()


@pytest.fixture
def registered(provider: Provider) -> Provider:
    """预置 registry：repo=qtcloud-devops、scope=cli、版本 v0.14.0 与 v0.14.0-rc.1。"""
    create_repo(provider.client)
    create_scope(provider.client)
    create_version(provider.client, "v0.14.0")
    create_version(provider.client, "v0.14.0-rc.1")
    return provider
