# comfy-mcp over streamable HTTP, for a ComfyUI on another host. docs/web-mcp.md.
FROM python:3.13-slim-bookworm@sha256:f0fa218d5b06f9b9235024fa061cde2cb141f726de52134471053d2d9b5324a3

COPY --from=ghcr.io/astral-sh/uv:0.12.19 /uv /usr/local/bin/uv
WORKDIR /app
COPY pyproject.toml uv.lock ./
RUN uv export --frozen --no-dev --no-emit-project -o /tmp/requirements.txt \
    && uv pip install --system --no-cache --require-hashes -r /tmp/requirements.txt \
    && rm /tmp/requirements.txt
COPY comfyui_mcp ./comfyui_mcp

# HOME is the one writable place comfy-cli needs, a tmpfs in the pod.
ENV PYTHONPATH=/app PYTHONUNBUFFERED=1 HOME=/tmp DO_NOT_TRACK=1
USER 1001
ENTRYPOINT ["python", "-m", "comfyui_mcp.server"]
