<script lang="ts" module>
  export type { SideTab } from "../lib/side-tab";
</script>

<script lang="ts">
  import { backCloses } from "../lib/back.svelte";
  import BrowserPane from "./BrowserPane.svelte";
  import MediaViewer from "./MediaViewer.svelte";
  import TerminalPane from "./TerminalPane.svelte";
  import SeatDocs from "./SeatDocs.svelte";
  import ViewsPanel from "./ViewsPanel.svelte";
  import { onMount, tick, untrack, type Snippet } from "svelte";
  import { app, closeTerminal, layout, markMediaSeen, mediaOf, unseenMedia, viewsFor } from "../lib/app.svelte";
  import type { Session } from "../lib/protocol";
  import { escapeAnswered, escapeHides } from "../lib/sheet";
  import { focusSidebarButton } from "../lib/seat-sidebar.svelte";
  import { panelTabs, type SideTab } from "../lib/side-tab";
  import { terminalFor } from "../lib/terminals";

  let {
    session,
    accent,
    tab = $bindable("views"),
    open = $bindable(false),
    onpick,
    onclose,
    focusFile = null,
    focusPage = null,
    onpopout,
    onclosepreview,
    question,
    actions,
    onfind,
    seatRows,
    rail = false,
    slide = false,
  }: {
    session: Session;
    accent: string;
    tab?: SideTab;
    /** Below the split breakpoint the panel is a bottom sheet, and this is whether it is raised. */
    open?: boolean;
    /** Fires for a tab a person picked, never for the one the role opened on. */
    onpick?: (tab: SideTab) => void;
    /** Beside the seat, closes the panel. A sheet is put away with `open` instead (COI-3820). */
    onclose?: () => void;
    /** A file the seat asked to put in front of Kai. The Files tab shows it (COI-3895). */
    focusFile?: { id: string; n: number } | null;
    /** A page the seat asked to bring up. The Views tab docks it (COI-3905). */
    focusPage?: { id: string; n: number } | null;
    /** Opens a file in the viewer over the seat. */
    onpopout?: (id: string) => void;
    /** Put the file preview away, leaving the panel as it was before the file came up (COI-4718). */
    onclosepreview: () => void;
    /** A seat's question, pinned above the tab content so a file stays in view under it (COI-3865). */
    question?: Snippet;
    /** The seat's own Find and More, in the picker's row (COI-4088, COI-4717). */
    actions?: Snippet;
    /** Find and every seat action, flat in a phone's view menu, which is all its header holds. */
    onfind?: () => void;
    seatRows?: Snippet<[() => void]>;
    /** An icon rail beside the panel picks the view and holds Find and More, so the head only names it. */
    rail?: boolean;
    /** The person just opened it, so it slides in. A panel that was already open does not. */
    slide?: boolean;
  } = $props();

  // Tracks the stylesheet's own breakpoint, so the sheet's controls exist exactly when the sheet does.
  // Read at once: a hidden phone sheet must not start the shell its tab would show.
  let narrow = $state(typeof matchMedia === "function" && matchMedia("(max-width: 1000px)").matches);
  onMount(() => {
    const query = matchMedia("(max-width: 1000px)");
    const read = () => (narrow = query.matches);
    read();
    query.addEventListener("change", read);
    return () => query.removeEventListener("change", read);
  });

  function pick(id: SideTab): void {
    tab = id;
    onpick?.(id);
  }

  // A phone on its side lays the panel beside the rail rather than under the bar.
  const reading = $derived(layout.reading && narrow);

  // A shell starts when its pane mounts, so it waits for the sheet to be raised once (COI-4473).
  let shown = $state(false);
  $effect(() => {
    if (!narrow || open) shown = true;
  });

  // One button picks what the sidebar shows, never a row of tabs (COI-3865, COI-4144).
  let menuOpen = $state(false);

  function hide(): void {
    open = false;
    void tick().then(focusSidebarButton);
  }

  function escape(event: KeyboardEvent): void {
    if (event.key !== "Escape" || event.defaultPrevented) return;
    // A question that cannot be cancelled keeps its Escape, and the panel stays.
    if ((event.target as HTMLElement).closest(".question")) return;
    const inStrip = (event.target as HTMLElement).closest(".head") !== null;
    if (!narrow && onclose && escapeAnswered(tab, inStrip)) {
      event.preventDefault();
      onclose();
      return;
    }
    if (!escapeHides(narrow, open, tab, inStrip)) return;
    event.preventDefault();
    hide();
  }

  const viewCount = $derived(viewsFor(session.id).length);
  const browserLive = $derived(app.browsers[session.id]?.state === "live");
  const shellLive = $derived(terminalFor(app.terminals, session.id)?.exit === null);
  const files = $derived(app.connection?.media ? mediaOf(session.id) : []);

  function choose(id: SideTab): void {
    menuOpen = false;
    pick(id);
    void tick().then(() => document.getElementById("side-switch")?.focus());
  }

  /** A phone menu item that acts on something other than which view shows. */
  function act(run: () => void): void {
    menuOpen = false;
    run();
  }

  // Ending the shell replaces the pane, so focus returns to the menu's button.
  function endShell(): void {
    closeTerminal(session.id);
    void tick().then(() => document.getElementById("side-switch")?.focus());
  }

  // Another seat starts with the menu put away.
  const seatId = $derived(session.id);
  $effect(() => {
    void seatId;
    menuOpen = false;
  });

  function toggleMenu(): void {
    menuOpen = !menuOpen;
    if (menuOpen) void tick().then(() => document.getElementById(`side-item-${tab}`)?.focus());
  }

  function menuKeys(event: KeyboardEvent): void {
    // A row that answered the key itself, as the view picker does, keeps it.
    if (event.defaultPrevented) return;
    const items = [...(event.currentTarget as HTMLElement).querySelectorAll<HTMLElement>("button:not(:disabled)")];
    const at = items.indexOf(document.activeElement as HTMLElement);
    if (event.key === "Escape") {
      event.preventDefault();
      menuOpen = false;
      document.getElementById("side-switch")?.focus();
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const step = event.key === "ArrowDown" ? 1 : -1;
      items[(at + step + items.length) % items.length]?.focus();
    } else if (event.key === "Home" || event.key === "End") {
      event.preventDefault();
      items[event.key === "Home" ? 0 : items.length - 1]?.focus();
    }
  }

  // Tab walks the rows, so the menu goes only once focus has left it.
  function menuLeft(event: FocusEvent): void {
    const to = event.relatedTarget as HTMLElement | null;
    if (to && !to.closest(".switch")) menuOpen = false;
  }

  // A tap anywhere else puts the menu away, as a native select does.
  $effect(() => {
    if (!menuOpen) return;
    const away = (event: PointerEvent) => {
      if (!(event.target as HTMLElement).closest?.(".switch")) menuOpen = false;
    };
    document.addEventListener("pointerdown", away);
    return () => document.removeEventListener("pointerdown", away);
  });
  const unseenFiles = $derived(unseenMedia(session.id));
  const tabs = $derived(panelTabs({ files: files.length, docs: app.connection?.seatFiles !== undefined, unseen: unseenFiles, views: viewCount, browserLive, shellLive, current: tab }));
  const current = $derived(tabs.find((each) => each.id === tab) ?? tabs[0]!);
