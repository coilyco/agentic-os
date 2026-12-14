<script lang="ts">
  import { backCloses } from "../lib/back.svelte";
  import { onMount, tick } from "svelte";
  import { canopy } from "../lib/theme.svelte";
  import { loadSidebarIcons, storeSidebarIcons } from "../lib/sidebar-icons";
  import Icon from "./Icon.svelte";
  import Creature from "./Creature.svelte";
  import Wordmark from "./Wordmark.svelte";
  import CloseNote from "./CloseNote.svelte";
  import ConfigurationLink from "./ConfigurationLink.svelte";
  import SettingsLink from "./SettingsLink.svelte";
  import FeedbackEntry from "./FeedbackEntry.svelte";
  import SidebarToggle from "./SidebarToggle.svelte";
  import SeatPreview from "./SeatPreview.svelte";
  import Vine from "./Vine.svelte";
  import { spotSeed } from "../lib/vine";
  import { app, startRoles, askLineFor, asksOf, colorOf, glowSeats, layout, needsKaiIds, overviewShown, pinnedNow, reopenDead, dismissDead, showAllRoles, openByPerson, openSettings, reconnecting, selectHost, selectRole, sessionById, waitingSeats } from "../lib/app.svelte";
  import { previewFor } from "../lib/preview";
  import { tip } from "../lib/tip";
  import type { Host, Session } from "../lib/protocol";
  import { MACHINE_KIND_LABEL } from "../lib/machine-kind";
  import { stateWithAge } from "../lib/age";
  import { limitText } from "../lib/usage-limit";
  import { deadDetail } from "../lib/dead-seats";
  import { activityFlag, activityWords } from "../lib/seat-activity";
  import { splitHidden } from "../lib/hidden-roles";
  import { hostRunning, orderSessions, roleFor, seatsText, sessionCode, sessionLabel, splitSessions } from "../lib/sessions";
  import { tablistKeys } from "../lib/tabs";

  // A hidden role's quiet seats leave the list. One that needs Kai, is pinned or is open stays.
  const split = $derived(splitHidden(orderSessions(app.sessions, app.roles, pinnedNow), app.hiddenRoles, (seat) => seat.state === "failed" || pinnedNow(seat) || needs.has(seat.id) || seat.id === app.selectedSession));
  const live = $derived(splitSessions(split.shown));
  const hiddenCount = $derived(split.hidden.length);
  const onScreen = $derived(Boolean(app.selectedSession || app.selectedRole));
  const glowing = $derived(new Set(app.alerts.visual ? glowSeats().map((seat) => seat.sessionId) : []));
  // On a phone the one seat on screen is named here and nowhere else, and the rest waits behind it.
  const current = $derived(sessionById(app.selectedSession));
  const currentRole = $derived(current ? roleFor(current, app.roles) : startRoles().find((role) => role.slug === app.selectedRole));
  const waitingElsewhere = $derived(waitingSeats().filter((seat) => seat.sessionId !== app.selectedSession).length);
  // A phone on its side reads one seat edge to edge. The list and bar fold into a rail, and the lists open beside it.
  const reading = $derived(layout.reading && onScreen);
  // The host tab that holds the tab stop, even while a seat is on screen.
  const hereHost = $derived(app.selectedHostId ?? app.hosts[0]?.id);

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

  // A phone does not repeat under the overview what its header says: the host, Roles and Settings (COI-4133).
  // The logo screen has no header, so it keeps the last two. A lone chip there only led back to the seats.
  const hostSaid = $derived(overviewShown() && app.hosts.length === 1);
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
    document.querySelector<HTMLElement>('#sidebar-menu [role="tab"][tabindex="0"]')?.focus();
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
    shrunk = next;
    storeSidebarIcons(next);
    hover = null;
  }
  async function startFromIcons(): Promise<void> {
    setShrunk(false);
    startOpen = true;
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

  // With a seat open the roles to start fold to one row, and a person unfolds them in place.
  // A different seat folds them again, so what was opened for one seat does not follow to the next.
  let startOpen = $state(false);
  const startFolded = $derived(Boolean(app.selectedSession) && !startOpen);
  $effect(() => {
    void app.selectedSession;
    startOpen = false;
  });

  function openRole(slug: string): void {
    selectRole(slug);
    closeMenu();
  }

  // The attached host's state is its link, not the probe that found it.
  const kindOf = (host: Host): string => (reconnecting() && host.id === app.attachedHostId ? "reconnecting" : host.status.kind);

  // The kind leads, so a narrow row cuts the status before it cuts the kind.
  function hostDetail(host: Host): string {
    const status = hostStatus(host);
    return host.machineKind ? `${MACHINE_KIND_LABEL[host.machineKind]} // ${status}` : status;
  }

  function hostStatus(host: Host): string {
    if (kindOf(host) === "reconnecting") return app.link.state === "resting" ? "not answering" : "reconnecting";
    const running = hostRunning(host, app.attachedHostId, app.sessions);
    if (host.brokered) return host.status.kind === "online" ? (running === null ? "online" : `${seatsText(running, host.seatLimit)} running`) : "offline";
    if (running !== null) return host.found ? `${seatsText(running, host.seatLimit)} running, found on tailnet` : `${seatsText(running, host.seatLimit)} running`;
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
    if (session.pending) return `${session.pending} ${session.pending === 1 ? "message" : "messages"} waiting`;
    // A seat still starting has written nothing yet, so there is no quiet time to count.
    return stateWithAge(session.state, session.starting ? undefined : session.quietSince, now);
  }

  function activity(session: Session, asking: string | null): string {
    if (session.state === "failed") return "failed";
    if (asking || opened.has(session.id)) return "asking";
    if (app.unseen[session.id]) return "unseen";
    return session.state;
  }

  function harnesses(seats: { key: string }[]): string {
    return seats.length ? `on ${seats.map((seat) => seat.key).join(", ")}` : "no seat on this host";
  }
</script>

<!-- One tab stop per group: the selected tab, else the group's first. -->
{#snippet seatTab(session: Session, group: Session[])}
  {@const role = roleFor(session, app.roles)}
  {@const selected = app.selectedSession === session.id}
  {@const code = session.given ? "" : sessionCode(session)}
  {@const asking = askLineFor(session.id)}
  {@const stop = group.some((each) => each.id === app.selectedSession) ? selected : session === group[0]}
  {@const pinned = pinnedNow(session)}
  <!-- A row is only the way into a seat. What acts on a seat lives inside it (COI-4050, COI-4421). -->
  <button
    role="tab"
    id={`tab-session-${session.id}`}
    aria-selected={selected}
    aria-controls="main-panel"
    aria-label={sessionLabel(session, role, [pinned ? "pinned" : "", stateText(session, asking), activityWords(session.activity, now, session.stateSince)].filter(Boolean).join(", "))}
    tabindex={stop ? 0 : -1}
    class="tab seat"
    data-state={session.state}
    data-activity={activity(session, asking)}
    data-degraded={session.degraded.length > 0}
    data-glow={glowing.has(session.id)}
    aria-describedby={hover?.id === session.id && preview ? "seat-preview" : undefined}
    style:--accent={role.color}
    onclick={() => openSession(session.id)}
    onpointerenter={(event) => showPreview(session.id, event.currentTarget)}
    onpointerleave={hidePreview}
    onfocus={(event) => showPreview(session.id, event.currentTarget)}
    onblur={hidePreview}
    use:tip={icons && !glowing.has(session.id) ? `${session.identity}, ${stateText(session, asking)}` : ""}
  >
    <span class="avatar">
      <Creature role={role.slug} color={role.color} size={36} />
      {#if session.degraded.length}<span class="warn-badge" aria-hidden="true">!</span>{/if}
      {#if pinned}<span class="pin-badge" aria-hidden="true"><Icon name="pin" filled size={12} /></span>{/if}
    </span>
    <span class="text">
      <span class="name-row">
        <span class="name">{session.identity}</span>
        <span class="harness mono">{session.seat}</span>
        {#if code}<span class="code-inline mono">{code}</span>{/if}
      </span>
      <span class="detail">{code ? `${role.displayName} // ${code}` : role.displayName}</span>
      <span class="detail state-text" data-limited={limitShown(session, asking)}>{stateText(session, asking)}</span>
      {#if session.activity}
        {@const flag = activityFlag(session.activity, now, session.stateSince)}
        <span class="activity" data-stale={flag !== ""}>
          <span class="line">{session.activity.text}</span>
          {#if flag}<span class="age">{flag}</span>{/if}
        </span>
      {/if}
      {#if session.degraded.length}
        <span class="degraded">started without {session.degraded.join(", ")}</span>
      {/if}
    </span>
    {#if session.starting}<span class="row-vine"><Vine seed={spotSeed(5)} shape="rule" sides="end" reach={8} growing counted={false} /></span>{/if}
  </button>
{/snippet}

{#snippet hostsGroup()}
  <h2 id="hosts-label">Hosts</h2>
  <div role="tablist" aria-labelledby="hosts-label" aria-orientation="vertical" tabindex="-1" onkeydown={tablistKeys}>
    {#each app.hosts as host (host.id)}
      {@const selected = app.selectedHostId === host.id && !onScreen}
      <button
        role="tab"
        id={`tab-host-${host.id}`}
        aria-selected={selected}
        aria-controls="main-panel"
        tabindex={host.id === hereHost ? 0 : -1}
        class="tab"
        data-kind={kindOf(host)}
        onclick={() => selectHost(host)}
      >
        <span class="dot" aria-hidden="true"></span>
        <span class="text"><span class="name">{host.label}</span><span class="detail">{hostDetail(host)}</span></span>
        {#if kindOf(host) === "checking" || kindOf(host) === "reconnecting"}<span class="row-vine"><Vine seed={4108} shape="rule" sides="end" reach={8} growing={kindOf(host) === "checking" || app.link.state !== "resting"} counted={false} /></span>{/if}
      </button>
    {/each}
  </div>
{/snippet}

{#snippet runningGroup()}
  <h2 id="sessions-label" title={pageHint}>Running <span class="count">{live.running.length}</span></h2>
  <CloseNote />
  {#if hiddenCount}
    <p class="waiting" role="status">{hiddenCount} {hiddenCount === 1 ? "seat is" : "seats are"} hidden.</p>
    <div class="note-actions"><button type="button" onclick={showAllRoles}>Show them</button></div>
  {/if}
  {#if live.running.length === 0 && hiddenCount === 0}
    <p class="waiting">{narrow ? "No one up here yet." : "No one up here yet. Start a seat below."}</p>
  {:else if live.running.length > 0}
    <div role="tablist" aria-labelledby="sessions-label" aria-orientation="vertical" aria-keyshortcuts="Control+Tab Control+Shift+Tab Meta+Shift+BracketRight Meta+Shift+BracketLeft" tabindex="-1" onkeydown={tablistKeys}>
      {#each live.running as session (session.id)}{@render seatTab(session, live.running)}{/each}
    </div>
  {/if}
{/snippet}

{#snippet failedGroup()}
  {#if live.failed.length}
    <h2 id="failed-label">Launch failed <span class="count">{live.failed.length}</span></h2>
    <div role="tablist" aria-labelledby="failed-label" aria-orientation="vertical" tabindex="-1" onkeydown={tablistKeys}>
      {#each live.failed as session (session.id)}{@render seatTab(session, live.failed)}{/each}
    </div>
  {/if}
{/snippet}

{#snippet deadGroup()}
  {#if app.deadSeats.length}
    {@const canReopen = !!app.connection?.reopenSeat && app.connection.canReopen === true && app.typing.allowed && !reconnecting()}
    {@const canDismiss = !!app.connection?.dismissSeat && app.connection.canDismiss === true && app.typing.allowed && !reconnecting()}
    <h2 id="dead-label">Dead <span class="count">{app.deadSeats.length}</span></h2>
    <ul class="dead" aria-labelledby="dead-label">
      {#each app.deadSeats as seat (`${seat.name}@${seat.ref}`)}
        <li>
          <span class="text"><span class="name">{seat.identity}</span><span class="detail">{deadDetail(app.roles.find((role) => role.slug === seat.role)?.displayName ?? seat.role, seat.endedAt, now)}</span></span>
          {#if canReopen}<button type="button" class="icon-button" aria-label={`Reopen ${seat.identity}`} use:tip={`Reopen ${seat.identity}`} onclick={() => reopenDead(seat)}><Icon name="reopen" /></button>{/if}
          {#if canDismiss}<button type="button" class="icon-button" aria-label={`Close ${seat.identity}, off the Dead list`} use:tip={`Close ${seat.identity}, off the Dead list`} onclick={(event) => dismissDead(seat, event.currentTarget, "sessions-label")}><Icon name="close" /></button>{/if}
        </li>
      {/each}
    </ul>
  {/if}
{/snippet}

{#snippet startGroup()}
  {#if app.selectedSession}
    <h2 id="start-label" class="fold">
      <button type="button" class="fold-toggle" aria-expanded={startOpen} aria-controls="start-roles" onclick={() => (startOpen = !startOpen)}>
        <span>Start a seat</span>
        <svg class="chevron" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d="M3 6l5 5 5-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
      </button>
    </h2>
  {:else}
    <h2 id="start-label">Start a seat</h2>
  {/if}
  {#if !startFolded}
    <div id="start-roles">
      {#if startRoles().length === 0}
        <div class="waiting roster"><span>The roster is on its way up.</span><Vine seed={spotSeed(4)} shape="sprig" growing /></div>
      {:else}
        <div role="tablist" class:chips={sheet} aria-labelledby="start-label" aria-orientation={sheet ? "horizontal" : "vertical"} tabindex="-1" onkeydown={tablistKeys}>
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
{/snippet}

<!-- Escape is heard here only because the keys it answers come from controls inside the menu. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<nav bind:this={nav} class="sidebar" aria-label="Hosts and sessions" data-link={app.link.state} data-mode={reading ? "reading" : narrow ? "narrow" : icons ? "icons" : "wide"} onkeydown={escape}>
  {#if narrow || reading}
    <!-- With the overview on screen it is the seat list, so the bar does not list them twice. -->
    {#if onScreen || (app.attachedHostId && !overviewShown())}
      <div class="bar" class:on-seat={onScreen}>
        {#if onScreen}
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
            {#if waitingElsewhere}<span class="elsewhere" aria-hidden="true">{waitingElsewhere}<span class="word">&nbsp;waiting</span></span>{/if}
            <svg class="chevron" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d="M3 6l5 5 5-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
          </button>
          <!-- The seat's view, Send feedback and the rest sit in the sidebar this opens (COI-4088). -->
          <SidebarToggle />
        {:else if app.attachedHostId}
          <!-- Chips only: a dead list here sat off to the side and set the bar's height (COI-4027). -->
          <div class="seats">{@render runningGroup()}{@render failedGroup()}</div>
        {/if}
      </div>
    {/if}
    <!-- Settings is the page on a phone, so the host menu is not stacked above it. -->
    {#if (!onScreen && !app.settingsOpen && !app.configurationOpen) || menuOpen}
      <div id="sidebar-menu" class="menu" use:backCloses={menuOpen && closeMenu} data-flow={onScreen ? "sheet" : "page"} style:--menu-top={onScreen ? `${menuTop}px` : undefined}>
        <!-- Over a seat the menu is the seat switcher too, since the bar names only the one on screen. -->
        {#if onScreen}
          {#if app.attachedHostId}{@render runningGroup()}{@render failedGroup()}{@render deadGroup()}{/if}
          {#if app.attachedHostId || app.knownRoles.length}{@render startGroup()}{/if}
          {@render hostsGroup()}
        {:else}
          {#if app.attachedHostId && !overviewShown()}{@render deadGroup()}{/if}
          {#if !hostSaid}{@render hostsGroup()}{/if}
          {#if app.attachedHostId || app.knownRoles.length}{@render startGroup()}{/if}
        {/if}
        <!-- Over a seat, Send feedback and Close are in that seat's sidebar (COI-4088). -->
        {#if !onScreen}<div class="feedback"><FeedbackEntry onopen={closeMenu} /></div>{/if}
        {#if !underOverview}
          <ConfigurationLink onopen={closeMenu} />
          <SettingsLink onopen={closeMenu} />
        {/if}
        {#if onScreen || !overviewShown()}<Wordmark />{/if}
      </div>
    {/if}
  {:else}
    <div class="top">
      {#if !icons}<span class="mark" role="img" aria-label="Treehouse"><img src={canopy()} alt="" width="32" height="32" /></span>{/if}
      <button type="button" class="icon-button shrink" aria-expanded={!icons} aria-label={icons ? "Show the full sidebar" : "Shrink the sidebar to icons"} use:tip={icons ? "Show the full sidebar" : "Shrink the sidebar to icons"} onclick={() => setShrunk(!icons)}><Icon name={icons ? "next" : "prev"} /></button>
    </div>
    {#if !icons}{@render hostsGroup()}{/if}
    {#if app.attachedHostId}
      {@render runningGroup()}
      {@render failedGroup()}
      {#if !icons}{@render deadGroup()}{/if}
    {/if}
    {#if icons}
      <span class="foot"></span>
      {#if app.attachedHostId}<button type="button" class="icon-button rail-button" aria-label="Start a seat" use:tip={"Start a seat"} onclick={startFromIcons}><Icon name="plus" /></button>{/if}
      <button type="button" class="icon-button rail-button" aria-label="Settings" use:tip={"Settings"} onclick={openSettings}><Icon name="settings" /></button>
    {:else}
      {#if app.attachedHostId || app.knownRoles.length}{@render startGroup()}{/if}
      {#if onScreen}<span class="foot"></span>{:else}<div class="feedback foot"><FeedbackEntry /></div>{/if}
      <ConfigurationLink />
      <SettingsLink />
      {#if !overviewShown()}<Wordmark />{/if}
    {/if}
  {/if}
  <!-- A phone has no vertical edge, so the seat bar's lower edge carries the vine (COI-4130). -->
  {#if narrow && !reading}<span class="bar-edge"><Vine seed={spotSeed(3)} shape="rule" sides="end" reach={12} /></span>{/if}
</nav>
{#if hover && preview}
  <SeatPreview {preview} top={hover.top} left={hover.left} color={colorOf(sessionById(hover.id)?.role ?? "")} />
{/if}


<style>
  .sidebar { width: 280px; flex: none; border-right: 1px solid var(--line); padding: 16px 12px; display: flex; flex-direction: column; gap: 6px; overflow-y: auto; }
  .feedback { margin-top: 14px; padding: 0 2px; }
  /* The footer sits at the bottom, where the Alerts block used to push it. */
  .foot { margin-top: auto; padding-top: 14px; }
  .top { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
  .mark { display: flex; margin: 2px 10px 4px 3px; }
  .shrink { margin-left: auto; }
  h2 { margin: 14px 10px 4px; font-family: var(--font-display); font-size: 13px; font-weight: 600; letter-spacing: 0.12em; text-transform: uppercase; color: var(--muted); }
  [role="tablist"] { display: flex; flex-direction: column; gap: 2px; }
  /* The folded row keeps the heading's look, with a 44px target and a chevron that turns when open. */
  h2.fold { margin: 14px 0 0; }
  .fold-toggle { width: 100%; min-height: 44px; display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 0 10px; border: none; border-radius: 8px; background: transparent; color: inherit; font: inherit; letter-spacing: inherit; text-transform: inherit; text-align: left; }
  .fold-toggle:hover { background: var(--hover); }
  .fold-toggle .chevron { flex: none; color: var(--muted); transition: transform 0.15s; }
  .fold-toggle[aria-expanded="true"] .chevron { transform: rotate(180deg); }
  @media (prefers-reduced-motion: reduce) { .fold-toggle .chevron { transition: none; } }
  .note-actions { display: flex; gap: 8px; margin: 4px 10px 8px; }
  .note-actions button { min-height: 44px; padding: 0 14px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 600 13px var(--font-body); }
  .dead { list-style: none; margin: 0 0 8px; padding: 0; }
  .dead li { display: flex; align-items: center; margin: 0 0 6px; min-height: 52px; padding: 0 4px 0 10px; border: 1px dashed var(--line); border-radius: 8px; }
  .dead .text { display: flex; flex-direction: column; min-width: 0; flex: 1; }
  .dead .name { color: var(--text); font: 600 14px var(--font-body); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .dead .detail { color: var(--muted); font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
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
  [data-link="reconnecting"] .seat .avatar { filter: grayscale(1); opacity: 0.6; }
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
  [data-activity="asking"] .name { color: var(--warn-text); }
  [data-activity="asking"] .avatar::after {
    content: "?"; position: absolute; top: -6px; right: -6px; width: 18px; height: 18px;
    border-radius: 9px; background: var(--warn); color: var(--ground); box-shadow: 0 0 0 2px var(--ground);
    font: 700 12px/18px var(--font-body); text-align: center;
  }
  @property --spin { syntax: "<angle>"; inherits: false; initial-value: 0deg; }
  @keyframes spin { to { --spin: 360deg; } }
  @media (prefers-reduced-motion: reduce) {
    [data-activity="working"] .avatar::before { animation: none; background: var(--accent); opacity: 0.6; }
  }
  .seat[data-state="failed"] :global(.creature) { box-shadow: inset 0 0 0 2px var(--danger); }
  .text { display: flex; flex-direction: column; min-width: 0; }
  .name { font-weight: 600; font-size: 15px; }
  /* The harness tag wraps onto a second line the cap clips, so a long name stays whole and the tag is what gives way (COI-3562). */
  .name-row { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2em 6px; min-width: 0; max-height: 1.5em; overflow: hidden; }
  .harness { flex: none; font-size: 11px; padding: 1px 6px; border-radius: 4px; border: 1px solid var(--control-line); color: var(--text-soft); }
  .code-inline { display: none; font-size: 11px; color: var(--muted); }
  .state-text { color: var(--text-soft); }
  [data-activity="unseen"] .state-text { color: var(--text); }
  [data-activity="asking"] .state-text { color: var(--warn-text); }
  .state-text[data-limited="true"] { color: var(--warn-text); }
  .count { font-family: var(--font-body); letter-spacing: 0; color: var(--text-soft); }
  /* One line, cut with an ellipsis. Past a few minutes the text mutes and the age stays whole. */
  .activity { display: flex; align-items: baseline; gap: 6px; min-width: 0; font-size: 12px; color: var(--text-soft); }
  .activity .line { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .activity .age { flex: none; color: var(--muted); }
  .activity[data-stale="true"] .line { color: var(--muted); }
  .degraded { font-size: 12px; color: var(--warn-text); }
  .degraded::before { content: "! "; font-weight: 700; color: var(--warn); }
  .pin-badge {
    position: absolute; top: -5px; left: -5px; z-index: 2; display: inline-flex; align-items: center; justify-content: center;
    width: 18px; height: 18px; border-radius: 9px; background: var(--ground); color: var(--brand); box-shadow: 0 0 0 1px var(--control-line);
  }
  .warn-badge {
    position: absolute; bottom: -4px; right: -4px; z-index: 2; width: 16px; height: 16px;
    border-radius: 8px; background: var(--warn); color: var(--ground); box-shadow: 0 0 0 2px var(--ground);
    font: 700 11px/16px var(--font-body); text-align: center;
  }
  .start { min-height: 44px; padding: 6px 10px; }
  .start .name { font-weight: 400; font-size: 14px; color: var(--text-soft); }
  .start :global(.creature) { opacity: 0.7; }
  .start[aria-selected="true"] { background: color-mix(in srgb, var(--accent) 14%, var(--ground)); box-shadow: inset 0 0 0 1px var(--accent); }
  .detail { font-size: 12px; color: var(--muted); }
  [data-kind="unreachable"] .detail, [data-state="failed"] .detail { color: var(--danger-detail); }
  .detail, .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .waiting { margin: 0 10px; color: var(--muted); font-size: 14px; }

  /* Shrunk to icons (COI-4717): a column of seats, each named to a screen reader and on hover, and nothing moves. */
  .sidebar[data-mode="icons"] { width: 68px; padding: 8px 6px; align-items: stretch; scrollbar-width: none; }
  .sidebar[data-mode="icons"] :is(h2, .text, .row-vine, .waiting, .note-actions) { display: none; }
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
    .seats .detail, .seats .degraded { display: none; }
    /* A chip grows to carry the line, and no further, so the next chip still shows at the edge. */
    .seats .activity { max-width: 190px; }
    /* Name over harness and code, so a chip is narrow enough to leave the next one showing at its edge. */
    .seats .name-row { display: grid; grid-template-columns: auto auto 1fr; column-gap: 6px; align-items: baseline; row-gap: 6px; max-height: none; overflow: visible; }
    .seats .name { grid-column: 1 / -1; font-size: 14px; line-height: 1.2; }
    .seats .harness { padding: 0; border: none; font-size: 11px; color: var(--muted); }
    .seats .code-inline { display: inline; }
    /* COI-3741: the seat menu is its own screen under the bar, with nothing of the seat showing. */
    .menu[data-flow="sheet"] { position: fixed; top: var(--menu-top, 49px); left: 0; right: 0; bottom: 0; overflow-y: auto; overscroll-behavior: contain; padding: 0 max(8px, var(--safe-right)) calc(12px + var(--bottom-clear)) max(8px, var(--safe-left)); background: var(--ground); }
    /* With no seat on screen the lists are the page: today's rows, tight, above the host's own panel.
       Everything sits on the cards' gutter and the last block clears the gesture bar (COI-3907). */
    .menu[data-flow="page"] { padding: 4px 0 calc(var(--bottom-clear) + 16px); display: flex; flex-direction: column; gap: 4px; }
    .menu[data-flow="page"] > :is(.feedback, :global(.link), :global(.by)) { margin-inline: var(--gutter); width: auto; }
    .menu[data-flow="page"] > .feedback { padding: 0; margin-top: 8px; }
    .menu[data-flow="page"] h2, .menu[data-flow="page"] .detail { display: none; }
    .menu[data-flow="page"] [role="tablist"] { flex-direction: row; overflow-x: auto; padding: 0 var(--gutter); scrollbar-width: none; }
    .menu[data-flow="page"] .tab { width: auto; flex: none; }
    .menu[data-flow="page"] .waiting { display: none; }
    /* With no overview the Dead list is the page's own, under the bar on the cards' gutter. */
    .menu[data-flow="page"] #dead-label { display: block; margin: 8px var(--gutter) 2px; }
    .menu[data-flow="page"] .dead li { margin-inline: var(--gutter); }
  }

  /* The seat sheet, phone and landscape drawer alike: two-line seats, roles in one sideways row, alerts and hosts folded. */
  .menu[data-flow="sheet"] .seat .text { flex-direction: row; flex-wrap: wrap; column-gap: 8px; }
  .menu[data-flow="sheet"] .seat .name-row { flex-basis: 100%; }
  .menu[data-flow="sheet"] .seat .state-text { order: 1; }
  .menu[data-flow="sheet"] .seat .text > .detail:not(.state-text) { order: 2; }
  .menu[data-flow="sheet"] .seat .text > .detail:not(.state-text)::before { content: "// "; }
  .menu[data-flow="sheet"] .seat .activity { order: 3; flex-basis: 100%; }
  .menu[data-flow="sheet"] .seat .degraded { order: 4; flex-basis: 100%; }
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
</style>
