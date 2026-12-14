// Served as sw.js at an address the client has left. A worker update refuses a redirect,
// so without this the old worker stays on every device that installed it. It drops the
// shell caches, unregisters, and reloads open windows into the redirect. See deploy.md.
self.addEventListener("install", () => self.skipWaiting());

self.addEventListener("activate", (event) => {
  event.waitUntil(
    (async () => {
      await self.clients.claim();
      for (const name of await caches.keys()) {
        if (name.startsWith("aterm-shell-")) await caches.delete(name);
      }
      const windows = await self.clients.matchAll({ type: "window" });
      await self.registration.unregister();
      // A browser may refuse to move a window. It follows the redirect on its next load.
      await Promise.all(windows.map((client) => client.navigate(client.url).catch(() => null)));
    })(),
  );
});
