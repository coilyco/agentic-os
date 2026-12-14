"""Wait for the server in this container, then check the tools it serves."""

import time

import anyio
from mcp import ClientSession
from mcp.client.streamable_http import streamable_http_client

NEEDED = {
    "generate_image",
    "generate_with_face",
    "upload_image",
    "gpu_status",
    "fetch_outputs",
    "job",
    "run_workflow",
    "search_templates",
}


async def tools() -> set[str]:
    async with streamable_http_client("http://127.0.0.1:8000/mcp") as streams:
        async with ClientSession(streams[0], streams[1]) as session:
            await session.initialize()
            return {tool.name for tool in (await session.list_tools()).tools}


for attempt in range(30):
    try:
        served = anyio.run(tools)
        break
    except Exception:
        if attempt == 29:
            raise
        time.sleep(1)

if missing := NEEDED - served:
    raise SystemExit(f"tools missing: {sorted(missing)}")
print(f"{len(served)} tools served")
