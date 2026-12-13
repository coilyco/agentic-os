# Web research MCP

One MCP server with three tools, for agents that need to read the web without a
paid search API. Source in [`web-mcp/`](../web-mcp/smoke.sh).

## Tools

- **`search`** - a self-hosted [SearXNG](https://docs.searxng.org/) beside the server. Returns titles, URLs, snippets, and the engines that refused.
- **`fetch`** - [curl_cffi](https://github.com/lexiforest/curl_cffi) with Chrome's TLS and HTTP/2 fingerprint. Runs no JavaScript. Markdown from HTML, text from PDFs, long pages in windows.
- **`browse`** - headless Chromium, for JavaScript pages. Optional click, fill, press, and wait steps, and an optional screenshot.

## What `browse` keeps

Nothing. Callers share one server, so every call gets a fresh browser context,
and no tab, cookie, or login outlives it. A login and the page behind it go in
one call's `steps`. A shared interactive session would hand one caller another
caller's page.

## Only public addresses

A prompt-injected page can ask an agent to read an internal URL, so every
connection goes through one forward proxy in the server
([`egress.py`](../web-mcp/web_mcp/egress.py)). It resolves the name, refuses it
if any answer is private, loopback, link-local, or carrier-grade NAT (which
includes a tailnet), and dials the address it checked. Redirects and page
subresources pass through it too. Ports are 80, 443, 8080, and 8443.

The guard does not cover a compromised Chromium renderer, which runs without
the Chromium sandbox in a container. A network policy on the pod can catch
that, but only on a cluster that enforces network policies, so check yours. k3s
started with `disable-network-policy` accepts a policy and applies nothing.

## Running it

The server and SearXNG share a network namespace, and SearXNG listens on
loopback. CI publishes `ghcr.io/<owner>/web-mcp` and `web-mcp-searxng`, tagged
with the full commit. The server speaks streamable HTTP on `127.0.0.1:8000/mcp`
and authenticates nothing, so put [mcp-beaver](https://github.com/coilyco/mcp-beaver)
or another gateway in front.

- **`WEB_MCP_HOST`**, **`WEB_MCP_PORT`** - where it listens.
- **`WEB_MCP_ALLOWED_HOSTS`** - `Host` headers accepted, loopback by default.
- **`WEB_MCP_SEARXNG_URL`** - default `http://127.0.0.1:8888`.
- **`WEB_MCP_ALLOWED_PORTS`** - destination ports.
- **`WEB_MCP_BROWSER_CONCURRENCY`** - pages rendering at once, default 3.

It needs a writable `/tmp` and a memory-backed `/dev/shm`. Under load three
concurrent heavy pages peaked near 1.2 GiB, and SearXNG held about 110 MiB.

## Engines that need a contact address

SearXNG leaves Wikipedia, Wikidata, and OpenStreetMap off until
`SEARXNG_CONTACT_URL` is set on its container. The value is sent to those
services, so it is the operator's choice and has no default.

## When engines refuse the address

One small instance on a home connection is easy to rate-limit or CAPTCHA.
`unresponsive_engines` in each search result, and the server's log, show it.
The fix is a different egress path, set through SearXNG's `outgoing.proxies` in
[`settings.yml`](../web-mcp/searxng/settings.yml).

## Checking it

- `just web-mcp-test` - browser-free tests, including the guard.
- `just web-mcp-boot` - both images start under a read-only root and no capabilities.
- `just web-mcp-smoke [guardfile]` - the pod in local Docker, probed against the live web.
- `uv run python probe.py <url>` in `web-mcp/` - the same probe against a running server.
