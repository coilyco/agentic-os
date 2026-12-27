# The MCP server with its Chromium. The base carries the browser for one Playwright
# version, so its tag and the pin in pyproject.toml move together. docs/web-mcp.md.
FROM mcr.microsoft.com/playwright/python:v1.66.0-noble@sha256:3bf4f79ee1a783259b966e0b6f5ec2275c50090afdcb08b12bb4cc03d53396d0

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
