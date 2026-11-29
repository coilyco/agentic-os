<script lang="ts" module>
  export type { SideTab } from "../lib/side-tab";
</script>

<script lang="ts">
  import BrowserPane from "./BrowserPane.svelte";
  import MediaViewer from "./MediaViewer.svelte";
  import MessagesPanel from "./MessagesPanel.svelte";
  import TerminalPane from "./TerminalPane.svelte";
  import ViewsPanel from "./ViewsPanel.svelte";
  import SeatPanel from "./SeatPanel.svelte";
  import { onMount, tick, untrack, type Snippet } from "svelte";
  import { app, layout, markMediaSeen, mediaOf, unseenMedia, viewsFor } from "../lib/app.svelte";
  import type { PeerMessage, Session } from "../lib/protocol";
  import { escapeAnswered, escapeHides, openAfterPick } from "../lib/sheet";
  import type { SideTab } from "../lib/side-tab";
  import { terminalFor } from "../lib/terminals";
  import { tablistKeys } from "../lib/tabs";

  let {
    session,
    messages,
    selfRole,
    colorOf,
    accent,
    tab = $bindable("messages"),
    open = $bindable(false),
    onpick,
    onclose,
    focusMessage = null,
    focusFile = null,
    focusPage = null,
    onpopout,
    question,
    onfind = () => {},
    findChord = "",
  }: {
    session: Session;
    messages: PeerMessage[];
    selfRole: string;
    colorOf: (role: string) => string;
    accent: string;
    tab?: SideTab;
    /** Below the split breakpoint the panel is a bottom sheet, and this is whether it is raised. */
    open?: boolean;
    /** Fires for a tab a person picked, never for the one the role opened on. */
    onpick?: (tab: SideTab) => void;
    /** Beside the seat, closes the panel. A sheet is put away with `open` instead (COI-3820). */
    onclose?: () => void;
    /** A message the transcript pointed at. The Messages tab opens it. */
    focusMessage?: { id: string; n: number } | null;
    /** A file the seat asked to put in front of Kai. The Files tab shows it (COI-3895). */
    focusFile?: { id: string; n: number } | null;
    /** A page the seat asked to bring up. The Views tab docks it (COI-3905). */
    focusPage?: { id: string; n: number } | null;
    /** Opens a file in the viewer over the seat. */
    onpopout?: (id: string) => void;
    /** A seat's question, pinned above the tab content so a file stays in view under it (COI-3865). */
    question?: Snippet;
    /** Find in the seat's output, offered from the Seat tab. */
    onfind?: () => void;
    findChord?: string;
  } = $props();

  // Tracks the stylesheet's own breakpoint, so the sheet's controls exist exactly when the sheet does.
  let narrow = $state(false);
  onMount(() => {
    const query = matchMedia("(max-width: 1000px)");
    const read = () => (narrow = query.matches);
    read();
    query.addEventListener("change", read);
    return () => query.removeEventListener("change", read);
  });

  function pick(id: SideTab): void {
    open = openAfterPick(narrow, open, tab, id);
    tab = id;
    onpick?.(id);
  }

  // A phone on its side has no strip: the panel is out of sight until one small button raises it.
  const reading = $derived(layout.reading && narrow);

  // The strip folds into one menu button when its tabs would overflow, and opens again when they fit (COI-3865).
  let folded = $state(false);
  let menuOpen = $state(false);
  let headEl = $state<HTMLDivElement>();
  let measureEl = $state<HTMLDivElement>();
  const switchId = () => (folded ? "side-switch" : `side-tab-${tab}`);

  function hide(): void {
    open = false;
    void tick().then(() => document.getElementById(reading ? "side-reveal" : switchId())?.focus());
  }

  function reveal(): void {
    open = true;
    void tick().then(() => document.getElementById(switchId())?.focus());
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

  // The strip stays laid out while folded, out of sight at its own width, so what it needs is
  // always measurable and a layout mid-change can never leave it folded.
  function fit(): void {
    if (!headEl || !measureEl) return;
    const close = headEl.querySelector<HTMLElement>(".hide")?.offsetWidth ?? 0;
    const next = measureEl.scrollWidth > headEl.clientWidth - close + 0.5;
    if (next !== folded) {
      folded = next;
      if (!next) menuOpen = false;
    }
  }
  $effect(() => {
    const observed = [headEl, measureEl].filter((each): each is HTMLDivElement => !!each);
    if (observed.length < 2 || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(fit);
    for (const each of observed) observer.observe(each);
    void document.fonts?.ready.then(fit);
    return () => observer.disconnect();
  });
  $effect(() => {
    void tabs.length;
    void open;
    void tick().then(fit);
  });

  function choose(id: SideTab): void {
    menuOpen = false;
    pick(id);
    void tick().then(() => document.getElementById("side-switch")?.focus());
  }

  function toggleMenu(): void {
    menuOpen = !menuOpen;
    if (menuOpen) void tick().then(() => document.getElementById(`side-item-${tab}`)?.focus());
  }

  function menuKeys(event: KeyboardEvent): void {
    const items = [...(event.currentTarget as HTMLElement).querySelectorAll<HTMLElement>("[role='menuitemradio']")];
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
    } else if (event.key === "Tab") menuOpen = false;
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
  const tabs = $derived([
    { id: "messages" as const, label: "Messages", badge: messages.length ? String(messages.length) : "" },
    // Only a seat that shared something has the tab, so a phone's strip keeps its four (COI-3865 makes the strip a dropdown).
    ...(files.length > 0 || tab === "files" ? [{ id: "files" as const, label: "Files", badge: unseenFiles ? String(unseenFiles) : "" }] : []),
    { id: "views" as const, label: "Views", badge: viewCount ? String(viewCount) : "" },
    { id: "browser" as const, label: "Browser", badge: browserLive ? "live" : "" },
    { id: "terminal" as const, label: "Terminal", badge: shellLive ? "live" : "" },
    // A gear rather than a word, so the Seat tab costs the strip one icon and four tabs still fit without folding.
    { id: "seat" as const, label: "Seat", badge: "", icon: true },
  ]);
</script>

{#snippet gear()}
  <svg viewBox="0 0 16 16" width="18" height="18" aria-hidden="true"><circle cx="8" cy="8" r="2.2" fill="none" stroke="currentColor" stroke-width="1.5" /><path d="M8 1.5v2M8 12.5v2M1.5 8h2M12.5 8h2M3.4 3.4l1.4 1.4M11.2 11.2l1.4 1.4M3.4 12.6l1.4-1.4M11.2 4.8l1.4-1.4" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" /></svg>
{/snippet}

<!-- Escape is heard here only because the keys it answers come from controls inside this panel. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<aside
  class="panel"
  data-open={open}
  data-reading={reading}
  aria-label={`${session.identity}'s ${files.length ? "messages, files" : "messages"}, views, browser, terminal, and seat settings`}
  onkeydown={escape}
>
  {#if question}
    <div class="question">{@render question()}</div>
  {/if}
  {#if reading && !open}
    <button type="button" id="side-reveal" class="reveal" aria-label={`Open the side panel, ${messages.length} messages`} aria-controls="side-panel" aria-expanded="false" onclick={reveal}>
      <svg viewBox="0 0 16 16" width="18" height="18" aria-hidden="true"><rect x="2" y="3" width="12" height="10" rx="1.5" fill="none" stroke="currentColor" stroke-width="1.5" /><path d="M10 3v10" stroke="currentColor" stroke-width="1.5" /></svg>
    </button>
  {/if}
  <div class="head" bind:this={headEl}>
    <div class="tabs measure" bind:this={measureEl} aria-hidden="true">
      {#each tabs as each (each.id)}
        <span class="tab-copy">{#if "icon" in each}{@render gear()}{:else}{each.label}{/if}{#if each.badge}<span class="badge" data-live={each.badge === "live"}><span class="word">{each.badge}</span></span>{/if}</span>
      {/each}
    </div>
    {#if folded}
      {@const current = tabs.find((each) => each.id === tab) ?? tabs[0]!}
      <div class="switch">
        <button type="button" id="side-switch" class="switch-button" aria-haspopup="menu" aria-expanded={menuOpen} aria-controls="side-menu" aria-label={`${current.label}${current.badge ? `, ${current.badge}` : ""}. Switch the side panel's view`} onclick={toggleMenu}>
          {current.label}
          {#if current.badge}<span class="badge" data-live={current.badge === "live"}><span class="word">{current.badge}</span></span>{/if}
          <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M4 6l4 4 4-4" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
        </button>
        {#if menuOpen}
          <!-- svelte-ignore a11y_interactive_supports_focus -->
          <div id="side-menu" class="menu" role="menu" aria-label="Side panel views" data-up={narrow && !open} onkeydown={menuKeys}>
            {#each tabs as each (each.id)}
              <button type="button" role="menuitemradio" id={`side-item-${each.id}`} aria-checked={tab === each.id} tabindex="-1" onclick={() => choose(each.id)}>
                <span>{each.label}</span>
                {#if each.badge}<span class="badge" data-live={each.badge === "live"}>{each.badge}</span>{/if}
              </button>
            {/each}
          </div>
        {/if}
      </div>
    {:else}
    <div class="tabs" role="tablist" aria-orientation="horizontal" tabindex="-1" onkeydown={tablistKeys}>
      {#each tabs as each (each.id)}
        <button
          role="tab"
          type="button"
          id={`side-tab-${each.id}`}
          aria-selected={tab === each.id}
          aria-controls="side-panel"
          tabindex={tab === each.id ? 0 : -1}
          aria-label={"icon" in each ? "Seat settings" : undefined}
          title={"icon" in each ? "Seat settings" : undefined}
          onclick={() => pick(each.id)}
        >
          {#if "icon" in each}{@render gear()}{:else}{each.label}{/if}
          {#if each.badge}<span class="badge" data-live={each.badge === "live"}><span class="word">{each.badge}</span></span>{/if}
        </button>
      {/each}
    </div>
    {/if}
    {#if narrow && open}
      <button type="button" class="hide" aria-label="Close the side panel" title="Close the side panel" aria-controls="side-panel" onclick={hide}>
        <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" /></svg>
      </button>
    {:else if !narrow && onclose}
      <button type="button" class="hide" aria-label="Close the side panel" title="Close the side panel (Esc)" aria-controls="side-panel" aria-keyshortcuts="Escape" onclick={onclose}>
        <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" /></svg>
      </button>
    {/if}
  </div>
  <div id="side-panel" class="content" data-tab={tab} role="tabpanel" aria-labelledby={switchId()} tabindex="-1">
    {#if tab === "messages"}
      <MessagesPanel {messages} {selfRole} {colorOf} focus={focusMessage} />
    {:else if tab === "files"}
      {#if app.connection?.media}
        <MediaViewer docked channel={app.connection.media} items={files} seat={session.identity} label={`Files ${session.identity} shared`} focus={focusFile} onclose={() => {}} onseen={() => markMediaSeen(session.id)} {onpopout} />
      {:else}
        <p class="empty">This host does not share files.</p>
      {/if}
    {:else if tab === "views"}
      <ViewsPanel {session} focus={focusPage} />
    {:else if tab === "browser"}
      <BrowserPane {session} />
    {:else if tab === "seat"}
      <SeatPanel {session} {onfind} {findChord} />
    {:else}
      <TerminalPane {session} {accent} />
    {/if}
  </div>
</aside>

<style>
  .panel { display: flex; flex-direction: column; min-height: 0; min-width: 0; border-left: 1px solid var(--line); }
  .head { display: flex; align-items: flex-end; border-bottom: 1px solid var(--line); }
  .tabs { display: flex; flex: 1; min-width: 0; gap: 0; padding: 8px 8px 0; overflow-x: auto; }
  [role="tab"], .tab-copy { min-height: 40px; padding: 0 5px; border: none; border-bottom: 2px solid transparent; background: transparent; color: var(--muted); font-family: var(--font-display); font-weight: 600; font-size: 15px; display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
  [role="tab"][aria-selected="true"] { color: var(--text); border-bottom-color: var(--brand); }
  [role="tab"]:has(svg:only-child), .tab-copy:has(svg:only-child) { padding: 0 4px; }
  .head { position: relative; }
  .measure { position: absolute; left: 0; top: 0; visibility: hidden; pointer-events: none; width: max-content; overflow: visible; }
  .switch { position: relative; flex: 1; min-width: 0; display: flex; padding: 8px 8px 0; }
  .switch-button { min-height: 40px; padding: 0 9px; border: none; border-bottom: 2px solid var(--brand); background: transparent; color: var(--text); font-family: var(--font-display); font-weight: 600; font-size: 15px; display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
  .switch-button:focus-visible, .menu button:focus-visible { outline: 2px solid var(--brand); outline-offset: -2px; }
  .menu { position: absolute; z-index: 8; top: calc(100% + 4px); left: 8px; min-width: 200px; max-width: calc(100% - 16px); padding: 4px; border-radius: 10px; border: 1px solid var(--control-line); background: var(--raised); box-shadow: 0 8px 24px rgb(0 0 0 / 0.4); display: flex; flex-direction: column; }
  .menu[data-up="true"] { top: auto; bottom: calc(100% + 4px); }
  .menu button { min-height: 44px; padding: 0 12px; border: none; border-radius: 8px; background: transparent; color: var(--text-soft); font: 600 15px var(--font-display); display: flex; align-items: center; justify-content: space-between; gap: 12px; text-align: left; }
  .menu button:hover { background: color-mix(in srgb, var(--brand) 10%, transparent); }
  .menu button[aria-checked="true"] { color: var(--text); box-shadow: inset 3px 0 0 var(--brand); }
  .panel:has(.question) .content { min-height: 160px; }
  .badge { font-family: var(--font-body); font-weight: 600; font-size: 11px; padding: 1px 7px; border-radius: 999px; background: var(--line); color: var(--text-soft); }
  .badge[data-live="true"] { background: color-mix(in srgb, var(--ok) 20%, transparent); color: var(--ok); }
  /* A badge sits on its tab's corner instead of widening the strip, so four tabs always fit and only a fifth folds it (COI-3865). "live" is a dot, still in the accessible name. */
  [role="tab"], .tab-copy { position: relative; }
  [role="tab"] .badge, .tab-copy .badge { position: absolute; top: 1px; right: -2px; padding: 0 5px; font-size: 10px; line-height: 14px; }
  [role="tab"] .badge[data-live="true"], .tab-copy .badge[data-live="true"] { top: 5px; right: 1px; width: 8px; height: 8px; padding: 0; background: var(--ok); }
  [role="tab"] .badge[data-live="true"] .word, .tab-copy .badge[data-live="true"] .word { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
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
  @media (max-width: 480px) {
    .tabs { gap: 0; padding: 4px 4px 0; }
    [role="tab"], .tab-copy { padding: 0 6px; font-size: 14px; }
  }
  @media (max-width: 360px) {
    [role="tab"], .tab-copy { padding: 0 5px; font-size: 13px; }
  }
  /* A bottom sheet over the seat's terminal. Its tab strip always shows, and SessionPanel keeps that strip's height clear of the composer.
     Fixed to the window, since the shell's own sidebar and header can leave the page body too short to read a sheet in.
     The strip stays even with nothing to show: it is the only way to reach Messages, Views, Browser and Terminal. Its tabs are the full 44px strip, so the touch target is the strip. */
  @media (max-width: 1000px) {
    .tabs, .switch { padding: 0; }
    [role="tab"], .switch-button { min-height: 44px; }
    .panel { position: fixed; left: var(--safe-left); right: var(--safe-right); bottom: 0; z-index: 5; height: var(--strip); border-left: none; border-top: 1px solid var(--line); background: var(--ground); }
    .head { height: calc(var(--strip) - var(--bottom-clear)); flex: none; }
    .panel[data-open="false"] .content { display: none; }
    .panel[data-open="true"] { top: var(--sheet-top, 72px); height: auto; padding-bottom: var(--bottom-clear); }
    /* Reading mode, a phone on its side: no strip. One 44px button, inside the safe-area insets, raises the panel over the whole terminal beside the 52px rail, only while open (COI-3741). */
    .panel[data-reading="true"] { left: auto; right: 0; top: 0; bottom: 0; height: auto; width: calc(100vw - 52px - var(--safe-left)); padding-right: var(--safe-right); border-top: none; background: transparent; }
    .panel[data-reading="true"][data-open="false"] { width: 0; padding: 0; }
    .panel[data-reading="true"][data-open="false"] .head { display: none; }
    .panel[data-reading="true"][data-open="true"] { height: auto; border-left: 1px solid var(--line); background: var(--ground); }
    .panel[data-reading="true"][data-open="true"] .head { height: 44px; }
    .panel[data-reading="true"] .reveal { position: fixed; display: grid; place-items: center; top: max(4px, var(--safe-top)); right: max(4px, var(--safe-right)); width: 44px; height: 44px; padding: 0; border-radius: 8px; border: 1px solid var(--control-line); background: color-mix(in srgb, var(--ground) 82%, transparent); color: var(--text); }
    .reveal:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  }
</style>
