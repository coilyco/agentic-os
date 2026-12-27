"""The one way out: a forward proxy that dials only public addresses.

fetch and browse both send every connection through it, redirects and subresources
included, and it connects to the address it checked, so a rebinding name cannot
swap in a private one afterwards. See docs/web-mcp.md.
"""

from __future__ import annotations

import asyncio
import ipaddress
import logging
import socket
from collections.abc import Awaitable, Callable
from contextlib import suppress
from urllib.parse import urlsplit

log = logging.getLogger(__name__)

REFUSAL_HEADER = "x-web-mcp-refused"
ALLOWED_PORTS = frozenset({80, 443, 8080, 8443})
_MAX_HEAD = 64 * 1024
_CONNECT_TIMEOUT = 8.0
# How long one side of a tunnel may outlive the other.
_DRAIN_SECONDS = 5.0
_NAT64 = ipaddress.ip_network("64:ff9b::/96")

IPAddress = ipaddress.IPv4Address | ipaddress.IPv6Address
Resolver = Callable[[str, int], Awaitable[list[str]]]


class Refused(Exception):
    """A destination the policy will not dial."""


class Unresolvable(Refused):
    """A name with no address, which ad and tracker hosts often are."""


def is_public(address: IPAddress) -> bool:
    if isinstance(address, ipaddress.IPv6Address):
        if address.teredo is not None:
            return False
        embedded = address.ipv4_mapped or address.sixtofour
        if embedded is None and address in _NAT64:
            embedded = ipaddress.IPv4Address(int(address) & 0xFFFFFFFF)
        if embedded is not None:
            address = embedded
    return address.is_global and not address.is_multicast


async def system_resolve(host: str, port: int) -> list[str]:
    loop = asyncio.get_running_loop()
    infos = await loop.getaddrinfo(host, port, type=socket.SOCK_STREAM)
    return list(dict.fromkeys(info[4][0] for info in infos))


class Policy:
    def __init__(
        self,
        ports: frozenset[int] = ALLOWED_PORTS,
        resolve: Resolver = system_resolve,
        allow: Callable[[IPAddress], bool] = is_public,
    ) -> None:
        self.ports = ports
        self.resolve = resolve
        self.allow = allow

    async def addresses(self, host: str, port: int) -> list[str]:
        """Every address for host, refused unless all of them pass."""
        if port not in self.ports:
            raise Refused(f"port {port} is not allowed")
        try:
            found = await self.resolve(host, port)
        except (OSError, UnicodeError) as error:
            raise Unresolvable(f"cannot resolve {host}") from error
        if not found:
            raise Unresolvable(f"cannot resolve {host}")
        for text in found:
            if not self.allow(ipaddress.ip_address(text.split("%")[0])):
                raise Refused(f"{host} is not a public address")
        return found

    async def check_url(self, url: str) -> None:
        """Refuse early with a reason, before a client turns it into a socket error."""
        parts = urlsplit(url)
        if parts.scheme not in {"http", "https"} or not parts.hostname:
            raise Refused("only http and https URLs are served")
        try:
            port = parts.port or (443 if parts.scheme == "https" else 80)
        except ValueError as error:
            raise Refused("the URL has an invalid port") from error
        await self.addresses(parts.hostname, port)


async def _relay(*pipes: Awaitable[None]) -> None:
    """Run both directions, and drop the second soon after the first ends."""
    tasks = [asyncio.ensure_future(pipe) for pipe in pipes]
    try:
        _, pending = await asyncio.wait(tasks, return_when=asyncio.FIRST_COMPLETED)
        if pending:
            await asyncio.wait(pending, timeout=_DRAIN_SECONDS)
    finally:
        for task in tasks:
            task.cancel()
        await asyncio.gather(*tasks, return_exceptions=True)


async def _pipe(reader: asyncio.StreamReader, writer: asyncio.StreamWriter) -> None:
    with suppress(ConnectionError, OSError):
        while data := await reader.read(65536):
            writer.write(data)
            await writer.drain()
    with suppress(ConnectionError, OSError):
        if writer.can_write_eof():
            writer.write_eof()


