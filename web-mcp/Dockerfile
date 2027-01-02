# The MCP server with its Chromium. The base carries the browser for one Playwright
# version, so its tag and the pin in pyproject.toml move together. docs/web-mcp.md.
FROM mcr.microsoft.com/playwright/python:v1.66.1-noble@sha256:1d5f6a9023d01cfbde83df74ac04bd7993bdde2ca3533ae78d1d06db8a2bc9f2

COPY --from=ghcr.io/astral-sh/uv:0.12.19 /uv /usr/local/bin/uv
WORKDIR /app
COPY pyproject.toml uv.lock ./
RUN uv export --frozen --no-dev --no-emit-project -o /tmp/requirements.txt \
    && uv pip install --system --break-system-packages --no-cache --require-hashes -r /tmp/requirements.txt \
    && rm /tmp/requirements.txt
COPY web_mcp ./web_mcp

ENV PYTHONPATH=/app PYTHONUNBUFFERED=1 HOME=/tmp
USER 1001
ENTRYPOINT ["python", "-m", "web_mcp.server"]
