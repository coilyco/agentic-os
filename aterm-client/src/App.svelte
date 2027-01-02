<script lang="ts">
  import { toggleUtc, UTC_CSS } from "./lib/utc-times.js";
  import { IN_APP } from "./lib/build";
  import { RELOAD_EVENT, reloadHere } from "./lib/reload";
  import { isReloadKey } from "./lib/reload-key";
  import Attention from "./components/Attention.svelte";
  import BuildStamp from "./components/BuildStamp.svelte";
  import FeedbackSheet from "./components/FeedbackSheet.svelte";
  import LinkBanner from "./components/LinkBanner.svelte";
  import Sidebar from "./components/Sidebar.svelte";
  import Vine from "./components/Vine.svelte";
  import { spotSeed } from "./lib/vine";
  import SeatToast from "./components/SeatToast.svelte";
  import SeatMenu from "./components/SeatMenu.svelte";
  import ShareSheet from "./components/ShareSheet.svelte";
  import NoticeStack from "./components/NoticeStack.svelte";
  import PageReader from "./components/PageReader.svelte";
  import HostedPageReader from "./components/HostedPageReader.svelte";
  import PageWait from "./components/PageWait.svelte";
  import ApprovalPrompt from "./components/ApprovalPrompt.svelte";
  import OperatorLogins from "./components/OperatorLogins.svelte";
  import OpenAtLoginAsk from "./components/OpenAtLoginAsk.svelte";
  import CrashReportsAsk from "./components/CrashReportsAsk.svelte";
  import { app, sessionById, startRoles, viewUp, waitingSeats, selectedHost } from "./lib/app.svelte";
  import { pageFromLocation, pageId, pagePath } from "./lib/page-link";
  import { pageWait } from "./lib/push.svelte";
  import { androidBack, closeNewest, overlayUp } from "./lib/back.svelte";
  import { approvals, currentApproval } from "./lib/approvals.svelte";
  import { roleFor } from "./lib/sessions";
  import HostPanel from "./panels/HostPanel.svelte";
  import LaunchPanel from "./panels/LaunchPanel.svelte";
  import ConfigurationPanel from "./panels/ConfigurationPanel.svelte";
  import LinearPanel from "./panels/LinearPanel.svelte";
  import NotificationsPanel from "./panels/NotificationsPanel.svelte";
  import SettingsPanel from "./panels/SettingsPanel.svelte";
  import SessionPanel from "./panels/SessionPanel.svelte";

  const session = $derived(sessionById(app.selectedSession));
  const role = $derived(session ? roleFor(session, app.roles) : startRoles().find((candidate) => candidate.slug === app.selectedRole));
  const waiting = $derived(waitingSeats());
  // A seat on screen draws the link banner itself, between its two full-height sidebars.
  const seatShown = $derived(!app.settingsOpen && !app.configurationOpen && !app.linearOpen && !app.notificationsOpen && !!role && !!session && session.state !== "failed");
  // The page on screen, or on its way, which the address and the tab name (COI-5509).
  const shownPage = $derived(pageId(app.hostedPages.open?.page ?? app.pageOpen ?? pageWait.page));
  const pageTitle = $derived.by(() => {
    const open = app.hostedPages.open;
    if (open) return app.hostedPages.list.find((each) => each.page === open.page)?.title ?? open.title;
    return shownPage && app.pageOpen ? app.artifacts[app.pageOpen]?.title : undefined;
  });
  $effect(() => {
    document.querySelector('meta[property="og:title"]')?.setAttribute("content", pageTitle || "Treehouse");
  });

  // Null until a page shows, so the address a launch names is read before anything rewrites it.
  let addressed: string | null = null;
  $effect(() => {
    if (IN_APP || shownPage === addressed) return;
    addressed = shownPage;
    history.replaceState(history.state, "", (shownPage ? pagePath(import.meta.env.BASE_URL, shownPage) : import.meta.env.BASE_URL) + location.hash);
  });
  // A step through history can land on an entry that names another page, or one now closed.
  $effect(() => {
    const restate = () => {
      if (IN_APP) return;
      if (shownPage) history.replaceState(history.state, "", pagePath(import.meta.env.BASE_URL, shownPage) + location.hash);
      else if (pageFromLocation("", location.pathname)) history.replaceState(history.state, "", import.meta.env.BASE_URL + location.hash);
    };
    window.addEventListener("popstate", restate);
    return () => window.removeEventListener("popstate", restate);
  });

  // The title is what the Windows alt-tab switcher shows, so it names who is waiting. An open
  // page names itself instead, for its tab and bookmarks.
  $effect(() => {
    const first = waiting[0];
    const title = first ? `(${waiting.length}) ${first.identity} ${first.kind === "asking" ? "asking" : first.kind === "opened" ? "opened a page" : "left a page"} // Treehouse` : "Treehouse";
    document.title = pageTitle || title;
    const badge = navigator as Navigator & { setAppBadge?: (count: number) => Promise<void>; clearAppBadge?: () => Promise<void> };
    if (waiting.length) void badge.setAppBadge?.(waiting.length).catch(() => {});
    else void badge.clearAppBadge?.().catch(() => {});
  });

  const holdBack = androidBack(() => {
    if (!closeNewest()) viewUp()?.();
  });
  $effect(() => void holdBack?.(overlayUp() || viewUp() !== null));

  const labelledBy = $derived(
    session ? `tab-session-${session.id}` : role ? `tab-role-${role.slug}` : app.selectedHostId ? `tab-host-${app.selectedHostId}` : undefined,
  );

  // The app window has no browser reload, so it answers the key and the native menu itself.
  $effect(() => {
    const key = (event: KeyboardEvent) => {
      if (!IN_APP || !isReloadKey(event)) return;
      event.preventDefault();
      reloadHere();
    };
    // Marked handled, so a menu can tell a live client from one that never loaded.
    const asked = (event: Event) => {
      event.preventDefault();
      reloadHere();
    };
    window.addEventListener("keydown", key, true);
    window.addEventListener(RELOAD_EVENT, asked);
    return () => {
      window.removeEventListener("keydown", key, true);
      window.removeEventListener(RELOAD_EVENT, asked);
    };
  });
  // The one copy of the local-time rules, which a page frame carries too.
  const utcStyle = `<style>${UTC_CSS}</style>`;
