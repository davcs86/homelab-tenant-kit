"""Records the compat wire's goldens from server.py: python record.py <out-dir>. record.sh runs it."""

import http.client
import json
import os
import secrets
import socket
import subprocess
import sys
import time
from pathlib import Path

from mcp_types.version import HANDSHAKE_PROTOCOL_VERSIONS, MODERN_PROTOCOL_VERSIONS

HERE = Path(__file__).resolve().parent
MAX_CONNECTIONS = 8
RECORDED_HEADERS = ("content-type", "www-authenticate", "connection", "cache-control", "vary")
# Literal Authorization values; "ok", "noscope" and "down" name a generated token, "repeated" sends "ok" twice and
# "lowercase" sends it after "bearer ".
LITERAL_AUTH = {"none": [], "basic": ["Basic c2FtcGxl"], "invalid": ["Bearer not-a-valid-token"]}
TOOL = "list_sample_events"
METHODS = {
    "ping": "ping",
    "prompts_list": "prompts/list",
    "resources_list": "resources/list",
    "resources_templates_list": "resources/templates/list",
    "unknown_method": "no/such",
}
CALLS = {
    "call_first_page": {"id": "s1"},
    "call_last_page": {"id": "s1", "after_seq": 2},
    "call_empty_page": {"id": "s1", "after_seq": 9007199254740993},
    "call_not_found": {"id": "missing"},
    "call_unexpected_error": {"id": "boom"},
    "call_invalid_argument": {"id": "s1", "after_seq": "later"},
    "call_empty_message": {"id": "blank"},
}
DICT_TOOL = "page_sample_events"
DICT_CALLS = {
    "call_dict_defaults": {"id": "s1"},
    "call_dict_zero_page_size": {"id": "s1", "page_size": 0},
    "call_dict_page_size": {"id": "s1", "after_seq": 1, "page_size": 3, "timeout_s": 1.5},
    "call_dict_not_found": {"id": "missing"},
}


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


class Recorder:
    def __init__(self, port: int, tokens: dict[str, str], out: Path):
        self.port, self.out = port, out
        self.by_kind = {kind: token for token, kind in tokens.items()}

    def auth(self, kind: str) -> list[str]:
        if kind in LITERAL_AUTH:
            return LITERAL_AUTH[kind]
        if kind == "lowercase":
            return ["bearer " + self.by_kind["ok"]]
        token = "Bearer " + self.by_kind["ok" if kind == "repeated" else kind]
        return [token, token] if kind == "repeated" else [token]

    def send(self, method: str, path: str, headers: dict[str, str], body: str, kind: str, conn=None):
        c = conn or http.client.HTTPConnection("127.0.0.1", self.port, timeout=10)
        c.putrequest(method, path, skip_accept_encoding=True)
        for k, v in headers.items():
            c.putheader(k, v)
        for v in self.auth(kind):
            c.putheader("Authorization", v)
        data = body.encode()
        if method == "POST":
            c.putheader("Content-Length", str(len(data)))
        c.endheaders(data if method == "POST" else None)
        r = c.getresponse()
        raw = r.read()
        if conn is None:
            c.close()
        return {
            "status": r.status,
            "headers": {h: r.getheader(h) for h in RECORDED_HEADERS if r.getheader(h) is not None},
            "body": raw.decode(),
        }

    def record(self, group: str, case: str, method: str, path: str, headers: dict[str, str], body: str, kind: str, **kw):
        response = self.send(method, path, headers, body, kind)
        golden = {
            "request": {"method": method, "path": path, "auth": kind, "headers": headers, "body": body, **kw},
            "response": response,
        }
        (self.out / group).mkdir(parents=True, exist_ok=True)
        (self.out / group / f"{case}.json").write_text(json.dumps(golden, indent=2) + "\n")

    def rpc(self, version: str, case: str, rid: int, method: str, params: dict | None, kind: str = "ok", name=None):
        headers = {"accept": "application/json, text/event-stream", "content-type": "application/json"}
        msg: dict = {"jsonrpc": "2.0", "method": method} if rid is None else {"jsonrpc": "2.0", "id": rid, "method": method}
        if version in MODERN_PROTOCOL_VERSIONS:
            meta = {
                "io.modelcontextprotocol/protocolVersion": version,
                "io.modelcontextprotocol/clientCapabilities": {},
                "io.modelcontextprotocol/clientInfo": {"name": "golden", "version": "1"},
            }
            params = {**(params or {}), "_meta": meta}
            headers |= {"mcp-protocol-version": version, "mcp-method": method}
            if name is not None:
                headers["mcp-name"] = name
        elif method != "initialize" and version >= "2025-06-18":
            headers["mcp-protocol-version"] = version
        if params is not None:
            msg["params"] = params
        self.record(version, case, "POST", "/mcp", headers, json.dumps(msg), kind)


