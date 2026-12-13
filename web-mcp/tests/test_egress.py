"""The guard, driven through the real fetcher against a server on loopback."""

from __future__ import annotations

import asyncio
import ipaddress
from contextlib import asynccontextmanager

import pytest

from web_mcp.egress import EgressProxy, Policy, Refused, is_public
from web_mcp.fetch import Fetcher, FetchError

PAGE = b"<html><head><title>Hi</title></head><body><p>reached the page</p></body></html>"


@pytest.mark.parametrize(
    "address",
    [
        "127.0.0.1",
        "10.43.0.1",
        "172.16.0.1",
        "192.168.1.1",
        "169.254.169.254",
        "100.100.100.100",
        "0.0.0.0",
        "224.0.0.1",
        "::1",
        "fd7a:115c:a1e0::1",
        "fe80::1",
        "::ffff:127.0.0.1",
        "64:ff9b::7f00:1",
        "2002:7f00:1::1",
    ],
)
def test_inward_addresses_are_not_public(address):
    assert not is_public(ipaddress.ip_address(address))


@pytest.mark.parametrize("address", ["1.1.1.1", "2606:4700::6810:7b60"])
def test_internet_addresses_are_public(address):
    assert is_public(ipaddress.ip_address(address))


def test_one_private_answer_refuses_the_whole_name():
    async def resolve(host, port):
        return ["1.1.1.1", "10.0.0.1"]

    with pytest.raises(Refused, match="not a public address"):
        asyncio.run(Policy(resolve=resolve).addresses("rebind.test", 443))


@pytest.mark.parametrize("url", ["file:///etc/passwd", "ftp://example.com/", "nope"])
def test_only_web_urls(url):
    with pytest.raises(Refused):
        asyncio.run(Policy().check_url(url))


@asynccontextmanager
async def _guarded():
    """public.test stands for the internet, and inside.test for the cluster."""

    async def serve(reader, writer):
        request = await reader.readuntil(b"\r\n\r\n")
        path = request.split()[1]
        if path == b"/inward":
            port = writer.get_extra_info("sockname")[1]
            target = f"http://inside.test:{port}/secret".encode()
            head = b"HTTP/1.1 302 Found\r\nlocation: " + target
            writer.write(head + b"\r\ncontent-length: 0\r\nconnection: close\r\n\r\n")
        else:
            head = b"HTTP/1.1 200 OK\r\ncontent-type: text/html\r\nconnection: close"
            length = f"\r\ncontent-length: {len(PAGE)}\r\n\r\n".encode()
            writer.write(head + length + PAGE)
        await writer.drain()
        writer.close()

    server = await asyncio.start_server(serve, "127.0.0.1", 0)
    port = server.sockets[0].getsockname()[1]

    async def resolve(host, port):
        return ["127.0.0.1" if host == "public.test" else "127.0.0.2"]

    policy = Policy(
        ports=frozenset({port}),
        resolve=resolve,
        allow=lambda address: str(address) == "127.0.0.1",
    )
    egress = EgressProxy(policy)
    await egress.start()
    try:
        yield Fetcher(egress), f"http://public.test:{port}"
    finally:
        await egress.stop()
        server.close()


def _fetch(path: str) -> dict:
    async def run():
        async with _guarded() as (fetcher, base):
            return await fetcher.fetch(base + path)

    return asyncio.run(run())


def test_fetch_reads_a_page_through_the_guard():
    result = _fetch("/")
    assert result["status"] == 200
    assert "reached the page" in result["content"]


def test_a_redirect_inward_is_refused_at_the_proxy():
    with pytest.raises(Refused, match="not a public address"):
        _fetch("/inward")


def test_a_dead_port_is_a_fetch_error():
    async def run():
        async def resolve(host, port):
            return ["127.0.0.1"]

        egress = EgressProxy(
            Policy(ports=frozenset({9}), resolve=resolve, allow=lambda a: True)
        )
        await egress.start()
        try:
            return await Fetcher(egress).fetch("https://public.test:9/")
        finally:
            await egress.stop()

    with pytest.raises(FetchError, match="did not answer"):
        asyncio.run(run())