</script>

<svelte:document onclick={toggleUtc} />
<svelte:head>{@html utcStyle}</svelte:head>

<Attention />
<BuildStamp />
<!-- Names the seat a keyboard page lands on, since the move itself says nothing (COI-3946). -->
<p class="visually-hidden" role="status" aria-live="polite">{app.paged}</p>
<PageReader />
<HostedPageReader />
<PageWait />
<OperatorLogins />
<ApprovalPrompt />
<FeedbackSheet />
<SeatMenu />
<ShareSheet />
<!-- The page behind the reader is inert, so Tab out of the sandboxed frame has nowhere to go but back into the reader. -->
<!-- Above the shell, not inside it, so the seat menu that drops over the page cannot cover it. -->
<div class="frame">
<div class="shell" class:covered={pageWait.page !== null} class:resting={!app.selectedSession && !app.selectedRole && !app.settingsOpen && !app.configurationOpen && !app.linearOpen && !app.notificationsOpen} inert={pageWait.page !== null || app.pageOpen !== null || app.hostedPages.open !== null || (approvals.list.length > 0 && currentApproval(Date.now()) !== null)}>
  <Sidebar />
  <Vine seed={spotSeed(1)} />
  <main>
    <!-- Every notice, persistent or popup, lives in the canopy band at the top of this column on every view, never over a text entry (COI-5263, COI-5213). -->
    {#if !seatShown}<LinkBanner />{/if}
    {#if !(seatShown && app.connection && app.noticeInBand)}<NoticeStack />{/if}
    <!-- After the stack, so a popup drops over the page below it and not over the cards. -->
    <SeatToast />
    <OpenAtLoginAsk />
    <CrashReportsAsk />
    <div id="main-panel" class="panel-root" class:clear-bottom={app.settingsOpen || app.configurationOpen || app.linearOpen || app.notificationsOpen || !(role && session && session.state !== "failed")} role="tabpanel" aria-labelledby={labelledBy} aria-label={selectedHost()?.label}>
    {#if app.settingsOpen}
      <SettingsPanel />
    {:else if app.configurationOpen}
      <ConfigurationPanel />
    {:else if app.linearOpen}
      <LinearPanel />
    {:else if app.notificationsOpen}
      <NotificationsPanel />
    {:else if role && session && session.state !== "failed"}
      {#key session.id}
        <SessionPanel {role} {session} />
      {/key}
    {:else if role}
      <LaunchPanel {role} />
    {:else}
      <HostPanel />
    {/if}
    </div>
  </main>
</div>
</div>

<style>
  /* viewport-fit=cover draws under the status bar, the cutout and the Android nav buttons, so the shell keeps clear of them (COI-2817). */
  .frame { height: 100%; display: flex; flex-direction: column; }
  /* A page opening from its address shows only its own loading screen (COI-6366). */
  .shell.covered { visibility: hidden; }
  .shell { flex: 1; min-height: 0; display: flex; padding: var(--top-clear) var(--safe-right) 0 var(--safe-left); }
  main { flex: 1; min-width: 0; display: flex; flex-direction: column; overflow: auto; }
  /* A seat with its rail runs to the window's top, so both sidebars are full height (COI-4717). */
  main:has(:global(nav.rail)) { margin-top: calc(-1 * var(--top-clear)); }
  .panel-root { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  /* A seat's panel clears the bottom itself, through the tab strip it reserves. The list and launch screens have no strip. */
  .panel-root.clear-bottom { padding-bottom: var(--bottom-clear); }
  @media (max-width: 720px) {
    .shell { flex-direction: column; }
    /* The seat overview is where the app rests, so a phone shows it first and the hosts, roles and switches under it (COI-3518). */
    /* A locked or faulted host's own page goes first too, so the menu never pushes it off (COI-4027). */
    .shell.resting { overflow-y: auto; }
    .shell.resting main { order: -1; flex: none; overflow: visible; }
    /* The menu under it clears the gesture bar, so the list does not clear it a second time mid-page. */
    .shell.resting .panel-root.clear-bottom { padding-bottom: 0; }
    /* A phone on its side keeps the row, with the sidebar as a rail. */
    .shell:has(:global(.sidebar[data-mode="reading"])) { flex-direction: row; }
  }
</style>