def _split_authority(authority: str, default_port: int) -> tuple[str, int]:
    parts = urlsplit(f"//{authority}")
    if not parts.hostname:
        raise Refused("no host in request")
    try:
        return parts.hostname, parts.port or default_port
    except ValueError as error:
        raise Refused("invalid port") from error


class EgressProxy:
    """An HTTP forward proxy on loopback, speaking CONNECT and absolute-form."""

    def __init__(self, policy: Policy) -> None:
        self.policy = policy
        self._server: asyncio.Server | None = None
        self._tasks: set[asyncio.Task] = set()

    @property
    def url(self) -> str:
        assert self._server is not None, "proxy is not started"
        return f"http://127.0.0.1:{self._server.sockets[0].getsockname()[1]}"

    async def start(self) -> None:
        self._server = await asyncio.start_server(
            self._accept, "127.0.0.1", 0, limit=_MAX_HEAD
        )

    async def stop(self) -> None:
        if self._server is not None:
            self._server.close()
        for task in list(self._tasks):
            task.cancel()
        await asyncio.gather(*self._tasks, return_exceptions=True)

    async def _accept(
        self, reader: asyncio.StreamReader, writer: asyncio.StreamWriter
    ) -> None:
        task = asyncio.current_task()
        assert task is not None
        self._tasks.add(task)
        try:
            await self._serve(reader, writer)
        except Refused as refusal:
            level = logging.INFO if isinstance(refusal, Unresolvable) else logging.WARNING
            log.log(level, "egress refused: %s", refusal)
            await self._reply(writer, "403 Forbidden", str(refusal))
        except (TimeoutError, OSError) as error:
            await self._reply(writer, "502 Bad Gateway", type(error).__name__)
        except (asyncio.IncompleteReadError, asyncio.LimitOverrunError, ValueError):
            await self._reply(writer, "400 Bad Request", "malformed request")
        finally:
            self._tasks.discard(task)
            writer.close()

    async def _reply(
        self, writer: asyncio.StreamWriter, status: str, reason: str
    ) -> None:
        reason = reason.encode("ascii", "replace").decode()
        reason = " ".join(reason.split())
        refused = f"{REFUSAL_HEADER}: {reason}\r\n" if status.startswith("403") else ""
        head = f"HTTP/1.1 {status}\r\n{refused}content-length: {len(reason)}\r\n"
        with suppress(ConnectionError, OSError):
            writer.write(f"{head}connection: close\r\n\r\n{reason}".encode())
            await writer.drain()

    async def _dial(
        self, host: str, port: int
    ) -> tuple[asyncio.StreamReader, asyncio.StreamWriter]:
        last: Exception = OSError("no address")
        for address in await self.policy.addresses(host, port):
            try:
                async with asyncio.timeout(_CONNECT_TIMEOUT):
                    return await asyncio.open_connection(address, port)
            except (TimeoutError, OSError) as error:
                reason = type(error).__name__
                log.warning("dial %s port %s failed: %s", address, port, reason)
                last = error
        raise last

    async def _serve(
        self, reader: asyncio.StreamReader, writer: asyncio.StreamWriter
    ) -> None:
        head = await reader.readuntil(b"\r\n\r\n")
        lines = head.decode("latin-1").split("\r\n")
        method, target, version = lines[0].split(" ", 2)
        if method == "CONNECT":
            host, port = _split_authority(target, 443)
            upstream_reader, upstream = await self._dial(host, port)
            writer.write(b"HTTP/1.1 200 Connection Established\r\n\r\n")
        else:
            parts = urlsplit(target)
            if parts.scheme != "http":
                raise Refused("only http and https URLs are served")
            host, port = _split_authority(parts.netloc.rpartition("@")[2], 80)
            upstream_reader, upstream = await self._dial(host, port)
            path = parts.path or "/"
            if parts.query:
                path = f"{path}?{parts.query}"
            dropped = ("proxy-", "connection:", "keep-alive:")
            headers = [
                line
                for line in lines[1:]
                if line and not line.lower().startswith(dropped)
            ]
            # One request per connection, so a reused one cannot skip the check.
            request = [f"{method} {path} {version}", *headers, "Connection: close"]
            upstream.write(("\r\n".join(request) + "\r\n\r\n").encode("latin-1"))
        try:
            await _relay(_pipe(reader, upstream), _pipe(upstream_reader, writer))
        finally:
            upstream.close()
