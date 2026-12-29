"""pytest 夹具：编译 provider，并为每个用例启动一个隔离的 provider 进程。

每个用例使用独立的临时目录作为 file 存储（QDEV_OPS_STORAGE_PATH），用例之间互不共享状态；
provider 二进制整个 session 只编译一次。
"""

from __future__ import annotations

import http.server
import json
import os
import socket
import subprocess
import threading
import time
import urllib.error
import urllib.request
from contextlib import contextmanager
from pathlib import Path

import pytest

from support import ApiClient, create_repo, create_scope, create_version

REPO_ROOT = Path(__file__).resolve().parent.parent
PROVIDER_DIR = REPO_ROOT / "src" / "provider"


class Provider:
    """一个运行中的 provider 进程：HTTP 客户端 + 存储目录。"""

    def __init__(self, client: ApiClient, storage_dir: Path, base_url: str = "") -> None:
        self.client = client
        self.storage_dir = storage_dir
        self.base_url = base_url or client.base_url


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


@contextmanager
def _run_provider(
    binary: Path, tmp_path: Path, extra_env: dict[str, str] | None = None
):
    storage_dir = tmp_path / "storage"
    storage_dir.mkdir(exist_ok=True)
    port = _free_port()
    env = os.environ.copy()
    env.update(
        {
            "QDEV_OPS_ADDR": f"127.0.0.1:{port}",
            "QDEV_OPS_STORAGE_DRIVER": "file",
            "QDEV_OPS_STORAGE_PATH": str(storage_dir),
            "QDEV_OPS_CONTRACT_KEY": "contract.yaml",
            "QDEV_OPS_ALLOWED_ORIGINS": "",
            # 测试与宿主机 DeepSeek 配置隔离：默认禁用 LLM，由 llm_provider 显式注入假服务。
            "LLM_API_KEY": "",
            "DEEPSEEK_API_KEY": "",
        }
    )
    if extra_env:
        env.update(extra_env)
    proc = subprocess.Popen(
        [str(binary)],
        cwd=tmp_path,
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
    )
    base_url = f"http://127.0.0.1:{port}"
    try:
        _wait_ready(base_url, proc)
        yield Provider(ApiClient(base_url), storage_dir, base_url)
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()


@contextmanager
def _serve(handler_cls):
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler_cls)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield f"http://127.0.0.1:{server.server_address[1]}"
    finally:
        server.shutdown()
        server.server_close()


class _UserInfoHandler(http.server.BaseHTTPRequestHandler):
    """假的 qtcloud-auth /userinfo：只接受 Bearer good-token。"""

    def do_GET(self) -> None:  # noqa: N802
        if self.path != "/userinfo":
            self.send_response(404)
            self.end_headers()
            return
        if self.headers.get("Authorization") == "Bearer good-token":
            body = json.dumps({"sub": "u1", "preferred_username": "tester"}).encode("utf-8")
            self.send_response(200)
        else:
            body = json.dumps({"error": "invalid_token"}).encode("utf-8")
            self.send_response(401)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, format: str, *args: object) -> None:  # noqa: A002
        return


class _DeepSeekHandler(http.server.BaseHTTPRequestHandler):
    """假的 DeepSeek /chat/completions：按请求决定导出 / 导入输出或错误。"""

    def do_POST(self) -> None:  # noqa: N802
        length = int(self.headers.get("Content-Length") or 0)
        raw = self.rfile.read(length) if length else b"{}"
        try:
            req = json.loads(raw)
        except json.JSONDecodeError:
            req = {}
        messages = req.get("messages") or []
        prompt = "\n".join(str(m.get("content", "")) for m in messages)

        if "trigger_llm_error" in prompt:
            self.send_response(500)
            payload = json.dumps({"error": {"message": "mock llm error"}}).encode("utf-8")
        elif req.get("response_format"):
            if "TODO" in prompt:
                content = json.dumps(
                    {
                        "versions": [
                            {
                                "version": "v0.14.0-rc.1",
                                "items": [
                                    {"title": "导入待办", "category": "fixed", "done": False}
                                ],
                            }
                        ]
                    },
                    ensure_ascii=False,
                )
            else:
                content = json.dumps(
                    {
                        "versions": [
                            {
                                "version": "v0.14.0",
                                "items": [
                                    {"title": "导入条目", "category": "added", "done": False}
                                ],
                            }
                        ]
                    },
                    ensure_ascii=False,
                )
            payload = json.dumps({"choices": [{"message": {"content": content}}]}).encode("utf-8")
            self.send_response(200)
        else:
            if "TODO" in prompt:
                content = "# TODO\n\n## [v0.14.0-rc.1]\n\n### Fixed\n- [ ] 导出待办\n"
            else:
                content = "# ROADMAP\n\n## [v0.14.0]\n\n### Added\n- [ ] 导出条目\n"
            payload = json.dumps(
                {"choices": [{"message": {"content": content}}]}, ensure_ascii=False
            ).encode("utf-8")
            self.send_response(200)

        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def log_message(self, format: str, *args: object) -> None:  # noqa: A002
        return


@pytest.fixture
def provider(provider_binary: Path, tmp_path: Path) -> Provider:
    with _run_provider(provider_binary, tmp_path) as p:
        yield p


@pytest.fixture
def auth_provider(provider_binary: Path, tmp_path: Path) -> Provider:
    """启用写鉴权的 provider（本地假 userinfo：good-token 有效）。"""
    with _serve(_UserInfoHandler) as issuer:
        with _run_provider(
            provider_binary,
            tmp_path,
            {
                "QDEV_OPS_AUTH_ENABLED": "true",
                "QDEV_OPS_AUTH_ISSUER": issuer,
            },
        ) as p:
            yield p


@pytest.fixture
def llm_provider(provider_binary: Path, tmp_path: Path) -> Provider:
    """启用写鉴权 + 假 DeepSeek 的 provider（完整路由覆盖与 LLM 路由测试用）。"""
    with _serve(_UserInfoHandler) as issuer, _serve(_DeepSeekHandler) as llm_base:
        with _run_provider(
            provider_binary,
            tmp_path,
            {
                "QDEV_OPS_AUTH_ENABLED": "true",
                "QDEV_OPS_AUTH_ISSUER": issuer,
                "LLM_API_KEY": "sk-test",
                "LLM_BASE_URL": llm_base,
                "LLM_MODEL": "deepseek-v4-flash",
                "QDEV_OPS_LLM_TIMEOUT": "2s",
            },
        ) as p:
            yield p


@pytest.fixture
def registered(provider: Provider) -> Provider:
    """预置 registry：repo=qtcloud-devops、scope=cli、版本 v0.14.0 与 v0.14.0-rc.1。"""
    create_repo(provider.client)
    create_scope(provider.client)
    create_version(provider.client, "v0.14.0")
    create_version(provider.client, "v0.14.0-rc.1")
    return provider
