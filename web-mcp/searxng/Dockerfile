# Upstream SearXNG, unmodified, with the JSON API turned on. It listens on loopback,
# since only the server beside it asks. docs/web-mcp.md.
FROM searxng/searxng:2026.12.29-7ec38c4a1@sha256:fdf393cb1f2650d2bf84a1776bd3a627da6118c9a08131ce30e6b82a8d500d37

COPY --chown=searxng:searxng settings.yml /etc/searxng/settings.yml

ENV GRANIAN_HOST=127.0.0.1 GRANIAN_PORT=8888
USER 977
# The key only signs this instance's own pages, so a fresh one per start is enough.
ENTRYPOINT ["/bin/sh", "-c", "SEARXNG_SECRET=${SEARXNG_SECRET:-$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \\n')} exec /usr/local/searxng/entrypoint.sh"]
