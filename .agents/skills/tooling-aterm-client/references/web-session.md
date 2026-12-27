# The web page's kept sign-in

A hosted page built with `VITE_TREEHOUSE_SESSION_URL` keeps one sign-in for every tab of a browser, plus reloads and page links opened in a new tab (COI-5508). The server half and its guards are in treehouse-servers `docs/accounts-sessions.md`. An app keeps its own [store](kept-session.md) and is unaffected.

## What happens

* **Sign-in** - the hop's code goes to `/v1/auth/web/handoff` on the session host, the accounts server under a name on the page's own site. It sets an HttpOnly cookie. The page holds an access token and this tab's `uv_key` in memory, and no refresh token anywhere.
* **A new tab or a reload** - `restoreSession` asks the cookie, with no key, so the tab reads and typing offers **Sign in to type**. A page link waits for that answer before it leaves for accounts.
* **Sign-out** - ends the session and tells the other tabs. If accounts does not hear it, a `treehouse.signout-owed.v1` mark in `localStorage` keeps a reload from signing back in and sends it again.
* **Another tab** - a sign-in or sign-out arrives on a `BroadcastChannel`. A tab also asks again when it is next looked at.
* **One refresher** - the cookie's secret works once, so every spend runs under the `treehouse.session` Web Lock. Accounts also allows the spent secret 30 seconds, for a reload that lost its reply.
* **No session host** - an accounts that answers 403 or 404, or does not answer, leaves a sign-in that one window holds, as before.
