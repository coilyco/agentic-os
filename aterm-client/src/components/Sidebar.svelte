<script lang="ts">
  import { backCloses } from "../lib/back.svelte";
  import { onMount, tick } from "svelte";
  import { canopy } from "../lib/theme.svelte";
  import { loadSidebarIcons, storeSidebarIcons } from "../lib/sidebar-icons";
  import { fadeInNew, slideFrom } from "../lib/motion";
  import Icon from "./Icon.svelte";
  import Creature from "./Creature.svelte";
  import Wordmark from "./Wordmark.svelte";
  import CloseNote from "./CloseNote.svelte";
  import ConfigurationLink from "./ConfigurationLink.svelte";
  import SettingsLink from "./SettingsLink.svelte";
  import ReloadLink from "./ReloadLink.svelte";
  import { IN_APP } from "../lib/build";
  import FeedbackEntry from "./FeedbackEntry.svelte";
  import SidebarToggle from "./SidebarToggle.svelte";
  import SeatPreview from "./SeatPreview.svelte";
  import { seatMenuOn } from "../lib/seat-menu.svelte";
  import Vine from "./Vine.svelte";
  import { spotSeed } from "../lib/vine";
  import { app, startRoles, askLineFor, asksOf, colorOf, glowSeats, layout, needsKaiIds, overviewShown, pinnedNow, showAllRoles, openByPerson, openSettings, reconnecting, openSeatOn, retryHost, selectHost, selectRole, sessionById, showHost, waitingSeats } from "../lib/app.svelte";
  import { previewFor } from "../lib/preview";
  import { tip } from "../lib/tip";
  import type { Host, Session } from "../lib/protocol";
  import { MACHINE_KIND_LABEL } from "../lib/machine-kind";
  import { stalledAtStart, stalledText, stateWithAge } from "../lib/age";
  import { limitText } from "../lib/usage-limit";
  import { activityFlag, activityWords } from "../lib/seat-activity";
  import { seatSummary, type Summary } from "../lib/seat-summary";
  import SeatCard from "./SeatCard.svelte";
  import NeedsYou from "./NeedsYou.svelte";
  import RetryLaunch from "./RetryLaunch.svelte";
  import { splitHidden } from "../lib/hidden-roles";
  import { hostRunning, orderSessions, roleFor, seatsText, sessionCode, sessionLabel, splitSessions } from "../lib/sessions";
  import { tablistKeys } from "../lib/tabs";
  import { daemonsOf, machineRows, type MachineRow } from "../lib/machine-rows";
  import { atPrompt, machineKey, otherSeats, rolePinned, withoutHidden, type SeatGroup } from "../lib/machine-seats";
  import RemoteSeats from "./RemoteSeats.svelte";
  import SeatFold from "./SeatFold.svelte";
  import { splitFold } from "../lib/seat-fold";
  import { foldOpen, toggleFold } from "../lib/seat-fold.svelte";

  // A hidden role's quiet seats leave the list. One that needs Kai, is pinned or is open stays.
  const split = $derived(splitHidden(orderSessions(app.sessions, app.roles, (seat) => pinnedNow(seat) || waiting(seat, askLineFor(seat.id))), app.hiddenRoles, (seat) => seat.state === "failed" || pinnedNow(seat) || needs.has(seat.id) || seat.id === app.selectedSession));
  const live = $derived(splitSessions(split.shown));
  const onScreen = $derived(Boolean(app.selectedSession || app.selectedRole));
  const glowing = $derived(new Set(app.alerts.visual ? glowSeats().map((seat) => seat.sessionId) : []));
  // On a phone the one seat on screen is named here and nowhere else, and the rest waits behind it.
  const current = $derived(sessionById(app.selectedSession));
  const currentRole = $derived(current ? roleFor(current, app.roles) : startRoles().find((role) => role.slug === app.selectedRole));
  const waitingElsewhere = $derived(waitingSeats().filter((seat) => seat.sessionId !== app.selectedSession).length);
  // A phone on its side reads one seat edge to edge. The list and bar fold into a rail, and the lists open beside it.
  const reading = $derived(layout.reading && onScreen);
  // The host tab that holds the tab stop, even while a seat is on screen.
  // One row per daemon, so a second route to a machine is not a second machine (COI-4788).
  const machines = $derived(machineRows(app.hosts, app.attachedHostId, app.selectedHostId));
  const hereHost = $derived(machines.find((row) => row.ids.includes(app.selectedHostId ?? ""))?.host.id ?? machines[0]?.host.id);

  // Every other machine's seats follow this one's (COI-4933).
  const others = $derived(withoutHidden(otherSeats(machines, app.attachedHostId), app.hiddenRoles));
  const otherCount = $derived(others.groups.reduce((sum, group) => sum + splitSessions(group.sessions).running.length, 0));
  const hiddenCount = $derived(split.hidden.length + others.hidden);
  const here = $derived(machines.find((row) => row.ids.includes(app.attachedHostId ?? "")));
  const hereLabel = $derived(here?.label ?? "");
  // The attached machine's other daemons count under its one heading (COI-5053).
  // This machine lists the seats a person pinned, the one on screen and any waiting on her. The rest wait behind a count (COI-5263).
  const hereKey = $derived(here ? machineKey(here) : "here");
  const hereFold = $derived(splitFold(live.running, (seat) => pinnedNow(seat) || seat.id === app.selectedSession || waiting(seat, askLineFor(seat.id))));
  // Its other daemons' seats share the one fold, and show only what their role pins by default.
  const roles = $derived(startRoles());
  const underKey = $derived(here && live.running.length ? hereKey : undefined);
  const besideFolded = $derived(
    underKey ? others.groups.filter((group) => group.machine === underKey).flatMap((group) => splitSessions(group.sessions).running.filter((seat) => !rolePinned(seat, roles) && !atPrompt(seat) && !needs.has(seat.id))) : [],
  );
  const hereFoldedCount = $derived(hereFold.folded.length + besideFolded.length);
  const besideCount = $derived(others.groups.filter((group) => here && group.machine === machineKey(here)).reduce((sum, group) => sum + splitSessions(group.sessions).running.length, 0));
  // Machines with something a person can act on, said on the folded row.
  const troubled = $derived(machines.filter((row) => row.stale.length || (row.host.status.kind === "unreachable" && !row.host.brokered)).length);
  const staleWords = (host: Host): string => (host.status.kind === "unreachable" && host.status.layer && host.status.layer !== "network" ? "direct route refused" : "direct route not answering");

  function openOn(group: SeatGroup, session: Session): void {
    openSeatOn(group.host, session.id);
    closeMenu();
  }

  // The one plain way back to the overview, where waiting pages and widgets are (COI-5009).
  function goHome(): void {
    showHost();
    closeMenu();
  }

  function fixRoute(host: Host): void {
    selectHost(host);
    closeMenu();
  }

  // Tracks the stylesheet's own breakpoint, so the bar and menu exist exactly when the stylesheet draws them.
  let narrow = $state(typeof matchMedia === "function" && matchMedia("(max-width: 720px)").matches);
  onMount(() => {
    const query = matchMedia("(max-width: 720px)");
    const read = () => (narrow = query.matches);
    read();
    query.addEventListener("change", read);
    return () => query.removeEventListener("change", read);
  });

  // Over a seat, a phone's menu is a sheet: seats, then roles to start, then alerts and hosts folded.
  const sheet = $derived((narrow || reading) && onScreen);

  // A phone does not repeat under the overview what its header says: Roles and Settings (COI-4133).
  // The logo screen has no header, so it keeps them.
  const underOverview = $derived(overviewShown() && !app.logoHome);

  // On a phone the seat gets the screen, and hosts, roles and alerts sit behind this button.
  // With no seat on screen those lists are the page, so there is nothing to open.
  let menuOpen = $state(false);
  // Keyboard paging through seats (COI-3946), named in the chord this keyboard has.
  const pageHint = typeof navigator !== "undefined" && /Mac/.test(navigator.platform) ? "Next seat Cmd+Shift+] or Ctrl+Tab, previous Cmd+Shift+[ or Ctrl+Shift+Tab" : "Next seat Ctrl+Tab, previous Ctrl+Shift+Tab";
  let menuButton = $state<HTMLButtonElement>();
  $effect(() => {
    if (!onScreen) menuOpen = false;
  });

  // The menu fills the window under the bar, so it starts where the bar ends.
  let nav = $state<HTMLElement>();
  let menuTop = $state(49);
  $effect(() => {
    if (!menuOpen || !nav) return;
    const element = nav;
    const read = () => (menuTop = Math.round(element.getBoundingClientRect().bottom));
    read();
    addEventListener("resize", read);
    return () => removeEventListener("resize", read);
  });

  async function toggleMenu(): Promise<void> {
    menuOpen = !menuOpen;
    if (!menuOpen) return;
    await tick();
    (document.querySelector<HTMLElement>('#sidebar-menu [role="tab"][tabindex="0"]') ?? document.querySelector<HTMLElement>("#sidebar-menu .fold-toggle"))?.focus();
  }

  // Focus that sat on a menu row would fall to the page when the row goes, so it returns to the button.
  function closeMenu(): void {
    if (!menuOpen) return;
    const inside = document.getElementById("sidebar-menu")?.contains(document.activeElement);
    menuOpen = false;
    if (inside) void tick().then(() => menuButton?.focus());
  }

  function escape(event: KeyboardEvent): void {
    if (event.key !== "Escape" || !menuOpen || event.defaultPrevented) return;
    event.preventDefault();
    const inside = document.getElementById("sidebar-menu")?.contains(document.activeElement);
    menuOpen = false;
    if (inside || document.activeElement === menuButton) void tick().then(() => menuButton?.focus());
  }

  // Kai's choice to keep the sidebar as icons (COI-4717). A phone and the reading rail have their own shapes.
  let shrunk = $state(loadSidebarIcons());
  // It stays full with no host to pick seats from, and while a close the daemon answered waits.
  const icons = $derived(shrunk && !narrow && !reading && !!app.attachedHostId && !app.closeNote);
  function setShrunk(next: boolean): void {
    const main = nav?.parentElement?.querySelector<HTMLElement>(":scope > main");
    // A seat's column slides alone, so the rail and panel at the right edge stay put.
    const moving = main?.querySelector<HTMLElement>("[data-slides]") ?? main;
    if (moving) {
      const from = moving.getBoundingClientRect().left;
      void tick().then(() => slideFrom(moving, from));
    }
    shrunk = next;
    storeSidebarIcons(next);
    hover = null;
  }
  async function startFromIcons(): Promise<void> {
    setShrunk(false);
    startChoice = true;
    await tick();
    document.querySelector<HTMLElement>('#start-roles [role="tab"][tabindex="0"]')?.focus();
  }

  // A seat opened from off the row, as from a toast, scrolls into the row.
  $effect(() => {
    const id = app.selectedSession;
    if (!narrow || !id) return;
    void tick().then(() => document.getElementById(`tab-session-${id}`)?.scrollIntoView({ block: "nearest", inline: "nearest" }));
  });

  function openSession(id: string): void {
    openByPerson(id);
    closeMenu();
  }

  // Hovering or focusing a glowing seat says what it wants without opening it. A phone has no hover, so it gets the toast.
  let hover = $state<{ id: string; top: number; left: number } | null>(null);
  const canHover = () => typeof matchMedia === "function" && matchMedia("(hover: hover)").matches && !narrow;
  function showPreview(id: string, row: HTMLElement): void {
    if (!glowing.has(id) || !canHover()) return;
    const box = row.getBoundingClientRect();
    hover = { id, top: Math.max(8, box.top), left: box.right + 8 };
  }
  const hidePreview = () => (hover = null);
  // A finished seat is not counted as waiting, but its row still previews its last reply.
  const needs = $derived(needsKaiIds());
  const previewing = $derived.by(() => {
    if (!hover) return undefined;
    const id = hover.id;
    const needs = waitingSeats().find((seat) => seat.sessionId === id);
    const seat = sessionById(id);
    return needs ?? (seat && app.unseen[id] ? { sessionId: id, role: seat.role, identity: seat.identity, kind: "done" as const } : undefined);
  });
  const preview = $derived(previewing ? previewFor(previewing, asksOf(previewing.sessionId)[0], sessionById(previewing.sessionId)?.lastReply) : null);

  // Start a seat is one folded row holding hosts and roles. With nothing attached and nothing
  // on its way, picking a host is the only move, so it starts open. A new seat folds it again.
  let startChoice = $state<boolean | null>(null);
  const arriving = $derived(app.hosts.some((each) => each.id === app.selectedHostId && each.status.kind === "checking"));
  const startOpen = $derived(startChoice ?? (!app.attachedHostId && !arriving));
  $effect(() => {
    void app.selectedSession;
    startChoice = null;
  });

  function openRole(slug: string): void {
    selectRole(slug);
    closeMenu();
  }

  // The attached host's state is its link, not the probe that found it.
  const kindOf = (host: Host): string => (reconnecting() && host.id === app.attachedHostId ? "reconnecting" : host.status.kind);

  // The kind leads, so a narrow row cuts the status before it cuts the kind.
  // Hosts a Retry is asking, so the button stays up with its working word while the probe runs.
  let retryingHosts = $state<string[]>([]);
  async function askAgain(host: Host): Promise<void> {
    retryingHosts = [...retryingHosts, host.id];
    try {
      await retryHost(host);
    } finally {
      retryingHosts = retryingHosts.filter((each) => each !== host.id);
    }
  }

  function hostDetail(row: MachineRow): string {
    const host = row.host;
    const status = hostStatus(row);
    return host.machineKind ? `${MACHINE_KIND_LABEL[host.machineKind]} // ${status}` : status;
  }

  /** A machine's seats across its daemons, null until one of them has said. */
  function rowRunning(row: MachineRow): number | null {
    const counts = daemonsOf(row).map((daemon) => hostRunning(daemon.host, app.attachedHostId, app.sessions)).filter((count) => count !== null);
    return counts.length ? counts.reduce((sum, count) => sum + count, 0) : null;
  }

  function hostStatus(row: MachineRow): string {
    const host = row.host;
    // A limit is one daemon's, so a row of two names none.
    const limit = row.beside.length ? undefined : host.seatLimit;
    if (kindOf(host) === "reconnecting") return app.link.state === "resting" ? "not answering" : "reconnecting";
    const running = rowRunning(row);
    if (host.brokered) return host.status.kind === "online" ? (running === null ? "online" : `${seatsText(running, limit)} running`) : "offline";
    if (running !== null) return host.found ? `${seatsText(running, limit)} running, found on tailnet` : `${seatsText(running, limit)} running`;
    if (host.status.kind === "unreachable") return host.status.layer && host.status.layer !== "network" ? "refused" : "no answer";
    return "checking";
  }

  // Quiet times count up on their own, so the rows are redrawn every ten seconds.
  let now = $state(Date.now());
  $effect(() => {
    const timer = setInterval(() => (now = Date.now()), 10_000);
    return () => clearInterval(timer);
  });

  // A seat with a page card waiting is cued like one asking (COI-3328).
  const opened = $derived(new Set(app.openedPages.map((page) => page.sessionId)));

  /** Whether the state slot shows the usage limit, which only an ask or a page outranks. */
  function limitShown(session: Session, asking: string | null): boolean {
    return !!session.limit && !reconnecting() && session.state !== "failed" && !asking && !opened.has(session.id);
  }

  function stateText(session: Session, asking: string | null): string {
    if (reconnecting()) return `${session.state}, last known`;
    if (session.state === "failed") return "launch failed";
    if (asking) return asking;
    if (opened.has(session.id)) return "opened a page";
    if (session.limit) return limitText(session.limit, now);
    if (app.unseen[session.id]) return stateWithAge("done, your turn", session.quietSince, now);
    if (session.drafting) return "you're typing";
    if (stalledAtStart(session, now)) return stalledText(session);
    if (session.pending) return `${session.pending} ${session.pending === 1 ? "message" : "messages"} waiting`;
    // A seat still starting has written nothing yet, so there is no quiet time to count.
    return stateWithAge(session.state, session.starting ? undefined : session.quietSince, now);
  }

  function summary(session: Session, asking: string | null): Summary {
    return seatSummary({
      failure: session.state === "failed" ? (session.failure ?? "It did not start.") : undefined,
      // A card held for another seat names that seat, which the "?" badge cannot.
      blocked: (asking && !Object.values(app.asks).some((ask) => ask.session === session.id)) || limitShown(session, asking) ? stateText(session, asking) : undefined,
      said: session.activity && { text: session.activity.text, old: activityFlag(session.activity, now, session.stateSince) },
      lastReply: session.lastReply,
      state: stateText(session, asking),
    });
  }

  /** What left the card: the role and harness, the state, and what a start went without. */
  function about(session: Session, asking: string | null): string {
    const parts = [`${roleFor(session, app.roles).displayName} on ${session.seat}`, stateText(session, asking)];
    if (session.degraded.length) parts.push(`started without ${session.degraded.join(", ")}`);
    if (session.notices?.length) parts.push(`${session.notices.length} ${session.notices.length === 1 ? "warning" : "warnings"} from ${session.seat}`);
    return parts.join(" // ");
  }

  /** Waiting on the person: its own ask, a card it holds, or a page. */
  function waiting(session: Session, asking: string | null): boolean {
    return session.state !== "failed" && (!!asking || opened.has(session.id) || needs.has(session.id));
  }

  function activity(session: Session, asking: string | null): string {
    if (session.state === "failed") return "failed";
    if (waiting(session, asking)) return "asking";
    if (stalledAtStart(session, now)) return "stalled";
    if (app.unseen[session.id]) return "unseen";
    return session.state;
  }

  function harnesses(seats: { key: string }[]): string {
    return seats.length ? `on ${seats.map((seat) => seat.key).join(", ")}` : "no seat on this host";
  }
