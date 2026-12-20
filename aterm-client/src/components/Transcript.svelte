<script lang="ts">
  import UtcText from "./UtcText.svelte";
  import { IN_APP } from "../lib/build";
  import { pullToReload, type Pull } from "../lib/pull-reload";
  import { reloadHere } from "../lib/reload";
  import { onDestroy, onMount, tick, untrack, type Snippet } from "svelte";
  import { fade } from "svelte/transition";
  import Direction from "./Direction.svelte";
  import EmptyCanopy from "./EmptyCanopy.svelte";
  import LinkPreviews from "./LinkPreviews.svelte";
  import PageLinkCards from "./PageLinkCards.svelte";
  import LinkRows from "./LinkRows.svelte";
  import Markdown from "./Markdown.svelte";
  import TranscriptSearch from "./TranscriptSearch.svelte";
  import { clearMatches, matchRanges, paintMatches } from "../lib/transcript-search";
  import { takeJump } from "../lib/search-jump.svelte";
  import SentImages from "./SentImages.svelte";
  import When from "./When.svelte";
  import TranscriptMedia from "./TranscriptMedia.svelte";
  import TranscriptPage from "./TranscriptPage.svelte";
  import InlineView from "./InlineView.svelte";
  import { pairViews } from "../lib/inline-views";
  import { showInline } from "../lib/inline-views.svelte";
  import Vine from "./Vine.svelte";
  import { replyAge } from "../lib/last-reply";
  import { openLink } from "../lib/link-notice.svelte";
  import { HUMAN, resolveSeat, seatParty, type Party } from "../lib/direction";
  import type { TranscriptChannel } from "../lib/protocol";
  import { linkTarget } from "../lib/terminal-extras";
  import { mergeItems, rowsFor, TranscriptRefused, type Level, type Row, type TranscriptItem, type TranscriptMatch } from "../lib/transcript";
  import { cacheKey, catchUp, loadSnapshot, markerRow, MAX_ITEMS, saveSnapshot } from "../lib/transcript-cache";
  import { recordShown } from "../lib/conn-log";
  import { cancelPending, landedFor, pendingFor, putBack, readPast, retrySend, settlePending, shownText, waitingSince } from "../lib/pending-sends.svelte";
  import { app, layout, reconnecting } from "../lib/app.svelte";
  import { ageText } from "../lib/age";
  import { later } from "../lib/send-outbox";
  import { deliver } from "../lib/share-send";
  import { parseSent } from "../lib/sent-images";

  // `restore` is false for a device that has not unlocked, which never shows a kept page.
  // `seat` draws the seat's own creature on its replies, and `colorOf` another seat's on its messages (COI-4091).
  // `onrows` says how many rows there are, so a seat with nothing to show can open on its screen.
  let { channel, sessionId, hostId, restore, level, marker, seat, colorOf, onread, onrefused, onmedia, onrows, extra, extraCount = 0 }: { channel: TranscriptChannel; sessionId: string; hostId: string; restore: boolean; level: Level; marker: boolean; seat: { role: string; identity: string; color: string }; colorOf: (role: string) => string; onread: () => void; onrefused: (reason: string) => void; onmedia: (id: string) => void; onrows?: (count: number) => void; extra?: Snippet<[number, number]>; extraCount?: number } = $props();
  // `extra` draws what the transcript does not hold, a seat's question and its answer.
  // It is called with a span of time between rows, and at the foot from the last row.
  // `extraCount` says when entries grow, so a reader on the newest line follows (COI-5442).
  $effect(() => {
    void extraCount;
    untrack(() => void follow());
  });

  // Every header reads `from -> to`. This seat is one end of most, and a seat that cannot be named is still a seat (COI-4168).
  const self = $derived<Party>(seatParty(seat));
  const unnamed = (name: string): Party => ({ kind: "seat", role: "", name, known: false });
  const sentTo = (target: string | undefined): Party => (target ? resolveSeat(target, app.sessions) : unnamed("a seat"));

  const PAGE = 50;
  // The most items held at once, so a seat watched for hours costs what a fresh one does (COI-3648).
  const HOLD = 400;
  const POLL_MS = 2000;
  const MARKER_MS = 8000;
  let items = $state<TranscriptItem[]>([]);
  let cursor = "";
  // Sent back to ask for the page before the first item held.
  let older = $state<string | undefined>();
  let pull = $state<Pull>("");
  let loadingOlder = $state(false);
  let phase = $state<"loading" | "ready">("loading");
  let stale = $state(false);
  $effect(() => {
    if (stale) return untrack(() => recordShown("stale transcript", hostAddress()));
  });
  // The newest items were dropped to make room for earlier ones. Reading stops until the person jumps to latest.
  let detached = $state(false);
  let updatedAt = $state<number | undefined>();
  // The page kept from last time is shown while the host is asked, and `catching` says so.
  let catching = $state(false);
  // The first item this device has not seen, from the catch-up on open. Live arrivals never set it.
  let newFrom = $state<string | undefined>();
  let heard = false;
  // svelte-ignore state_referenced_locally
  const key = cacheKey(hostId, sessionId);
  // svelte-ignore state_referenced_locally
  const kept = restore ? loadSnapshot(key) : Promise.resolve(null);
  let firstRead = true;
  let now = $state(Date.now());
  let list = $state<HTMLDivElement>();
  // Whether the view sits at the newest line, so arriving text follows and a person's place is kept.
  let pinned = $state(true);
  // Search (COI-3797): the host finds a phrase anywhere in the transcript, and the match shown draws whole.
  let searching = $state(false);
  let searchQuery = $state("");
  let current = $state<string | undefined>();
  const whole = $derived(new Set(current ? [current] : []));
  // A tap in the every-seat search opens this seat on its match, once.
  // svelte-ignore state_referenced_locally
  const jumped = takeJump(sessionId);
  const opening = jumped ? { query: jumped.query, id: jumped.match.id } : undefined;
  if (opening) searching = true;
  let loaded: () => void = () => {};
  // A jump waits for the first read, which would otherwise land after it and replace its page.
  const readOnce = new Promise<void>((done) => (loaded = done));
  const rows = $derived(rowsFor(items, level, whole));
  // The newest time reached before each row, so an entry sits where it happened.
  // The first row has nothing before it.
  const reached = $derived.by(() => {
    let newest = 0;
    return rows.map((row, index) => {
      const before = index === 0 ? (row.at ?? 0) : newest;
      newest = Math.max(newest, row.at ?? 0);
      return before;
    });
  });
  const lastAt = $derived(rows.reduce((newest, row) => Math.max(newest, row.at ?? 0), 0));
  // A tool step whose result carried an MCP App shows the app under it (COI-3854). Views in
  // creation order, which is how app.views keeps them.
  const appsHere = $derived(pairViews(rows, Object.values(app.views).filter((view) => view.session === sessionId)));
  $effect(() => {
    const shown = [...appsHere.values()].map((view) => view.id);
    untrack(() => showInline(sessionId, shown));
  });
  onDestroy(() => showInline(sessionId, []));
  $effect(() => {
    if (phase === "ready") onrows?.(rows.length);
  });
  const sending = $derived(pendingFor(key));
  const markerKey = $derived(markerRow(items, rows.map((row) => row.key), newFrom));
  const age = $derived(replyAge(updatedAt, now));
  // The keyboard gets one stop for the times, on the newest, and it swaps them all.
  const timed = $derived(rows.findLast((row) => row.at !== undefined)?.key);
  // A working seat queues a message and writes it only when it takes it, minutes later at
  // times. So an entry asks to be dismissed only once the seat has stopped without it (COI-3690).
  const QUIET_MS = 5000;
  const working = $derived(app.sessions.find((one) => one.id === sessionId)?.state === "working");
  let quiet = $state(true);
  $effect(() => {
    if (working) {
      quiet = false;
      return;
    }
    const timer = setTimeout(() => (quiet = true), QUIET_MS);
    return () => clearTimeout(timer);
  });
  const shownState = (state: "pending" | "unsent" | "dropped" | "failed") => (state === "unsent" && !quiet ? "queued" : state);
  const queued = $derived(sending.filter((send) => shownState(send.state) === "queued").map((send) => send.id));
  // Outside the live region, so the ticking time is not read out every ten seconds.
  function waitText(id: number, at: number): string {
    const age = ageText((now - at) / 1000);
    const place = queued.length > 1 && queued.includes(id) ? `${queued.indexOf(id) + 1} of ${queued.length} queued` : "";
    return [age && `Waiting ${age}`, place].filter(Boolean).join(" // ");
  }
  const landedText = (landed: { at: number; waited: number }) => `Delivered ${new Date(landed.at).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" })}, after waiting ${ageText(landed.waited / 1000)}.`;

  // A dropped send goes again once the link can type, the way the composer sent it (COI-4409).
  function again(id: number): void {
    const sent = retrySend(id);
    const to = app.sessions.find((one) => one.id === sessionId);
    const connection = app.connection;
    if (!sent || !to || !connection) return;
    // The same send id goes again, so a host that already holds it types nothing twice.
    if (sent.sendId && connection.canCompose && connection.compose) return connection.compose(to.id, sent.text, sent.paths, sent.sendId);
    deliver(
      { input: (target, data, inputId) => connection.input(target, data, inputId), later: (run, ms, final) => later(key, run, ms, () => connection.canType !== false, final) },
      to,
      sent.text,
      sent.paths,
      undefined,
      connection.canInputId ? sent.inputBase : undefined,
    );
  }
  const canRetry = $derived(app.typing.allowed && !reconnecting() && !app.linkDown);

  // What the person sees, from its start to its end, for the daemon log (COI-3996).
  const hostAddress = () => app.hosts.find((one) => one.id === app.attachedHostId)?.address;
  const missing = $derived(sending.some((send) => shownState(send.state) === "unsent"));
  $effect(() => {
    if (missing) return untrack(() => recordShown("send not in the transcript yet", hostAddress()));
  });

  const atEnd = () => !list || list.scrollHeight - list.scrollTop - list.clientHeight < 4;
  const follow = () => tick().then(() => pinned && list && (list.scrollTop = list.scrollHeight));
  // A wheel, finger or key that nears the top reads the page before, a screen ahead of the reader (COI-4142).
  const nearTop = () => !!list && list.scrollTop < list.clientHeight;
  function scrolled(): void {
    pinned = atEnd();
    if (!pinned && nearTop()) void earlier();
  }
  // A page that does not fill the box has no scroll to start a read with, so it reads back until it does.
  async function fill(): Promise<void> {
    await tick();
    if (list && older && list.scrollHeight <= list.clientHeight) void earlier();
  }

  function refused(error: unknown): boolean {
    if (!(error instanceof TranscriptRefused)) return false;
    onrefused(error.reason);
    return true;
  }

  async function newest(): Promise<void> {
    const reply = await channel.read(sessionId, { limit: PAGE });
    const held = firstRead ? await kept : null;
    firstRead = false;
    const joined = held ? catchUp(held, reply.items, reply.older) : null;
    items = joined ? joined.items : reply.items;
    older = joined ? joined.older : reply.older;
    // The marker is for opening a seat. Coming back from another view reads the page it kept a moment ago (COI-3647).
    newFrom = marker ? joined?.newFrom : undefined;
    settlePending(key, reply.items, false);
    void reachBack(reply.items, reply.older);
    cursor = reply.cursor;
    updatedAt = Date.now();
    phase = "ready";
    stale = false;
    detached = false;
    catching = false;
    heard = true;
    onread();
    loaded();
    if (newFrom) void showMarker();
    else void follow();
    void fill();
    keep();
  }

  // A seat may take a message while this view is closed, and a busy one buries it under the
  // newest page by the time it opens again. Reads back, without showing it, until each waiting
  // send settles or the pages pass the earliest of them (COI-3690).
  const REACH_PAGES = 10;
  let reaching = false;
  async function reachBack(page: readonly TranscriptItem[], from: string | undefined): Promise<void> {
    if (reaching) return;
    reaching = true;
    try {
      for (let read = 0; from && read < REACH_PAGES; read++) {
        const since = waitingSince(key);
        if (since === undefined || readPast(page, since)) return;
        const reply = await channel.read(sessionId, { before: from, limit: 200 });
        settlePending(key, reply.items, false);
        page = reply.items;
        from = reply.older;
      }
    } catch {
      // A failed read leaves the entry waiting, and its own timeout says so.
    } finally {
      reaching = false;
    }
  }

  // Scrolls the feed alone. scrollIntoView also moves every box around it (COI-4361).
  function bring(selector: string, block: "start" | "center"): void {
    const row = list?.querySelector(selector);
    if (!list || !row) return;
    const at = row.getBoundingClientRect();
    const room = block === "center" ? (list.clientHeight - at.height) / 2 : 0;
    list.scrollTop += at.top - list.getBoundingClientRect().top - room;
  }

  // Puts the first new line at the top, since the end of a long catch-up is not where the person left.
  async function showMarker(): Promise<void> {
    pinned = false;
    await tick();
    bring("[data-since]", "start");
    // A page that fits does not scroll, so no scroll event says whether the end is in view.
    pinned = atEnd();
  }

  let saving: ReturnType<typeof setTimeout> | undefined;
  function keep(): void {
    clearTimeout(saving);
    // A $state array is a proxy, which IndexedDB cannot clone, so a snapshot is stored.
    saving = setTimeout(() => void saveSnapshot(key, $state.snapshot(items.slice(-MAX_ITEMS)), older), 1000);
  }

  // A message the person just sent is where they look next, whatever they had scrolled to.
  let sentBefore = 0;
  $effect(() => {
    const count = sending.length;
    if (count > untrack(() => sentBefore)) {
      pinned = true;
      void follow();
    }
    sentBefore = count;
  });

  // The marker has done its job once the person has been at the newest line a while.
  $effect(() => {
    if (!newFrom || !pinned) return;
    const timer = setTimeout(() => (newFrom = undefined), MARKER_MS);
    return () => clearTimeout(timer);
  });

  let staleOpen = $state(false);
  const still = typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;
  $effect(() => {
    if (!stale) staleOpen = false;
  });

  function retry(): void {
    busy = false;
    void poll();
  }

  let busy = false;
  async function poll(): Promise<void> {
    if (busy || detached || document.visibilityState === "hidden") return;
    busy = true;
    try {
      if (!cursor) await newest();
      else {
        const reply = await channel.read(sessionId, { since: cursor });
        if (reply.items.length) items = mergeItems(items, reply.items);
        // In the same update as the merge, so the real entry never shows beside its pending one.
        settlePending(key, reply.items, true);
        cursor = reply.cursor || cursor;
        updatedAt = Date.now();
        stale = false;
        if (reply.items.length) (void follow(), keep());
        // The older pointer belongs to the first item held, so the tail starts over from a fresh read.
        if (items.length > HOLD && pinned) await newest();
      }
    } catch (error) {
      if (error instanceof TranscriptRefused && error.reason === "bad_cursor") cursor = "";
      else if (!refused(error)) stale = true;
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    void poll();
    // A kept page paints at once if the host has not answered by the time it is read.
    void kept.then((held) => {
      if (!held || heard) return;
      items = held.items;
      older = held.older;
      updatedAt = held.at;
      phase = "ready";
      catching = true;
      void follow();
    });
    const timer = setInterval(() => void poll(), POLL_MS);
    const tickAge = setInterval(() => (now = Date.now()), 10_000);
    return () => {
      clearInterval(timer);
      clearInterval(tickAge);
      clearTimeout(saving);
      if (heard) void saveSnapshot(key, $state.snapshot(items.slice(-MAX_ITEMS)), older);
    };
  });

  // The page before the first item, put above it with the view kept where it was.
  async function earlier(): Promise<void> {
    if (!older || loadingOlder || !list) return;
    loadingOlder = true;
    // The oldest row on screen stays where it is, whatever is added above it or dropped below.
    const anchor = list.querySelector<HTMLElement>("[data-row]");
    const was = anchor?.getBoundingClientRect().top ?? 0;
    try {
      const reply = await channel.read(sessionId, { before: older, limit: PAGE });
      items = mergeItems(reply.items, items);
      older = reply.older;
      if (items.length > HOLD) {
        items = items.slice(0, HOLD);
        detached = true;
      }
      await tick();
      // Chromium anchors the row itself, and a zero move would still stop a trackpad's glide.
      const moved = anchor?.isConnected ? anchor.getBoundingClientRect().top - was : 0;
      if (list && Math.abs(moved) >= 1) list.scrollTop += moved;
      void fill();
    } catch (error) {
      // A pointer from an earlier visit may have gone stale. That ends the way back, not the view.
      if (error instanceof TranscriptRefused && error.reason === "bad_cursor") older = undefined;
      else if (!refused(error)) stale = true;
    } finally {
      loadingOlder = false;
    }
  }

  // A new level re-derives every row under the same scroll offset, so it starts again at the newest line (COI-3647).
  $effect(() => {
    void level;
    untrack(() => void jump());
    void tick().then(() => !detached && list && (list.scrollTop = list.scrollHeight));
  });

  // Held items that stop short of the newest are replaced by a fresh read of the newest page.
  async function jump(): Promise<void> {
    pinned = true;
    if (!detached) {
      if (list) list.scrollTop = list.scrollHeight;
      return;
    }
    if (busy) return;
    busy = true;
    try {
      await newest();
    } catch (error) {
      if (!refused(error)) stale = true;
    } finally {
      busy = false;
    }
  }

  export function openSearch(): void {
    searching = true;
  }

  function closeSearch(): void {
    searching = false;
    searchQuery = "";
    current = undefined;
    clearMatches();
  }

  // A match outside the held items pages its part in, which stops following the newest line until Jump to latest.
  async function showMatch(match: TranscriptMatch | null, query: string): Promise<void> {
    searchQuery = query;
    current = match?.id;
    if (!match) return;
    await Promise.race([readOnce, new Promise((done) => setTimeout(done, 5000))]);
    if (current !== match.id) return;
    if (!items.some((item) => item.id === match.id)) {
      try {
        const reply = await channel.read(sessionId, match.before ? { before: match.before, limit: PAGE } : { limit: PAGE });
        if (current !== match.id) return;
        items = reply.items;
        older = reply.older;
        detached = !!match.before;
        if (!match.before) cursor = reply.cursor;
      } catch (error) {
        if (!refused(error)) stale = true;
        return;
      }
    }
    pinned = false;
    await tick();
    bring(`[data-row="${CSS.escape(match.id)}"]`, "center");
  }

  $effect(() => {
    void rows;
    const query = searchQuery;
    const id = current;
    if (!searching || !query) return void clearMatches();
    void tick().then(() => {
      if (!list) return;
      const all = matchRanges(list, query);
      const row = id ? list.querySelector(`[data-row="${CSS.escape(id)}"]`) : null;
      paintMatches(all, row ? all.filter((range) => row.contains(range.startContainer)) : []);
    });
  });
  onMount(() => clearMatches);

  // The room kept for the round buttons and the file chip changes under a reader on the newest line.
  onMount(() => {
    if (typeof ResizeObserver !== "function" || !list) return;
    const watch = new ResizeObserver(() => pinned && list && (list.scrollTop = list.scrollHeight));
    watch.observe(list);
    return () => watch.disconnect();
  });

  function open(href: string): void {
    const target = linkTarget(href);
    if (target) void openLink(target);
  }
