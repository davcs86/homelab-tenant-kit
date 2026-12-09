"""The compat wire's reference: refsvc's SampleService and DictSampleService served by MCP Python SDK 2.3.0 as
webhooks-mcp serves its tools.

Auth, the protected-resource metadata, /healthz and the connection cap follow webhooks-mcp's mcp_app.py and main.py; the
token verifier is a stub whose tokens record.py generates and passes in SAMPLE_TOKENS. Never part of a tenant image.
"""

import json
import os
from contextlib import asynccontextmanager
from typing import Annotated, Any, NotRequired, TypedDict

import uvicorn
from mcp.server.auth.routes import build_resource_metadata_url, create_protected_resource_routes
from mcp.server.mcpserver import MCPServer
from mcp.server.mcpserver.exceptions import ToolError
from mcp.server.transport_security import TransportSecuritySettings
from pydantic import Field
from starlette.applications import Starlette
from starlette.responses import JSONResponse
from starlette.routing import Route

SERVER_NAME = "hooks-mcp"
RESOURCE = "https://ref.example/mcp"
# go/mcp's goldens test puts its stub issuer's URL in place of this one.
ISSUER = "https://issuer.ref.example"
# go/mcp tests' tenant "ref": the kit's required scopes, then advertised ones, as webhooks-mcp's preparatory image.
SCOPES = ("ref", "groups", "openid", "profile")
# The metadata's scopes: the required ones, the scopes go/mcp tests' roles declare (sorted), then the advertised ones.
METADATA_SCOPES = ["ref", "groups", "reports.read", "reports.write", "users.manage", "users.read", "openid", "profile"]
PAGE_SIZE = 2
MAX_PAGE_SIZE = 3
_BEARER = b"Bearer "

# Stored payloads are JSON text; refsvc's SampleService holds the same bytes (go/internal/refsvc/sample.go).
SAMPLES: dict[str, list[tuple[int, str | None, bool, str | None]]] = {
    "s1": [
        (1, '{"b": "café   \U0001f600", "a": [1.5, 1e-07, 1e16, 1e22, 0.1, -0.0, 100.0, 2.5e-05], '
            '"n": 123456789012345678901234567890, "neg": -0, "e": "\\u0000\\u001f\\u007f\\"\\\\/", '
            '"d": {"x": 1, "x": 2}, "z": [], "o": {}, "t": true, "f": false, "nil": null}',
         False, "203.0.113.7"),
        (2, None, True, None),
        (9007199254740993, '[0.30000000000000004, 1e+21, 123456.789, 5e-324, 1.7976931348623157e308, "\\ud83d\\ude00"]',
         False, None),
    ],
}


class SampleEvent(TypedDict):
    seq: int
    payload: NotRequired[Any]
    payload_truncated: NotRequired[bool]
    source_ip: str | None


class ListSampleEventsResponse(TypedDict):
    events: list[SampleEvent]
    next_after_seq: int
    truncated: bool


def _event(seq: int, payload: str | None, truncated: bool, source_ip: str | None) -> dict[str, Any]:
    out: dict[str, Any] = {"seq": seq}
    if payload is not None:
        out["payload"] = json.loads(payload)
    if truncated:
        out["payload_truncated"] = True
    out["source_ip"] = source_ip
    return out


def build_server() -> MCPServer:
    server = MCPServer(SERVER_NAME)

    @server.tool(name="list_sample_events", description="List a sample's events after a sequence number.")
    async def list_sample_events(
        id: Annotated[str, Field(description="The sample's id.")],
        after_seq: Annotated[int, Field(description="Only events whose sequence number is greater.")] = 0,
    ) -> ListSampleEventsResponse:
        if id == "boom":
            raise RuntimeError("sample: the store failed")
        if id == "blank":
            # A deliberate error whose message is empty, as webhooks-mcp's get_event answers an event_id of "".
            raise ToolError("NOT_FOUND: ")
        events = SAMPLES.get(id)
        if events is None:
            raise ToolError(f"NOT_FOUND: {id}")
        page = [e for e in events if e[0] > after_seq]
        out = [_event(*e) for e in page[:PAGE_SIZE]]
        return {
            "events": out,
            "next_after_seq": out[-1]["seq"] if out else after_seq,
            "truncated": len(page) > PAGE_SIZE,
        }

    # A Python tool's own shape: a function named with a leading _, defaults other than zero (an absent page_size is
    # PAGE_SIZE, an explicit 0 is clamped to 1) and an untyped dict result.
    @server.tool(name="page_sample_events", description="Page a sample's events after a sequence number.")
    async def _page_sample_events(
        id: str, after_seq: int = 0, page_size: int = PAGE_SIZE, timeout_s: float = 25
    ) -> dict[str, Any]:
        events = SAMPLES.get(id)
        if events is None:
            raise ToolError(f"NOT_FOUND: {id}")
        page = [_event(*e) for e in events if e[0] > after_seq][: min(max(page_size, 1), MAX_PAGE_SIZE)]
        return {"events": page, "next_after_seq": page[-1]["seq"] if page else after_seq}

    return server