</script>

<!-- One tab stop per group: the selected tab, else the group's first. -->
{#snippet seatTab(session: Session, group: Session[], row?: number)}
  {@const role = roleFor(session, app.roles)}
  {@const selected = app.selectedSession === session.id}
  <!-- The pool code shows only where a second seat answers to the same name. -->
  {@const code = !session.given && app.sessions.some((other) => other.id !== session.id && other.identity === session.identity) ? sessionCode(session) : ""}
  {@const asking = askLineFor(session.id)}
  {@const stop = group.some((each) => each.id === app.selectedSession) ? selected : session === group[0]}
  {@const pinned = pinnedNow(session)}
  <!-- A row is only the way into a seat. What acts on a seat lives inside it (COI-4050, COI-4421). -->
  <button
    role="tab"
    id={`tab-session-${session.id}`}
    aria-selected={selected}
    aria-controls="main-panel"
    aria-label={sessionLabel(session, role, [pinned ? "pinned" : "", waiting(session, asking) && !asking && !opened.has(session.id) ? "needs you" : "", stateText(session, asking), activityWords(session.activity, now, session.stateSince)].filter(Boolean).join(", "))}
    tabindex={stop ? 0 : -1}
    class="tab seat"
    style:grid-row={row}
    data-state={session.state}
    data-activity={activity(session, asking)}
    data-degraded={session.degraded.length > 0}
    data-glow={glowing.has(session.id)}
    aria-describedby={hover?.id === session.id && preview ? "seat-preview" : undefined}
    style:--accent={role.color}
    onclick={() => openSession(session.id)}
    use:seatMenuOn={{ session, open: () => openSession(session.id) }}
    onpointerenter={(event) => showPreview(session.id, event.currentTarget)}
    onpointerleave={hidePreview}
    onfocus={(event) => showPreview(session.id, event.currentTarget)}
    onblur={hidePreview}
    data-tip-side="right"
    use:tip={glowing.has(session.id) ? "" : `${icons ? `${session.identity} // ` : ""}${about(session, asking)}`}
  >
    <SeatCard name={session.identity} {code} machine={others.groups.length ? hereLabel : ""} summary={summary(session, asking)} waiting={waiting(session, asking)}>
      {#snippet creature()}
        <span class="avatar">
          <Creature role={role.slug} color={role.color} size={icons || (narrow && !sheet) ? 36 : 28} />
          {#if session.degraded.length}<span class="warn-badge" aria-hidden="true">!</span>{/if}
          {#if session.notices?.length}<span class="notice-badge" aria-hidden="true">{session.notices.length}</span>{/if}
          {#if pinned}<span class="pin-badge" aria-hidden="true"><Icon name="pin" filled size={12} /></span>{/if}
        </span>
      {/snippet}
    </SeatCard>
    {#if session.starting}<span class="row-vine"><Vine seed={spotSeed(5)} shape="rule" sides="end" reach={8} growing counted={false} /></span>{/if}
  </button>
{/snippet}

{#snippet homeButton(labelled: boolean)}
  <button type="button" class={labelled ? "home" : "icon-button rail-button"} aria-label="Home" aria-current={underOverview ? "page" : undefined} use:tip={labelled ? "" : "Home"} onclick={goHome}>
    <Icon name="home" />{#if labelled}<span>Home</span>{/if}
  </button>
{/snippet}

{#snippet hostsGroup()}
  <h3 id="hosts-label">Hosts</h3>
  <div class="hosts">
  <div role="tablist" aria-labelledby="hosts-label" aria-orientation="vertical" tabindex="-1" onkeydown={tablistKeys}>
    {#each machines as row, index (row.host.id)}
      {@const host = row.host}
      {@const selected = row.ids.includes(app.selectedHostId ?? "") && !onScreen}
      <button
        role="tab"
        id={`tab-host-${host.id}`}
        aria-selected={selected}
        aria-controls="main-panel"
        tabindex={host.id === hereHost ? 0 : -1}
        class="tab"
        style:grid-row={index + 1}
        data-kind={kindOf(host)}
        onclick={() => selectHost(host)}
      >
        <span class="dot" aria-hidden="true"></span>
        <span class="text"><span class="name">{row.label}</span><span class="detail">{hostDetail(row)}</span>{#if row.stale[0]}<span class="detail stale">{staleWords(row.stale[0])}</span>{/if}</span>
        {#if kindOf(host) === "checking" || kindOf(host) === "reconnecting"}<span class="row-vine"><Vine seed={4108} shape="rule" sides="end" reach={8} growing={kindOf(host) === "checking" || app.link.state !== "resting"} counted={false} /></span>{/if}
      </button>
    {/each}
  </div>
    <!-- Beside its row on screen, and outside the tablist, which holds tabs only. -->
    {#each machines as row, index (row.host.id)}
      {#if row.stale[0]}
        <button type="button" class="button repair" style:grid-row={index + 1} aria-label={`Fix the direct route to ${row.label}`} onclick={() => fixRoute(row.stale[0]!)}>Fix</button>
      {:else if row.host.status.kind === "unreachable" || retryingHosts.includes(row.host.id)}
        {@const checking = retryingHosts.includes(row.host.id)}
        <button type="button" class="button repair" style:grid-row={index + 1} aria-label={checking ? `Checking ${row.label}` : `Retry ${row.label}`} disabled={checking} onclick={() => askAgain(row.host)}>{checking ? "Checking" : "Retry"}</button>
      {/if}
    {/each}
  </div>
{/snippet}

{#snippet runningGroup(all: boolean)}
  <h2 id="sessions-label" title={pageHint}>Running <span class="count">{live.running.length + (all ? otherCount : 0)}</span></h2>
  <CloseNote />
  {#if hiddenCount}
    <p class="waiting" role="status">{hiddenCount} {hiddenCount === 1 ? "seat is" : "seats are"} hidden.</p>
    <div class="note-actions"><button type="button" class="button" onclick={() => { fadeInNew(nav, '[role="tab"]'); showAllRoles(); }}>Show them</button></div>
  {/if}
  {#if all && others.groups.length && live.running.length}
    <h3>{hereLabel} <span class="count">{live.running.length + besideCount}</span></h3>
  {/if}
  {#if live.running.length === 0 && hiddenCount === 0 && !(all && others.groups.length)}
    <p class="waiting">{narrow ? "No one up here yet." : "No one up here yet. Start a seat below."}</p>
  {:else if live.running.length > 0}
    {@const shown = all ? hereFold.shown : live.running}
    {#if shown.length}
      <div role="tablist" aria-labelledby="sessions-label" aria-orientation="vertical" aria-keyshortcuts="Control+Tab Control+Shift+Tab Meta+Shift+BracketRight Meta+Shift+BracketLeft" tabindex="-1" onkeydown={tablistKeys}>
        {#each shown as session (session.id)}{@render seatTab(session, shown)}{/each}
      </div>
    {/if}
    {#if all && hereFoldedCount}
      <SeatFold machine={hereKey} label={hereLabel || "this machine"} count={hereFoldedCount} open={foldOpen(hereKey)} controls="seats-more-here" ontoggle={() => toggleFold(hereKey)} />
      {#if foldOpen(hereKey) && hereFold.folded.length}
        <div id="seats-more-here" role="tablist" aria-label={`More seats on ${hereLabel || "this machine"}`} aria-orientation="vertical" tabindex="-1" onkeydown={tablistKeys}>
          {#each hereFold.folded as session (session.id)}{@render seatTab(session, hereFold.folded)}{/each}
        </div>
      {/if}
    {/if}
  {/if}
  {#if all}<RemoteSeats groups={others.groups} onopen={openOn} under={underKey} fold />{/if}
{/snippet}

{#snippet failedGroup()}
  {#if live.failed.length}
    <h2 id="failed-label">Launch failed <span class="count">{live.failed.length}</span></h2>
    <div class="failed-rows">
      <div role="tablist" aria-labelledby="failed-label" aria-orientation="vertical" tabindex="-1" onkeydown={tablistKeys}>
        {#each live.failed as session, index (session.id)}{@render seatTab(session, live.failed, index + 1)}{/each}
      </div>
      <!-- Beside its row on screen, and outside the tablist, which holds tabs only. -->
      {#each live.failed as session, index (session.id)}
        <span class="retry-cell" style:grid-row={index + 1}><RetryLaunch {session} /></span>
      {/each}
    </div>
  {/if}
{/snippet}

{#snippet startGroup()}
  <h2 id="start-label" class="fold">
    <button type="button" class="fold-toggle" aria-label="Start a seat" aria-describedby={troubled && !startOpen ? "start-note" : undefined} aria-expanded={startOpen} aria-controls="start-body" onclick={() => (startChoice = !startOpen)}>
      <span class="fold-name">Start a seat</span>
      {#if troubled && !startOpen}<span class="fold-note" id="start-note">{troubled} {troubled === 1 ? "host" : "hosts"} to check</span>{/if}
      <svg class="chevron" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d="M3 6l5 5 5-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
    </button>
  </h2>
  {#if startOpen}
    <div id="start-body">
    {@render hostsGroup()}
    {#if app.attachedHostId || app.knownRoles.length}
    <h3 id="roles-label">Roles to start</h3>
    <div id="start-roles">
      {#if startRoles().length === 0}
        <div class="waiting roster"><span>The roster is on its way up.</span><Vine seed={spotSeed(4)} shape="sprig" growing /></div>
      {:else}
        <div role="tablist" class:chips={sheet} aria-labelledby="roles-label" aria-orientation={sheet ? "horizontal" : "vertical"} tabindex="-1" onkeydown={tablistKeys}>
          {#each startRoles() as role (role.slug)}
            {@const selected = app.selectedRole === role.slug}
            <button
              role="tab"
              id={`tab-role-${role.slug}`}
              aria-selected={selected}
              aria-controls="main-panel"
              tabindex={selected || (!app.selectedRole && role === startRoles()[0]) ? 0 : -1}
              class="tab start"
              style:--accent={role.color}
              onclick={() => openRole(role.slug)}
            >
              <span class="avatar"><Creature role={role.slug} color={role.color} size={24} /></span>
              <span class="text"><span class="name">{role.displayName}</span><span class="detail">{harnesses(role.seats)}</span></span>
            </button>
          {/each}
        </div>
      {/if}
    </div>
    {/if}
    </div>
  {/if}
{/snippet}

<!-- Escape is heard here only because the keys it answers come from controls inside the menu. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<nav bind:this={nav} class="sidebar bark" aria-label="Hosts and sessions" data-link={app.link.state} data-mode={reading ? "reading" : narrow ? "narrow" : icons ? "icons" : "wide"} onkeydown={escape}>
  {#if narrow || reading}
    <!-- With the overview on screen it is the seat list, so the bar does not list them twice. -->
    {#if onScreen || (app.attachedHostId && !overviewShown())}
      <div class="bar" class:on-seat={onScreen}>
        {#if onScreen}
          <!-- A phone on its side keeps a two-button rail, so Home is in the menu there. -->
          {#if app.attachedHostId && !reading}{@render homeButton(false)}{/if}
          <button
            type="button"
            class="switcher"
            bind:this={menuButton}
            style:--accent={currentRole?.color}
            aria-expanded={menuOpen}
            aria-controls="sidebar-menu"
            aria-label={`${current?.identity ?? `Start ${currentRole?.displayName ?? "a seat"}`}. Seats, starting a seat, hosts and settings`}
            onclick={toggleMenu}
          >
            {#if currentRole}<Creature role={currentRole.slug} color={currentRole.color} size={28} />{/if}
            <span class="who">{current?.identity ?? `Start ${currentRole?.displayName ?? "a seat"}`}</span>
            {#if waitingElsewhere && reading}<span class="elsewhere" aria-hidden="true">{waitingElsewhere}<span class="word">&nbsp;waiting</span></span>{/if}
            <svg class="chevron" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d="M3 6l5 5 5-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
          </button>
          <!-- Every seat waiting on Kai, one tap from the seat she is in (COI-6294). -->
          {#if !reading}<NeedsYou />{/if}
          <!-- The seat's view, Send feedback and the rest sit in the sidebar this opens (COI-4088). -->
          <SidebarToggle />
        {:else if app.attachedHostId}
          <div class="seats">{@render runningGroup(false)}{@render failedGroup()}</div>
        {/if}
      </div>
    {/if}
    <!-- Settings is the page on a phone, so the host menu is not stacked above it. -->
    {#if (!onScreen && !app.settingsOpen && !app.configurationOpen && !app.linearOpen && !app.notificationsOpen) || menuOpen}
      <div id="sidebar-menu" class="menu" use:backCloses={menuOpen && closeMenu} data-flow={onScreen ? "sheet" : "page"} style:--menu-top={onScreen ? `${menuTop}px` : undefined}>
        <!-- Where the bar has no Home button, and on another host's page. -->
        {#if app.attachedHostId && (reading ? !underOverview : !onScreen && app.selectedHostId !== app.attachedHostId)}{@render homeButton(true)}{/if}
        <!-- Over a seat the menu is the seat switcher too, since the bar names only the one on screen. -->
        {#if onScreen}
          {#if app.attachedHostId || others.groups.length}{@render runningGroup(true)}{@render failedGroup()}{/if}
        {:else if !overviewShown() && others.groups.length}
          <!-- The overview lists these itself. Any other page with no seat lists them here. -->
          <RemoteSeats groups={others.groups} onopen={openOn} fold />
        {/if}
        {@render startGroup()}
        <!-- Over a seat, Send feedback and Close are in that seat's sidebar (COI-4088). -->
        {#if !onScreen}<div class="feedback"><FeedbackEntry onopen={closeMenu} /></div>{/if}
        <div class="links">
          {#if !underOverview}
            <ConfigurationLink onopen={closeMenu} />
            <SettingsLink onopen={closeMenu} />
          {/if}
          {#if IN_APP}<ReloadLink />{/if}
        </div>
        {#if !onScreen && !overviewShown()}<Wordmark />{/if}
      </div>
    {/if}
  {:else}
    <div class="top">
      {#if !icons}<span class="mark" role="img" aria-label="Treehouse"><img src={canopy()} alt="" width="32" height="32" /></span>{/if}
      <button type="button" class="icon-button shrink" aria-expanded={!icons} aria-label={icons ? "Show the full sidebar" : "Shrink the sidebar to icons"} use:tip={icons ? "Show the full sidebar" : "Shrink the sidebar to icons"} onclick={() => setShrunk(!icons)}><Icon name={icons ? "next" : "prev"} /></button>
    </div>
    {#if app.attachedHostId}{@render homeButton(!icons)}{/if}
    {#if app.attachedHostId || others.groups.length}
      {@render runningGroup(true)}
      {@render failedGroup()}
    {/if}
    {#if icons}
      <span class="foot"></span>
      {#if app.attachedHostId}<button type="button" class="icon-button rail-button" aria-label="Start a seat" use:tip={"Start a seat"} onclick={startFromIcons}><Icon name="plus" /></button>{/if}
      <button type="button" class="icon-button rail-button" aria-label="Settings" use:tip={"Settings"} onclick={openSettings}><Icon name="settings" /></button>
    {:else}
      {@render startGroup()}
      {#if onScreen}<span class="foot"></span>{:else}<div class="feedback foot"><FeedbackEntry /></div>{/if}
      <div class="links"><ConfigurationLink /><SettingsLink /></div>
      {#if !overviewShown()}<Wordmark />{/if}
    {/if}
  {/if}
  <!-- A phone has no vertical edge, so the seat bar's lower edge carries the vine (COI-4130). -->
  {#if narrow && !reading}<span class="bar-edge"><Vine seed={spotSeed(3)} shape="rule" sides="end" reach={12} /></span>{/if}
</nav>
{#if hover && preview}
  {@const hovered = sessionById(hover.id)}
  <SeatPreview {preview} about={hovered ? about(hovered, askLineFor(hovered.id)) : ""} top={hover.top} left={hover.left} color={colorOf(hovered?.role ?? "")} />
{/if}


<style>
  .sidebar { --ground: var(--frame); background-color: var(--ground); width: 280px; flex: none; border-right: 1px solid var(--line); padding: 16px 12px; display: flex; flex-direction: column; gap: 6px; overflow-y: auto; }
  .feedback { margin-top: 14px; padding: 0 2px; }
  /* The footer sits at the bottom, where the Alerts block used to push it. */
  .foot { margin-top: auto; padding-top: 14px; }
  .top { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
  .mark { display: flex; margin: 2px 10px 4px 3px; }
  .shrink { margin-left: auto; }
  .home { flex: none; min-height: 44px; display: flex; align-items: center; gap: 12px; padding: 0 10px; border: none; border-radius: 8px; background: transparent; color: var(--text); font: 600 14px var(--font-body); text-align: left; }
  .home:hover { background: var(--hover); }
  .home[aria-current="page"] { background: var(--selected); box-shadow: inset 0 0 0 1px var(--chip-line); }
  h3 { margin: 8px 10px 2px; font-size: 12px; font-weight: 600; color: var(--text-soft); }
  h2 { margin: 8px 10px 2px; font-family: var(--font-display); font-size: 13px; font-weight: 600; letter-spacing: 0.12em; text-transform: uppercase; color: var(--muted); }
  [role="tablist"] { display: flex; flex-direction: column; gap: 2px; }
  /* The folded row keeps the heading's look, with a 44px target and a chevron that turns when open. */
  h2.fold { margin: 8px 0 0; border-top: 1px solid var(--line); padding-top: 4px; }
  .fold-name { flex: none; }
  .fold-note { flex: 1; min-width: 0; text-align: right; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; font: 400 12px var(--font-body); letter-spacing: 0; text-transform: none; color: var(--warn-text); }
  .fold-toggle .chevron { margin-left: auto; }
  /* A machine is one row, and what fixes its dead route sits at the end of that row. */
  .failed-rows { display: grid; grid-template-columns: minmax(0, 1fr) auto; column-gap: 6px; row-gap: 2px; align-items: center; }
  .failed-rows [role="tablist"] { display: contents; }
  .failed-rows .tab { grid-column: 1; }
  .retry-cell { grid-column: 2; }
  .hosts { display: grid; grid-template-columns: minmax(0, 1fr) auto; column-gap: 6px; row-gap: 2px; align-items: center; }
  .hosts [role="tablist"] { display: contents; }
  .hosts .tab { grid-column: 1; }
  .repair { grid-column: 2; min-width: 44px; border-color: var(--warn); }
  .detail.stale { color: var(--warn-text); }
  /* One footer row, so what is not a seat takes one line. */
  .links { display: flex; gap: 6px; padding-top: 6px; }
  .links:empty { display: none; }
  .links :global(.link) { flex: 1; width: auto; margin-top: 0; text-align: center; font-size: 13px; }
  .fold-toggle { width: 100%; min-height: 44px; display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 0 10px; border: none; border-radius: 8px; background: transparent; color: inherit; font: inherit; letter-spacing: inherit; text-transform: inherit; text-align: left; }
  .fold-toggle:hover { background: var(--hover); }
  .fold-toggle .chevron { flex: none; color: var(--muted); transition: transform 0.15s; }
  .fold-toggle[aria-expanded="true"] .chevron { transform: rotate(180deg); }
  @media (prefers-reduced-motion: reduce) { .fold-toggle .chevron { transition: none; } }
  .note-actions { display: flex; gap: 8px; margin: 4px 10px 8px; }
  .tab:has(.row-vine) { position: relative; }
  .row-vine { position: absolute; left: 10px; right: 10px; bottom: 0; }
  .bar-edge { position: absolute; left: 0; right: 0; bottom: -1px; }
  .roster { display: grid; gap: 6px; }
  .tab { width: 100%; min-height: 48px; display: flex; align-items: center; gap: 12px; padding: 8px 10px; border: none; border-radius: 8px; background: transparent; color: var(--text); text-align: left; }
  .tab:hover { background: var(--hover); }
  .tab[aria-selected="true"] { background: var(--selected); box-shadow: inset 0 0 0 1px var(--chip-line); }
  /* A green line says you are here, and a thin amber outline says a seat needs you (COI-4134). */
  .seat[aria-selected="true"] { background: var(--selected); box-shadow: inset 0 -3px 0 var(--brand); }
  .seat[data-glow="true"] { background: var(--warn-fill); box-shadow: inset 0 0 0 1px var(--warn); }
  .seat[aria-selected="true"][data-glow="true"] { box-shadow: inset 0 0 0 1px var(--warn), inset 0 -3px 0 var(--brand); }
  .dot { width: 10px; height: 10px; border-radius: 5px; background: var(--ok); flex: none; }
  [data-kind="unreachable"] .dot { background: none; border: 2px solid var(--danger); }
  [data-kind="checking"] .dot { background: none; border: 2px solid var(--muted); }
  [data-kind="reconnecting"] .dot { background: none; border: 2px solid var(--warn); }
  [data-kind="reconnecting"] .detail { color: var(--warn-text); }
  /* Colour and the glow drain, the words stay at full contrast. The seats are the last known, not live. */
  [data-link="reconnecting"] .seat .avatar, [data-link="reconnecting"] .seat :global(.ask-badge) { filter: grayscale(1); opacity: 0.6; }
  [data-link="reconnecting"] .seat[data-glow="true"]:not([aria-selected="true"]) { background: transparent; box-shadow: none; }
  .avatar { position: relative; display: inline-flex; flex: none; border-radius: 26%; }
  [data-activity="working"] .avatar::before {
    content: ""; position: absolute; inset: -3px; border-radius: 30%;
    background: conic-gradient(from var(--spin, 0deg), var(--accent), transparent 40%, transparent 60%, var(--accent));
    animation: spin 1.4s linear infinite; z-index: 0;
  }
  [data-activity="working"] .avatar :global(.creature) { position: relative; z-index: 1; }
  [data-activity="unseen"] .avatar::after {
    content: ""; position: absolute; top: -4px; right: -4px; width: 12px; height: 12px;
    border-radius: 6px; background: var(--text); box-shadow: 0 0 0 2px var(--ground);
  }
  [data-activity="asking"] :global(.name), [data-activity="asking"] :global(.summary[data-tone="quiet"] .words),
  [data-activity="stalled"] :global(.summary[data-tone="quiet"] .words) { color: var(--warn-text); }
  @property --spin { syntax: "<angle>"; inherits: false; initial-value: 0deg; }
  @keyframes spin { to { --spin: 360deg; } }
  @media (prefers-reduced-motion: reduce) {
    [data-activity="working"] .avatar::before { animation: none; background: var(--accent); opacity: 0.6; }
  }
  .seat[data-state="failed"] :global(.creature) { box-shadow: inset 0 0 0 2px var(--danger); }
  .text { display: flex; flex-direction: column; min-width: 0; }
  .name { font-weight: 600; font-size: 15px; }
  .count { font-family: var(--font-body); letter-spacing: 0; color: var(--text-soft); }
  .pin-badge {
    position: absolute; top: -5px; left: -5px; z-index: 2; display: inline-flex; align-items: center; justify-content: center;
    width: 18px; height: 18px; border-radius: 9px; background: var(--ground); color: var(--brand); box-shadow: 0 0 0 1px var(--control-line);
  }
  .warn-badge {
    position: absolute; bottom: -4px; right: -3px; z-index: 2; width: 16px; height: 16px;
    border-radius: 8px; background: var(--warn); color: var(--ground); box-shadow: 0 0 0 2px var(--ground);
    font: 700 11px/16px var(--font-body); text-align: center;
  }
  .notice-badge {
    position: absolute; top: -4px; right: -3px; z-index: 2; min-width: 16px; height: 16px; padding: 0 3px; box-sizing: border-box;
    border-radius: 8px; background: var(--warn-fill); color: var(--warn-text); box-shadow: 0 0 0 2px var(--ground);
    font: 700 11px/16px var(--font-body); text-align: center;
  }
  .start { min-height: 44px; padding: 6px 10px; }
  .start .name { font-weight: 400; font-size: 14px; color: var(--text-soft); }
  .start :global(.creature) { opacity: 0.7; }
  .start[aria-selected="true"] { background: color-mix(in srgb, var(--accent) 14%, var(--ground)); box-shadow: inset 0 0 0 1px var(--accent); }
  .detail { font-size: 12px; color: var(--muted); }
  [data-kind="unreachable"] .detail { color: var(--danger-detail); }
  .detail, .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .waiting { margin: 0 10px; color: var(--muted); font-size: 14px; }

  /* Shrunk to icons (COI-4717): a column of seats, each named to a screen reader and on hover, and nothing moves. */
  .sidebar[data-mode="icons"] { width: 68px; padding: 8px 6px; align-items: stretch; scrollbar-width: none; }
  /* Full height, under the build stamp's row (COI-4717). */
  .sidebar:is([data-mode="wide"], [data-mode="icons"]) { margin-top: calc(-1 * var(--top-clear)); padding-top: calc(16px + var(--top-clear)); }
  /* A phone has no sidebar, and half a screen of bark reads as a fault. */
  .sidebar[data-mode="narrow"] { background-image: none; }
  .sidebar[data-mode="icons"] { padding-top: calc(8px + var(--top-clear)); }
  .sidebar[data-mode="icons"] :is(h2, .text, .row-vine, .waiting, .note-actions), .sidebar[data-mode="icons"] .seat :global(:is(.title, .summary, .machine)) { display: none; }
  .sidebar[data-mode="icons"] .seat :global(.card) { display: flex; flex: none; }
  .sidebar[data-mode="icons"] :is(.shrink, .rail-button) { align-self: center; flex: none; }
  .sidebar[data-mode="icons"] .shrink { margin: 0 auto 4px; }
  .sidebar[data-mode="icons"] .tab { justify-content: center; flex: none; padding: 6px 0; }
  .sidebar[data-mode="icons"] [aria-labelledby="failed-label"] { margin-top: 8px; padding-top: 8px; border-top: 1px solid var(--line); }
  .sidebar[data-mode="icons"] [data-activity="working"] .avatar::before { animation: none; background: var(--accent); opacity: 0.6; }

  /* A phone: one row of seats and a Menu button, so the terminal gets the screen. Hosts, roles and alerts open over it. */
  @media (max-width: 720px) {
    .sidebar { width: auto; flex: none; position: relative; z-index: 7; padding: 0; gap: 0; overflow: visible; border-right: none; border-bottom: 1px solid transparent; }
    .bar { display: flex; align-items: center; gap: 8px; min-height: 56px; padding: 4px 8px 4px 12px; background: var(--ground); }
    .bar.on-seat { min-height: 48px; padding: 2px 8px; }
    .bar .icon-button { border-color: var(--control-line); }
    .switcher { flex: 1; min-width: 0; min-height: 44px; padding: 0 10px; display: flex; align-items: center; gap: 10px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font-weight: 600; text-align: left; }
    .switcher[aria-expanded="true"] { border-color: var(--accent, var(--brand)); background: var(--selected); }
    .switcher .who { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-family: var(--font-display); font-size: 16px; }
    .elsewhere { flex: none; font-size: 12px; padding: 1px 8px; border-radius: 999px; background: var(--warn); color: var(--ground); }
    .chevron { flex: none; color: var(--muted); }
    .seats { flex: 1; min-width: 0; display: flex; align-items: center; gap: 8px; overflow-x: auto; scrollbar-width: none; }
    .seats h2 { display: none; }
    .seats [role="tablist"] { flex-direction: row; gap: 8px; }
    .seats .tab { width: auto; flex: none; }
    .seats .waiting { margin: 0 4px; }
    /* A chip is narrow enough to leave the next one showing at its edge. */
    .seats .seat :global(.card) { width: 200px; }
    /* COI-3741: the seat menu is its own screen under the bar, with nothing of the seat showing. */
    .menu[data-flow="sheet"] { position: fixed; top: var(--menu-top, 49px); left: 0; right: 0; bottom: 0; overflow-y: auto; overscroll-behavior: contain; padding: 0 max(8px, var(--safe-right)) calc(12px + var(--bottom-clear)) max(8px, var(--safe-left)); background: var(--ground); }
    /* With no seat on screen the lists are the page: today's rows, tight, above the host's own panel.
       Everything sits on the cards' gutter and the last block clears the gesture bar (COI-3907). */
    .menu[data-flow="page"] { padding: 4px 0 calc(var(--bottom-clear) + 16px); display: flex; flex-direction: column; gap: 4px; }
    .menu[data-flow="page"] > :is(.feedback, .links, :global(.by)) { margin-inline: var(--gutter); width: auto; }
    .menu[data-flow="page"] > .feedback { padding: 0; margin-top: 8px; }
    .menu[data-flow="page"] > :not(.feedback, .links, :global(.by)) { padding-inline: var(--gutter); }
  }

  :is(.sidebar[data-mode="wide"], .menu[data-flow="sheet"]) .seat { min-height: 44px; padding: 6px 8px; }

  /* The seat sheet, phone and landscape drawer alike: roles in one sideways row. */
  .menu[data-flow="sheet"] { display: flex; flex-direction: column; gap: 4px; }
  .menu[data-flow="sheet"] > * { flex: none; }
  .menu[data-flow="sheet"] > .links { margin-top: auto; }
  .menu[data-flow="sheet"] .chips { flex-direction: row; gap: 8px; overflow-x: auto; padding: 2px 10px 8px; scrollbar-width: none; }
  .menu[data-flow="sheet"] .chips .tab { flex: none; width: 92px; min-height: 76px; flex-direction: column; justify-content: center; gap: 4px; padding: 6px 4px; text-align: center; border: 1px solid var(--line); }
  .menu[data-flow="sheet"] .chips .tab[aria-selected="true"] { border-color: var(--accent); }
  .menu[data-flow="sheet"] .chips .text { align-items: center; }
  .menu[data-flow="sheet"] .chips .name { font-size: 12px; line-height: 1.2; white-space: normal; text-align: center; overflow: visible; }
  .menu[data-flow="sheet"] .chips .detail { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }

  /* Reading view, a phone on its side: the bar becomes a rail, so the seat keeps the full height. Chosen in script, since the width is past the phone breakpoint. */
  .sidebar[data-mode="reading"] { width: 52px; flex: none; position: relative; z-index: 7; padding: 0; gap: 0; overflow: visible; border-right: 1px solid var(--line); border-bottom: none; }
  .sidebar[data-mode="reading"] .bar { flex-direction: column; align-items: center; min-height: 0; height: 100%; padding: 4px; }
  .sidebar[data-mode="reading"] .switcher { flex: none; width: 44px; min-height: 44px; padding: 0; justify-content: center; position: relative; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; }
  .sidebar[data-mode="reading"] .switcher[aria-expanded="true"] { border-color: var(--accent, var(--brand)); background: var(--selected); }
  .sidebar[data-mode="reading"] :is(.who, .chevron, .elsewhere .word) { display: none; }
  .sidebar[data-mode="reading"] .elsewhere { position: absolute; top: -4px; right: -4px; min-width: 18px; padding: 0 4px; font-size: 11px; line-height: 18px; text-align: center; border-radius: 9px; background: var(--warn); color: var(--ground); }
  .sidebar[data-mode="reading"] .menu[data-flow="sheet"] { position: fixed; top: var(--top-clear); bottom: 0; left: calc(var(--safe-left) + 52px); right: 0; max-height: none; overflow-y: auto; padding: 0 max(8px, var(--safe-right)) calc(12px + var(--bottom-clear)) 8px; background: var(--ground); }
  .menu[data-flow="sheet"] { animation: drop-in 180ms var(--ease-arrive); }
</style>
