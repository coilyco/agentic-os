// The app shell for aterm. The build swaps the SHELL string below for the file list
// and a hash of their bytes (pwa-plugin.ts). It never touches a websocket, and every
// request that is not the shell goes to the network untouched. It also shows Web Push:
// .agents/skills/tooling-aterm-client/references/web-push.md
const SHELL = "__SHELL__";
const CACHE = `aterm-shell-${SHELL.version}`;
const SLOW_NETWORK_MS = 3000;

const inScope = (file) => new URL(file, self.registration.scope).href;

self.addEventListener("install", (event) => {
  event.waitUntil(
    (async () => {
      const cache = await caches.open(CACHE);
      for (const file of SHELL.files) {
        const response = await fetch(inScope(file), { cache: "reload" });
        // A sign-in redirect ending in a 200 would cache the sign-in page as the shell.
        if (!response.ok || response.redirected) throw new Error(`${file} did not come back as itself`);
        await cache.put(inScope(file), response);
      }
      // An older worker would hold every new tab until all close (COI-5226).
      await self.skipWaiting();
    })(),
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    (async () => {
      for (const name of await caches.keys()) {
        if (name.startsWith("aterm-shell-") && name !== CACHE) await caches.delete(name);
      }
      await self.clients.claim();
      // The browser sends a launch itself: tooling-aterm-client references/page-open.md
      await self.registration.navigationPreload?.enable();
    })(),
  );
});

// A launch with the daemon down gets the shell, which draws its "not answering" state.
// The preload keeps Sec-Fetch-Mode navigate, which our own fetch may not (COI-5226).
async function openWindow(request, preload) {
  const timeout = new Promise((resolve) => setTimeout(resolve, SLOW_NETWORK_MS, null));
  try {
    const network = Promise.resolve(preload)
      .then((early) => early ?? fetch(request))
      .catch(() => null);
    const live = await Promise.race([network, timeout]);
    if (live) return live;
  } catch {
    // fall through to the shell
  }
  const cache = await caches.open(CACHE);
  return (await cache.match(inScope("./"))) ?? fetch(request);
}

self.addEventListener("fetch", (event) => {
  const { request } = event;
  if (request.method !== "GET") return;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin || !url.href.startsWith(self.registration.scope)) return;
  if (request.mode === "navigate") {
    event.respondWith(openWindow(request, event.preloadResponse));
    return;
  }
  event.respondWith(
    caches.open(CACHE).then(async (cache) => (await cache.match(request, { ignoreSearch: true })) ?? fetch(request)),
  );
});

// A push that is not the daemon's payload still shows something, since showing nothing
// makes Chrome add its own notice.
function readPush(data) {
  let payload = null;
  try {
    payload = data ? data.json() : null;
  } catch {
    // Not JSON. The fallback below speaks for it.
  }
  const text = (value) => (typeof value === "string" && value ? value : "");
  const session = text(payload?.session);
  return {
    session,
    kind: text(payload?.kind),
    title: text(payload?.title) || (text(payload?.identity) ? `${payload.identity} is waiting` : "A seat is waiting"),
    body: text(payload?.body),
    tag: text(payload?.tag) || (session ? `aterm-${session}` : "aterm"),
    page: /^pg_[a-z2-7]{20}$/.test(text(payload?.page)) ? payload.page : "",
    // The ping this push is, so a tap opens its row on the Notifications page.
    note: /^[A-Za-z0-9_-]{1,40}$/.test(text(payload?.note)) ? payload.note : "",
  };
}

const windowsOf = () => self.clients.matchAll({ type: "window", includeUncontrolled: true });

// Every push must show one (userVisibleOnly): a watched window's is silent, then closed.
async function showPush(event) {
  const note = readPush(event.data);
  const watched = (await windowsOf()).some((client) => client.visibilityState === "visible" && client.focused);
  // An enrollment or approval may be a key Kai did not add, so it alerts and stays.
  const alarm = note.kind === "enroll" || note.kind === "approval";
  const quiet = !alarm && (watched || note.kind === "done");
  // A note's body is the whole text, and its tap opens the machine, no seat (COI-5213).
  const sticky = note.kind === "note";
  await self.registration.showNotification(note.title, {
    body: note.body,
    tag: note.tag,
    icon: inScope("icon-192.png"),
    data: sticky ? { session: "", kind: "note" } : note.note ? { session: note.session, note: note.note, ...(note.page ? { page: note.page } : {}) } : note.page ? { session: note.session, page: note.page } : { session: note.session },
    ...(sticky && !quiet ? { requireInteraction: true } : {}),
    // silent and renotify cannot both be true.
    silent: quiet,
    renotify: !quiet,
  });
  if (!watched || alarm) return;
  try {
    for (const shown of await self.registration.getNotifications({ tag: note.tag })) shown.close();
  } catch {
    // Left in the tray, which is only untidy.
  }
}

self.addEventListener("push", (event) => {
  event.waitUntil(showPush(event));
});

// A window already open is told which seat to show. With none, the app opens on it.
async function openSeat(session, page, note, notify) {
  const open = (await windowsOf())[0];
  if (open) {
    try {
      await open.focus();
    } catch {
      // The browser may refuse to focus. The message still reaches the page.
    }
    open.postMessage(notify ? { type: "aterm-open-note", note } : page ? { type: "aterm-open-page", page } : { type: "aterm-open-seat", session });
    return;
  }
  // A ping's tap names the page that lists it, never a bare seat.
  if (notify) return void (await self.clients.openWindow(inScope(`./#/notifications${note ? `/${encodeURIComponent(note)}` : ""}`)));
  const path = page ? `p/${encodeURIComponent(page)}` : session ? `?seat=${encodeURIComponent(session)}` : "";
  await self.clients.openWindow(inScope(`./${path}`));
}

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const { session, page, note } = event.notification.data ?? {};
  // A push naming its ping opens that row. An older daemon names none: opens as before.
  event.waitUntil(openSeat(session ?? "", page ?? "", note ?? "", typeof note === "string" && note !== ""));
});
