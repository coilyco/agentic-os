# Deploying the client

The client ships two ways, from the same source. The deployment, not this directory, owns where it is served and who may reach it.

## Served by a daemon

The treehouse binary embeds the client it was released with (`just aterm-client-embed` stages `dist/` into `aterm/clientdist/` before the Go build, and the release build runs it first), so `brew upgrade aos` plus a daemon restart serves that release's page, over loopback and over tailnet HTTPS. The page dials the daemon that served it. A client-only change re-releases, since `aterm-client/**` is a trigger path of `aos-cli-release`. `just aterm-client-install-dir` syncs a build into `ATERM_CLIENT_DIR` instead, which wins over the embedded client for a dev loop and is read by nothing otherwise.

**A browser that accepts gzip gets the build's `.gz` twin** of a file (COI-4034): the daemon serves `<path>.gz` with `Content-Encoding: gzip` and the original's type, and a file with a twin always varies on `Accept-Encoding`. Any other request gets the plain file. The embedded client and a `--client-dir` behave the same. On the retired bad-network harness's clean desktop run this took the cold load from 2.97 MB to 1.19 MB.

## Hosted

`just aterm-client-build-hosted` builds for a path-prefixed static host. The deployment sets `ATERM_CLIENT_BASE` to its base path and publishes `dist/` with its own sign-in. The daemon admits a websocket from a hosted page only when the page's Origin is allowed (`--allow-origins`, [aterm-daemon.md](../../../../docs/aterm-daemon.md)), and `tailscale whois` still decides who gets in.

## In the Android app

`VITE_ATERM_APP=1` builds the page the app bundles, with base `/`. The webview serves it from `https://tauri.localhost`, which needs Tauri 2.1.0 or later with `useHttpsScheme`. The daemon refuses an origin that is not https, and admits this one in code, with no `--allow-origins` entry (COI-3645). Like the hosted build it has no "this Mac" host and adds hosts by name. It registers no service worker, since a cached shell would outlive an APK update, and shows no install card. It offers no passkey, because the relying party is coilyco.dev and the daemon spends the code before the page can notice. It unlocks with the phone's own key instead: when the daemon lists `device-key` and the page has the app's `window.__TAURI__` bridge, a locked device shows one button for the fingerprint prompt, or the enrollment steps and a code field. Otherwise it says the app cannot unlock yet (COI-2623). The plugin's calls and the frames are in [device-key.md](device-key.md).

## Moving the hosted client

Passkeys survive a move to another host under the relying party's domain. The daemon admits assertions from the built-in page and from each `--allow-origins` page on that domain or a subdomain, so add the new origin there first, and to every service that lists client origins. Browser storage does not move, so each device adds its hosts again, reinstalls, and turns notifications back on.

Answer the old address with a 308 that keeps path and query, except its `sw.js`. A worker update refuses a redirect, so serve [`sw-retire.js`](../../../../aterm-client/pwa/sw-retire.js) there as `sw.js` with a 200.

## Hosts are added per device

Tailnet names are opaque identifiers, so the hosted build ships none. The first time on a device, add each host by its tailnet name, and the device remembers it in local storage. A gate failure would expose no hostnames. Kai chose this on teable:coilyco/website#8256. A bare name is dialled on 443, where Tailscale Serve answers. A name with a port keeps it, and only `localhost` defaults to 7419, since the daemon's own tailnet listener on 7419 can refuse connections (COI-3437).

## Installed as an app

Both builds are installable. The manifest uses relative paths, so it works at `/` and under a hosted prefix, and the service worker's scope is the build's own base. Chrome installs from https or from localhost, Safari on a Mac from File, Add to Dock.

The manifest link says `crossorigin="use-credentials"`. A manifest request omits cookies otherwise, so a host behind a sign-in gate redirects it, and Chrome calls the page not installable (COI-2528).

`sw.js` is written by the build ([`pwa-plugin.ts`](../../../../aterm-client/pwa-plugin.ts)) with every built file listed and a version taken from their bytes, so a new build is a new cache and the old one is dropped when it takes over. It caches the shell only. A launch asks the network first and falls back to the cached shell after 3 seconds or on failure, so a stopped daemon shows the client's "not answering" panel. Nothing else is cached, and a websocket never passes through it.

It refuses to install when a shell file comes back through a redirect, because a hosted build behind a sign-in would otherwise cache the sign-in page as the client. A new release replaces the embedded client, and the next launch picks up the new worker.

A page served over plain http from any other address than localhost cannot be installed, and the install card says so. Android installs only from the hosted or tailnet https address. No device has verified that yet.