</script>

<!-- Escape is heard here only because the keys it answers come from controls inside this panel. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<aside
  class="panel bark"
  use:backCloses={narrow && open && hide}
  data-open={open}
  data-reading={reading}
  data-rail={rail}
  data-slide={slide}
  aria-label={`${session.identity}'s ${files.length ? "files, " : ""}views, browser, and terminal`}
  onkeydown={escape}
>
  {#if question}
    <div class="question">{@render question()}</div>
  {/if}
  <div class="head">
    {#if rail}
      <h2 id="side-title" class="title" tabindex="-1">{current.label}{#if current.badge}<span class="badge" data-live={current.badge === "live"}>{current.badge}</span>{/if}</h2>
    {:else}
    <div class="switch">
      <button type="button" id="side-switch" class="switch-button" aria-expanded={menuOpen} aria-controls="side-menu" aria-label={`${current.label}${current.badge ? `, ${current.badge}` : ""}. Switch the side panel's view, and seat options`} onclick={toggleMenu}>
        {current.label}
        {#if current.badge}<span class="badge" data-live={current.badge === "live"}><span class="word">{current.badge}</span></span>{/if}
        <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M4 6l4 4 4-4" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
      </button>
      {#if menuOpen}
        <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
        <div id="side-menu" class="menu" use:backCloses={() => (menuOpen = false)} role="group" aria-label="Sidebar menu" onkeydown={menuKeys} onfocusout={menuLeft}>
          <div class="views" role="menu" aria-label="Side panel views">
            {#each tabs as each (each.id)}
              <button type="button" role="menuitemradio" id={`side-item-${each.id}`} aria-checked={tab === each.id} onclick={() => choose(each.id)}>
                <span>{each.label}</span>
                {#if each.badge}<span class="badge" data-live={each.badge === "live"}>{each.badge}</span>{/if}
              </button>
            {/each}
          </div>
          {#if narrow}
            <div class="rule" role="separator"></div>
            <button type="button" onclick={() => act(() => onfind?.())}>Find in output</button>
            {@render seatRows?.(() => (menuOpen = false))}
            <div class="rule" role="separator"></div>
            {#if tab === "terminal" && shellLive}
              <button type="button" onclick={() => act(endShell)}>End the shell</button>
            {/if}
            <!-- The seat bar's button closes it too, but an alert can cover the bar. -->
            <button type="button" onclick={() => act(hide)}>Close the sidebar</button>
          {/if}
        </div>
      {/if}
    </div>
    {/if}
    {#if actions}{@render actions()}{/if}
    {#if rail || (!narrow && onclose)}
      <button type="button" class="hide" aria-label="Close the side panel" title="Close the side panel (Esc)" aria-controls="side-panel" aria-keyshortcuts="Escape" onclick={() => (narrow ? hide() : onclose?.())}>
        <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" /></svg>
      </button>
    {/if}
  </div>
  <div id="side-panel" class="content" data-tab={tab} role="region" aria-label={current.label} tabindex="-1">
    {#if tab === "files"}
      {#if app.connection?.media}
        <MediaViewer docked channel={app.connection.media} items={files} seat={session.identity} label={`Files ${session.identity} shared`} focus={focusFile} sheet={narrow} onclose={onclosepreview} onseen={() => markMediaSeen(session.id)} {onpopout} />
      {:else}
        <p class="empty">This host does not share files.</p>
      {/if}
    {:else if tab === "docs"}
      {#if app.connection?.seatFiles}
        {#key session.id}<SeatDocs channel={app.connection.seatFiles} sessionId={session.id} identity={session.identity} host={app.hosts.find((each) => each.id === app.attachedHostId)?.label ?? "this host"} unlocked={app.typing.allowed} />{/key}
      {:else}
        <p class="empty">This host cannot show a seat's files yet.</p>
      {/if}
    {:else if tab === "views"}
      <ViewsPanel {session} focus={focusPage} />
    {:else if tab === "browser"}
      <BrowserPane {session} />
    {:else if shown}
      <TerminalPane {session} {accent} />
    {/if}
  </div>
</aside>

<style>
  .panel { --ground: var(--frame); background-color: var(--ground); display: flex; flex-direction: column; min-height: 0; min-width: 0; border-left: 1px solid var(--line); }
  /* The shell in here is wall too. Dark only: seven light inks drop under AA on --frame (COI-4782). */
  :global(:root:not([data-theme="light"])) .panel { --terminal: var(--frame); --terminal-veil: color-mix(in srgb, var(--frame) 87%, transparent); --ansi-black: var(--frame); }
  /* The rule is the row's, edge to edge under the picker and the close button, for every section the picker opens (COI-4152). */
  .head { position: relative; display: flex; align-items: flex-end; box-shadow: inset 0 -2px 0 var(--brand); }
  .switch { position: relative; flex: 1; min-width: 0; display: flex; padding: 8px 8px 0; }
  .title { flex: 1; min-width: 0; min-height: 48px; margin: 0; padding: 0 16px; display: flex; align-items: center; gap: 8px; font: 600 15px var(--font-display); }
  .title:focus-visible { outline: 2px solid var(--brand); outline-offset: -2px; }
  .switch-button { min-height: 40px; padding: 0 9px; border: none; border-bottom: 2px solid transparent; background: transparent; color: var(--text); font-family: var(--font-display); font-weight: 600; font-size: 15px; display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
  .switch-button:focus-visible, .menu button:focus-visible { outline: 2px solid var(--brand); outline-offset: -2px; }
  /* Under the sidebar's button at the top right, and it scrolls when a short phone cannot hold it. */
  .menu { position: absolute; z-index: 8; top: calc(100% + 4px); right: 8px; box-sizing: border-box; width: min(260px, calc(100% - 16px)); max-height: calc(100dvh - var(--sheet-top, 72px) - 56px - var(--bottom-clear)); overflow-y: auto; overscroll-behavior: contain; padding: 4px; border-radius: 10px; border: 1px solid var(--control-line); background: var(--raised); box-shadow: 0 8px 24px rgb(0 0 0 / 0.4); display: flex; flex-direction: column; }
  .menu > :global(*), .views { flex: none; }
  .views { display: flex; flex-direction: column; }
  .menu button { min-height: 44px; padding: 0 12px; border: none; border-radius: 8px; background: transparent; color: var(--text-soft); font: 600 15px var(--font-display); display: flex; align-items: center; justify-content: space-between; gap: 12px; text-align: left; }
  .menu button:hover { background: color-mix(in srgb, var(--brand) 10%, transparent); }
  .menu .rule { flex: none; height: 1px; margin: 4px 8px; background: var(--line); }
  .menu button[aria-checked="true"] { color: var(--text); box-shadow: inset 3px 0 0 var(--brand); }
  .panel:has(.question) .content { min-height: 160px; }
  .badge { font-family: var(--font-body); font-weight: 600; font-size: 11px; padding: 1px 7px; border-radius: 999px; background: var(--line); color: var(--text-soft); }
  .badge[data-live="true"] { background: color-mix(in srgb, var(--ok) 20%, transparent); color: var(--ok); }
  /* "live" is a dot, still in the accessible name. */
  .switch-button .badge[data-live="true"] { width: 8px; height: 8px; padding: 0; background: var(--ok); position: relative; }
  .switch-button .badge[data-live="true"] .word { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .hide { flex: none; align-self: center; width: 44px; min-height: 44px; display: grid; place-items: center; border: none; background: transparent; color: var(--text-soft); }
  .hide:hover { color: var(--text); }
  .hide:focus-visible { outline: 2px solid var(--brand); outline-offset: -2px; }
  .content { flex: 1; min-height: 0; overflow-y: auto; padding: 16px; display: flex; flex-direction: column; }
  .content[data-tab="terminal"] { padding: 0; overflow: hidden; }
  /* Grows with the question up to the whole panel, and the tab below keeps what is left. */
  .question { flex: 0 1 auto; min-height: 0; max-height: 100%; overflow-y: auto; padding: 12px 0; border-bottom: 1px solid var(--line); }
  .question :global(.card) { margin: 0 12px; }
  .content[data-tab="files"] { overflow: hidden; padding-top: 0; padding-bottom: 0; }
  .empty { margin: 0; font: 400 15px/1.5 var(--font-body); color: var(--text-soft); }
  /* Below the split the sidebar is a sheet over the seat, out of sight until the one button at the top right raises it (COI-4088).
     Fixed to the window, since the shell's own sidebar and header can leave the page body too short to read a sheet in. */
  @media (max-width: 1000px) {
    .switch { padding: 0; }
    .switch-button { min-height: 44px; }
    .panel { position: fixed; left: var(--safe-left); right: var(--safe-right); top: var(--sheet-top, 72px); bottom: 0; z-index: 5; padding-bottom: var(--bottom-clear); border-left: none; border-top: 1px solid var(--line); background: var(--ground); }
    .panel[data-open="false"] { display: none; }
    .head { height: 44px; flex: none; }
    .title { min-height: 44px; }
    /* The shell's own row only says whose it is and ends it, both in the view menu. A ! line keeps its label. */
    .panel[data-rail="false"] .content :global(.pane > .bar:not(:has(.bang))) { display: none; }
    /* Beside a rail the sheet is a drawer from the rail's edge, the whole height, over the seat. */
    .panel[data-rail="true"] { position: absolute; left: auto; right: 0; top: 0; bottom: 0; width: min(440px, 100%); border-top: none; border-left: 1px solid var(--line); box-shadow: -8px 0 24px rgb(0 0 0 / 0.4); }
    /* A phone on its side: the panel covers the seat beside the 52px rail (COI-3741). */
    .panel[data-reading="true"] { left: auto; right: 0; top: var(--top-clear); width: calc(100vw - 52px - var(--safe-left)); padding-right: var(--safe-right); border-top: none; border-left: 1px solid var(--line); }
  }
  /* Below the split: a sheet rises and sinks, a drawer comes in from its edge. */
  @media (max-width: 1000px) {
    .panel[data-rail="false"] { animation: sheet-up 240ms var(--ease-arrive); }
    .panel[data-rail="true"], .panel[data-reading="true"] { animation: edge-in 200ms var(--ease-arrive); }
    /* Older engines drop the whole line and shut at once. */
    .panel[data-rail="false"][data-reading="false"][data-open="false"] { translate: 0 100%; transition: translate 180ms cubic-bezier(0.4, 0, 1, 1), display 180ms allow-discrete; }
  }
  .menu { transform-origin: top right; animation: pop-in 150ms var(--ease-arrive); }
  /* Out from under the rail, which never moves. */
  @media (prefers-reduced-motion: no-preference) {
    .panel[data-slide="true"] { animation: slide-out 180ms ease-out; }
  }
  @keyframes slide-out { from { transform: translateX(24px); opacity: 0; } }
</style>