def record_all(r: Recorder) -> None:
    for v in (*HANDSHAKE_PROTOCOL_VERSIONS, *MODERN_PROTOCOL_VERSIONS):
        if v in MODERN_PROTOCOL_VERSIONS:
            r.rpc(v, "server_discover", 1, "server/discover", {})
        else:
            info = {"protocolVersion": v, "capabilities": {}, "clientInfo": {"name": "golden", "version": "1"}}
            r.rpc(v, "initialize", 1, "initialize", info)
        r.rpc(v, "tools_list", 2, "tools/list", {})
        for i, (case, method) in enumerate(METHODS.items()):
            r.rpc(v, case, 20 + i, method, {})
        r.rpc(v, "notification", None, "notifications/initialized", {})
        r.rpc(v, "call_unknown_tool", 30, "tools/call", {"name": "no_such_tool", "arguments": {}}, name="no_such_tool")
        for i, (case, args) in enumerate(CALLS.items()):
            r.rpc(v, case, 3 + i, "tools/call", {"name": TOOL, "arguments": args}, name=TOOL)
        for i, (case, args) in enumerate(DICT_CALLS.items()):
            r.rpc(v, case, 40 + i, "tools/call", {"name": DICT_TOOL, "arguments": args}, name=DICT_TOOL)
    init = {"protocolVersion": "2025-11-25", "capabilities": {}, "clientInfo": {"name": "golden", "version": "1"}}
    body = json.dumps({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": init})
    headers = {"accept": "application/json, text/event-stream", "content-type": "application/json"}
    for kind in ("none", "basic", "repeated", "invalid", "noscope", "down", "lowercase"):
        r.record("http", f"refused_{kind}", "POST", "/mcp", headers, body, kind)
    r.record("http", "healthz", "GET", "/healthz", {}, "", "none")
    r.record("http", "metadata", "GET", "/.well-known/oauth-protected-resource/mcp", {}, "", "none")
    # Starlette's router answers a path it does not route, and a routed path with another method, in plain text.
    r.record("http", "unknown_path", "POST", "/hooks", headers, body, "none")
    r.record("http", "healthz_wrong_method", "POST", "/healthz", headers, body, "none")
    # uvicorn's limit_concurrency counts open connections, this request's own included.
    held = [socket.create_connection(("127.0.0.1", r.port)) for _ in range(MAX_CONNECTIONS - 1)]
    time.sleep(0.5)
    try:
        r.record("http", "connection_cap", "POST", "/mcp", headers, body, "ok", held_connections=len(held))
    finally:
        for s in held:
            s.close()


def main() -> None:
    out = Path(sys.argv[1])
    tokens = {secrets.token_urlsafe(24): kind for kind in ("ok", "noscope", "down")}
    port = free_port()
    env = os.environ | {
        "SAMPLE_TOKENS": json.dumps(tokens),
        "SAMPLE_PORT": str(port),
        "SAMPLE_MAX_CONNECTIONS": str(MAX_CONNECTIONS),
    }
    server = subprocess.Popen([sys.executable, "-I", str(HERE / "server.py")], env=env)
    try:
        for _ in range(100):
            try:
                socket.create_connection(("127.0.0.1", port)).close()
                break
            except OSError:
                time.sleep(0.1)
        record_all(Recorder(port, tokens, out))
    finally:
        server.terminate()
        server.wait()


if __name__ == "__main__":
    main()
