# Upstream SearXNG, unmodified, with the JSON API turned on. It listens on loopback,
# since only the server beside it asks. docs/web-mcp.md.
FROM searxng/searxng:2026.12.12-24d2ed53d@sha256:2c7656ab9a5f6d50783c9345174d126c070de859ac784045b603b90db7effcd0

COPY --chown=searxng:searxng settings.yml /etc/searxng/settings.yml

ENV GRANIAN_HOST=127.0.0.1 GRANIAN_PORT=8888
USER 977
# The key only signs this instance's own pages, so a fresh one per start is enough.
ENTRYPOINT ["/bin/sh", "-c", "SEARXNG_SECRET=${SEARXNG_SECRET:-$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \\n')} exec /usr/local/searxng/entrypoint.sh"]