class IssuerUnavailable(Exception):
    pass


def build_app(tokens: dict[str, str]) -> Starlette:
    server = build_server()
    server.streamable_http_app(
        streamable_http_path="/mcp",
        json_response=True,
        stateless_http=True,
        transport_security=TransportSecuritySettings(enable_dns_rebinding_protection=False),
    )
    session_manager = server.session_manager
    meta = f'resource_metadata="{build_resource_metadata_url(RESOURCE)}"'

    async def verify(token: str) -> list[str] | None:
        outcome = tokens.get(token)
        if outcome == "down":
            raise IssuerUnavailable
        if outcome == "ok":
            return list(SCOPES)
        if outcome == "noscope":
            return ["ref"]
        return None

    async def respond(scope, receive, send, status: int, error: str, challenge: str | None):
        headers = None if challenge is None else {"WWW-Authenticate": challenge}
        await JSONResponse({"error": error}, status_code=status, headers=headers)(scope, receive, send)

    # webhooks-mcp's oauth_refusal, with the scope check of its preparatory image.
    async def oauth_refusal(headers) -> tuple[int, str, str | None] | None:
        values = [v for k, v in headers if k == b"authorization"]
        if len(values) != 1:
            return 401, "unauthorized", f"Bearer {meta}"
        value = values[0]
        token = value[len(_BEARER) :]
        if not value.startswith(_BEARER) or not token.isascii() or not token or any(c in token for c in b" \t\r\n"):
            return 401, "unauthorized", f"Bearer {meta}"
        try:
            scopes = await verify(token.decode("ascii"))
        except IssuerUnavailable:
            return 503, "issuer unavailable", None
        if scopes is None:
            return 401, "unauthorized", f'Bearer error="invalid_token", {meta}'
        if not set(SCOPES) <= set(scopes):
            return 403, "insufficient_scope", f'Bearer error="insufficient_scope", scope="{" ".join(SCOPES)}", {meta}'
        return None

    class McpEndpoint:
        async def __call__(self, scope, receive, send) -> None:
            refusal = await oauth_refusal(scope["headers"])
            if refusal is not None:
                await respond(scope, receive, send, *refusal)
                return
            await session_manager.handle_request(scope, receive, send)

    async def healthz(_request) -> JSONResponse:
        return JSONResponse({"status": "ok"})

    metadata_routes = create_protected_resource_routes(
        resource_url=RESOURCE, authorization_servers=[ISSUER], scopes_supported=METADATA_SCOPES
    )

    @asynccontextmanager
    async def lifespan(_app):
        async with session_manager.run():
            yield

    return Starlette(
        routes=[
            Route("/mcp", McpEndpoint(), methods=["GET", "POST", "DELETE"]),
            Route("/healthz", healthz, methods=["GET"]),
            *metadata_routes,
        ],
        lifespan=lifespan,
    )


def main() -> None:
    tokens = json.loads(os.environ["SAMPLE_TOKENS"])
    uvicorn.run(
        build_app(tokens),
        host="127.0.0.1",
        port=int(os.environ["SAMPLE_PORT"]),
        log_level="warning",
        access_log=False,
        proxy_headers=False,
        server_header=False,
        limit_concurrency=int(os.environ["SAMPLE_MAX_CONNECTIONS"]),
    )


if __name__ == "__main__":
    main()