</script>

{#snippet when(row: Row)}
  {#if row.at !== undefined}
    <When at={row.at} sentAt={"sentAt" in row ? row.sentAt : undefined} late={"late" in row && row.late} tap stop={row.key === timed} />
  {/if}
{/snippet}

{#snippet linked(source: string)}
  {#if app.connection?.links}<LinkRows {source} channel={app.connection.links} unlocked={app.typing.allowed} onopen={open} />{/if}
{/snippet}

<!-- Every message previews at once, a seat's too (COI-4809, COI-5135). A Treehouse page card needs no fetch. -->
{#snippet previewed(source: string)}
  <PageLinkCards {source} />
  {#if app.connection?.previews}<LinkPreviews {source} channel={app.connection.previews} patterns={app.connection.links?.patterns} unlocked={app.typing.allowed} onopen={open} ongrow={() => void follow()} />{/if}
{/snippet}

<section class="transcript" class:searchable={!searching && !!channel.search} class:silent={stale} aria-label="Transcript" data-phase={catching ? "catching" : stale ? "stale" : phase}>
  {#if searching && channel.search}
    <TranscriptSearch {channel} {sessionId} initial={opening} onshow={(match, query) => void showMatch(match, query)} onclose={closeSearch} />
  {/if}
  <!-- The round buttons hang off this box, so the line under it is never beneath them. -->
  <div class="reading">
  <!-- Before the feed, so the feed paints over it and still takes every scroll and tap. -->
  {#if phase !== "loading" && rows.length === 0 && sending.length === 0 && extraCount === 0}
    <EmptyCanopy fill line="Quiet up here. No messages yet." detail="View, in the seat's sidebar, shows its own screen as Raw." />
  {/if}
  <p class="pull" role="status">{pull === "release" ? "Release to reload" : pull === "pull" ? "Pull to reload" : ""}</p>
  <div class="feed" bind:this={list} onscroll={scrolled} tabindex="-1" use:pullToReload={{ enabled: IN_APP && !older, reload: reloadHere, onPull: (state) => (pull = state) }}>
    {#if older}
      <button type="button" class="earlier" disabled={loadingOlder} onclick={() => void earlier()}>{loadingOlder ? "Reading earlier messages." : "Show earlier"}</button>
    {/if}
    {#if phase === "loading"}
      <p class="status" role="status">Climbing up. Reading this seat's transcript.</p>
      <Vine seed={4112} shape="sprig" growing />
    {/if}
    {#each rows as row, index (row.key)}
      {@render extra?.(reached[index] ?? 0, row.at ?? reached[index] ?? 0)}
      {#if row.key === markerKey}<p class="since" role="separator" data-since>New since you were last here</p>{/if}
      {#if row.kind === "prompt"}
        {@const sent = parseSent(row.text)}
        <div class="turn me" data-row={row.key}><div class="head"><Direction from={HUMAN} to={self} {colorOf} />{@render when(row)}</div>{#if sent.words}<Markdown source={sent.words} onlink={open} at={row.at} />{@render linked(sent.words)}{@render previewed(sent.words)}{/if}{#if sent.paths.length}<SentImages paths={sent.paths} {sessionId} channel={app.connection?.images} />{/if}{#if row.cut}<p class="maybe">The host cut this message.</p>{/if}{#if landedFor(key, row.key)}<p class="maybe">{landedText(landedFor(key, row.key)!)}</p>{/if}</div>
      {:else if row.kind === "shell"}
        <div class="turn me shell" data-row={row.key}>
          <div class="head"><span class="who">You, in the shell</span>{@render when(row)}</div>
          {#if row.command !== undefined}<p class="cmd"><span class="bang" aria-hidden="true">!</span><code>{row.command}</code></p>{/if}
          {#if row.lines.length}<pre>{row.lines.join("\n")}</pre>{/if}
          {#if row.errors.length}<span class="who">stderr</span><pre>{row.errors.join("\n")}</pre>{/if}
          {#if row.hidden}<p class="more">{row.hidden} more {row.hidden === 1 ? "line" : "lines"}. Verbose shows them.</p>{/if}
          {#if row.cut}<p class="more">The host cut this output.</p>{/if}
        </div>
      {:else if row.kind === "peer"}
        <div class="turn from-seat" data-row={row.key} style:--sender={row.from ? colorOf(row.from.role) : "var(--line)"}>
          <div class="head"><Direction from={row.from ? seatParty(row.from) : unnamed("Another seat")} to={self} {colorOf} />{@render when(row)}</div>
          <Markdown source={row.text} onlink={open} at={row.at} />{@render linked(row.text)}{@render previewed(row.text)}{#if row.cut}<p class="maybe">The host cut this message.</p>{/if}
        </div>
      {:else if row.kind === "reply"}
        <div class="turn" data-row={row.key}><div class="head"><Direction from={self} to={HUMAN} {colorOf} />{@render when(row)}</div><Markdown source={row.text} onlink={open} at={row.at} />{@render linked(row.text)}{@render previewed(row.text)}{#if row.cut}<p class="maybe">The host cut this reply.</p>{/if}</div>
      {:else if row.kind === "tool"}
        <div class="step" data-row={row.key} data-failed={row.ok === false}>
          {#if row.send}<div class="head"><Direction from={self} to={sentTo(row.send.to)} {colorOf} size={20} />{@render when(row)}</div>{/if}
          <div class="head top"><p class="line"><UtcText text={row.summary} at={row.at} />{#if row.ok === false}<span class="bad">failed</span>{/if}</p>{#if !row.send}{@render when(row)}{/if}</div>
          {#if row.shown}<TranscriptMedia shown={row.shown} at={row.at} {sessionId} onopen={onmedia} />{/if}
          {#if row.page}<TranscriptPage page={row.page} />{/if}
          {#if row.lines.length}<pre>{row.lines.join("\n")}</pre>{/if}
          {#if row.hidden}<p class="more">{row.hidden} more {row.hidden === 1 ? "line" : "lines"}. Verbose shows them.</p>{/if}
          {#if row.cut}<p class="more">The host cut this output.</p>{/if}
          {#if appsHere.get(row.key)}<InlineView view={appsHere.get(row.key)!} />{/if}
        </div>
      {:else}
        <div class="head top" data-row={row.key}><p class="note"><UtcText text={row.text} at={row.at} /></p>{@render when(row)}</div>
      {/if}
    {/each}
    {#each sending as send (send.id)}
      <div class="turn me sending" data-row={`sending-${send.id}`} data-state={shownState(send.state)}>
        <div class="head"><Direction from={HUMAN} to={self} {colorOf} /><When at={send.at} tap /></div>{#if send.text}<Markdown source={send.text} onlink={open} at={send.at} />{:else}<p class="plain">{shownText(send)}</p>{/if}
        {#if send.paths.length}<SentImages paths={send.paths} {sessionId} channel={app.connection?.images} />{/if}
        {#if shownState(send.state) === "queued"}
          <p class="maybe" role="status">Queued. The seat is working and takes it at its next step.</p>
          {#if waitText(send.id, send.at)}<p class="maybe">{waitText(send.id, send.at)}</p>{/if}
        {:else if send.receipt?.state === "held" && send.state === "pending"}
          <p class="maybe" role="status">{send.receipt.reason ? `Held. ${send.receipt.reason}. The host types this once that clears.` : "Held. A card is waiting on a person, and the host types this after it is answered."}</p>
        {:else if send.state === "failed"}
          <p class="maybe warn" role="alert">Not delivered. The host could not type this into the seat{send.receipt?.reason ? `: ${send.receipt.reason}` : ""}.</p>
          <p class="maybe warn actions"><button type="button" class="peer" disabled={!canRetry} onclick={() => again(send.id)}>Retry</button>{#if send.text}<button type="button" class="peer" onclick={() => putBack(send.id)}>Put it back</button>{/if}<button type="button" class="peer" onclick={() => cancelPending(send.id)}>Dismiss</button></p>
        {:else if send.state === "dropped"}
          <p class="maybe warn" role="alert">{send.sendId ? "Not confirmed. The connection dropped before the host said it has this. Retry sends it once, even if it did arrive." : "Not confirmed. The connection dropped just after you sent this, so the seat may not have it. If it arrives, it shows here."}</p>
          <p class="maybe warn actions"><button type="button" class="peer" disabled={!canRetry} onclick={() => again(send.id)}>Retry</button>{#if send.text}<button type="button" class="peer" onclick={() => putBack(send.id)}>Put it back</button>{/if}<button type="button" class="peer" onclick={() => cancelPending(send.id)}>Dismiss</button></p>
        {:else if send.state === "unsent"}
          <p class="maybe warn" role="alert">Not in the transcript yet. The seat may not have taken it, for example while a dialog is open. <button type="button" class="peer" onclick={() => cancelPending(send.id)}>Dismiss</button></p>
        {:else}
          <p class="maybe" role="status">Sending.</p>
        {/if}
      </div>
    {/each}
    {@render extra?.(lastAt, Infinity)}
  </div>
  {#if !searching && channel.search}
    <button type="button" class="open-search" aria-label="Search transcript" title="Search transcript" onclick={openSearch}><svg viewBox="0 0 16 16" width="20" height="20" aria-hidden="true" focusable="false"><circle cx="7" cy="7" r="4.5" fill="none" stroke="currentColor" stroke-width="1.6" /><path d="M10.5 10.5 14 14" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" /></svg></button>
  {/if}
  {#if stale}
    <!-- Over the search button and away from the composer, only while the host is silent (COI-3914). -->
    <button type="button" class="stale" aria-label="Host not answering" aria-expanded={staleOpen} aria-controls="stale-note" onclick={() => (staleOpen = !staleOpen)} transition:fade={{ duration: still ? 0 : 160 }}><svg viewBox="0 0 16 16" width="20" height="20" aria-hidden="true" focusable="false"><path d="M4 1.5h8M4 14.5h8M4.75 1.5c0 3.5 6.5 3.5 6.5 6.5s-6.5 3-6.5 6.5M11.25 1.5c0 3.5-6.5 3.5-6.5 6.5s6.5 3 6.5 6.5" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" /></svg></button>
    {#if staleOpen}
      <div id="stale-note" class="stale-note" role="group" aria-label="Host not answering" transition:fade={{ duration: still ? 0 : 120 }}>
        <p>Not updating. The host did not answer.</p>
        <p class="when">{updatedAt === undefined ? "It has not answered yet." : `It last answered ${age}.`}</p>
        <button type="button" class="retry" onclick={retry}>Retry</button>
      </div>
    {/if}
  {/if}
  <!-- Said once as the button appears, since a button's arrival is not announced by itself. -->
  <p class="visually-hidden" role="status">{stale ? "Host not answering." : ""}</p>
  {#if !pinned || detached}
    <button type="button" class="jump" class:beside={!searching && !!channel.search} onclick={() => void jump()}><span aria-hidden="true">↓</span> Jump to latest</button>
  {/if}
  </div>
  <!-- The line speaks only while catching up. A current transcript says nothing, since the room
       under it is the reading's (COI-3896), and a silent host shows on the search button (COI-3914). -->
  {#if catching}
    <p class="source" role="status">{`Showing what this device read ${age}.${stale ? "" : " Catching up."}`}</p>
  {/if}
</section>

<style>
  .transcript { position: absolute; inset: 0; z-index: 4; display: flex; flex-direction: column; min-height: 0; background: var(--terminal); color: var(--text-soft); --search-room: 0px; --stale-room: 0px; --stale-lift: 44px; }
  /* --line reads fainter on the lighter dark ground, so borders here step up (COI-4782). */
  :global(:root:not([data-theme="light"])) .transcript { --line: var(--control-line); }
  .pull { position: absolute; z-index: 1; top: 8px; left: 50%; translate: -50%; margin: 0; padding: 4px 12px; border-radius: 999px; background: var(--surface); color: var(--text-soft); font-size: 13px; pointer-events: none; }
  .pull:empty { display: none; }
  .transcript.silent { --stale-room: 88px; }
  .reading { position: relative; flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; }
  /* Positioned, so the hidden words in a message header stay inside this scroll box. Without
     it they make the whole seat as tall as the transcript, and movable (COI-4361). */
  .feed { position: relative; flex: 1 1 auto; min-height: 0; overflow-y: auto; padding: 12px 16px calc(12px + var(--search-room) + var(--stale-room)); display: flex; flex-direction: column; gap: 12px; overscroll-behavior: contain; }
  .feed > :first-child { margin-top: auto; }
  .turn { min-width: 0; overflow-wrap: anywhere; font: 400 15px/1.5 var(--font-body); }
  .turn.me { border-left: 3px solid var(--brand); padding-left: 10px; color: var(--text); }
  /* Another seat's message: its own colour down the side and a faint ground, apart from Kai's brand line (COI-4091). */
  .turn.from-seat { border-left: 3px solid var(--sender); padding: 6px 10px; border-radius: 0 8px 8px 0; background: color-mix(in srgb, var(--sender) 10%, transparent); color: var(--text); }
  /* Who on the left and when on the right, the time dropping a line before it squeezes a name. */
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: 0 8px; min-width: 0; }
  .head.top { flex-wrap: nowrap; align-items: baseline; }
  .head.top > p { flex: 1 1 auto; min-width: 0; }
  .who { display: block; font: 600 11px var(--font-body); letter-spacing: 0.06em; text-transform: uppercase; color: var(--muted); }
  .plain { margin: 2px 0 0; white-space: pre-wrap; }
  /* Kai's own shell line: her words in mono, and the output under it as a step's is (COI-4149). */
  .cmd { margin: 2px 0 0; font: 400 14px/1.45 var(--font-mono); overflow-wrap: anywhere; color: var(--text); }
  .cmd code { font: inherit; }
  .cmd .bang { margin-right: 0.6ch; color: var(--muted); }
  .turn.shell pre { margin: 6px 0 0; font: 400 13px/1.45 var(--font-mono); color: var(--muted); }
  .turn.shell .who + pre { margin-top: 2px; }
  /* Dashed until the harness has it, amber if it has not taken it: the colour rule's "take care". */
  .turn.sending { border-left-style: dashed; color: var(--text-soft); }
  .turn.sending[data-state="unsent"] { border-left-color: var(--warn); }
  .turn .maybe.warn { color: var(--warn-text); }
  .turn .maybe.warn .peer { padding-left: 0; }
  .turn .maybe.actions { display: flex; gap: 20px; margin: 0; }
  .step { min-width: 0; border: 1px solid var(--line); border-radius: 8px; padding: 6px 10px; font: 400 13px/1.45 var(--font-mono); color: var(--muted); }
  .step[data-failed="true"] { border-color: var(--danger-line); }
  .line { margin: 0; overflow-wrap: anywhere; color: var(--text-soft); }
  .bad { margin-left: 0.6em; color: var(--danger-text); font-weight: 600; }
  pre { margin: 6px 0 0; white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; color: var(--muted); }
  .since { margin: 4px 0; padding-top: 8px; border-top: 2px solid var(--brand); font: 600 12px var(--font-body); letter-spacing: 0.04em; color: var(--brand); }
  .more, .turn .maybe { margin: 4px 0 0; font: 400 12px var(--font-body); color: var(--muted); }
  .note, .status { margin: 0; font: 400 13px var(--font-body); color: var(--muted); }
  .source { flex: none; margin: 0; padding: 6px 16px; border-top: 1px solid var(--line); font: 400 12px var(--font-body); color: var(--muted); min-height: 30px; }
  .peer { min-height: 44px; padding: 0 10px; border: 0; background: none; color: var(--brand); font: 600 13px var(--font-body); text-decoration: underline; }
  .peer:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .earlier { flex: none; align-self: center; min-height: 44px; padding: 0 16px; border-radius: 999px; border: 1px solid var(--control-line); background: var(--surface); color: var(--text); font: 600 14px var(--font-body); }
  .earlier:disabled { opacity: 0.6; }
  .earlier:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .jump { position: absolute; right: 12px; bottom: calc(8px); min-height: 44px; display: inline-flex; align-items: center; gap: 8px; padding: 0 16px; border-radius: 999px; border: 1px solid var(--brand); background: var(--surface); color: var(--text); font: 600 14px var(--font-body); box-shadow: 0 6px 24px var(--shade); }
  .jump:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  /* A phone has no Find in its bar, so search sits bottom right, clear of the screen's Wrap and Aa corner. */
  .open-search { display: none; position: absolute; right: 12px; bottom: calc(8px); width: 44px; height: 44px; align-items: center; justify-content: center; border-radius: 999px; border: 1px solid var(--control-line); background: var(--surface); color: var(--text); box-shadow: 0 6px 24px var(--shade); }
  .open-search:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  /* One slot above the search button, on a desktop too, so it never sits by the composer. */
  .stale { position: absolute; right: 12px; bottom: calc(var(--stale-lift)); width: 44px; height: 44px; display: inline-flex; align-items: center; justify-content: center; border-radius: 999px; border: 1px solid var(--warn); background: var(--warn-fill); color: var(--warn-text); box-shadow: 0 6px 24px var(--shade); }
  .stale:focus-visible, .retry:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .stale-note { position: absolute; right: 64px; bottom: calc(var(--stale-lift)); z-index: 1; width: min(280px, calc(100% - 88px)); padding: 10px 12px; border-radius: 10px; border: 1px solid var(--warn); background: var(--surface); color: var(--text); box-shadow: 0 6px 24px var(--shade); }
  .stale-note p { margin: 0; font: 600 14px var(--font-body); }
  .stale-note .when { margin-top: 4px; font-weight: 400; font-size: 13px; color: var(--muted); }
  .retry { margin-top: 8px; min-height: 44px; padding: 0 16px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 600 14px var(--font-body); }
  .visually-hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  @media (max-width: 720px), (orientation: landscape) and (max-height: 500px) and (pointer: coarse) {
    .transcript.searchable { --search-room: 52px; --stale-lift: 60px; }
    .transcript.searchable.silent { --stale-room: 52px; }
    .open-search { display: inline-flex; }
    .jump.beside { right: 64px; }
  }
  :global(::highlight(transcript-match)) { background-color: color-mix(in srgb, var(--treehouse) 30%, transparent); color: inherit; }
  :global(::highlight(transcript-current)) { background-color: var(--treehouse); color: var(--ground); }
  .turn :global(p) { margin: 0 0 8px; }
  .turn :global(p:last-child) { margin-bottom: 0; }
  .turn :global(pre) { white-space: pre-wrap; overflow-wrap: anywhere; }
  .jump { animation: rise-in 150ms var(--ease-arrive); }
</style>
