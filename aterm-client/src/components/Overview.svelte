<script lang="ts">
  import { daemonsOf, machineRows, routeOf, type MachineRow } from "../lib/machine-rows";
  import { atPrompt, machineKey, otherSeats, rolePinned, withoutHidden, type SeatGroup } from "../lib/machine-seats";
  import { onlyPinned } from "../lib/overview-scope";
  import { scope, setShowAll } from "../lib/overview-scope.svelte";
  import { hasOtherMachines, machineSections, type MachineSection } from "../lib/machine-pins";
  import { machinePins, toggleMachinePin } from "../lib/machine-pins.svelte";
  import MachineFold from "./MachineFold.svelte";
  import RemoteSeats from "./RemoteSeats.svelte";
  import { onMount } from "svelte";
  import Wordmark from "./Wordmark.svelte";
  import CloseNote from "./CloseNote.svelte";
  import CloseSeat from "./CloseSeat.svelte";
  import Creature from "./Creature.svelte";
  import EmptyCanopy from "./EmptyCanopy.svelte";
  import { canopy } from "../lib/theme.svelte";
  import Icon from "./Icon.svelte";
  import HostedPagesList from "./HostedPagesList.svelte";
  import PagesList from "./PagesList.svelte";
  import SeatSearch from "./SeatSearch.svelte";
  import Widgets from "./Widgets.svelte";
  import WaitingOnYou from "./WaitingOnYou.svelte";
  import RetryLaunch from "./RetryLaunch.svelte";
  import { app, askLineFor, askTitleFor, openByPerson, openConfiguration, openLinear, openNotifications, openSeatOn, openSettings, openWaiting, pinnedNow, seatsOverview, selectedHost, showAllRoles, showLogo } from "../lib/app.svelte";
  import { ageText, stalledAtStart, stalledText } from "../lib/age";
  import { limitText } from "../lib/usage-limit";
  import { groupOf, type StateKey } from "../lib/overview";
  import type { Session } from "../lib/protocol";
  import { tip } from "../lib/tip";
  import { seatMenuOn } from "../lib/seat-menu.svelte";
  import { activityFlag } from "../lib/seat-activity";
  import { pushSections } from "../lib/pushlog-view.svelte";
  import { seatSummary, type Summary } from "../lib/seat-summary";
  import SeatCard from "./SeatCard.svelte";
  import { orderSessions, roleFor, sessionLabel, splitSessions } from "../lib/sessions";

  // Where the app rests: every seat, sorted by what it wants of Kai. The host is a label.
  const host = $derived(selectedHost());
  const machine = $derived(machineRows(app.hosts, app.attachedHostId, app.selectedHostId).find((row) => row.host.id === host?.id));
  // A phone has no sidebar list beside this, so other machines' seats are listed here.
  const others = $derived(withoutHidden(otherSeats(machineRows(app.hosts, app.attachedHostId, app.selectedHostId), app.attachedHostId), app.hiddenRoles).groups);
  // Times count up on their own, so the rows are redrawn every ten seconds.
  let now = $state(Date.now());
  $effect(() => {
    const timer = setInterval(() => (now = Date.now()), 10_000);
    return () => clearInterval(timer);
  });
  // Shared with keyboard paging, so the two orders never drift.
  const view = $derived(seatsOverview(now));
  // Only a host whose welcome lists `linear-records` offers the screen, and `arrived` says the welcome came.
  const needsYou = $derived(pushSections().needs.length);
  const linearOffered = $derived(app.feedbackHost.arrived && !!app.connection?.linear);
  const needs = $derived(view.needs);
  const split = $derived(view.split);
  // A pinned row still says what its seat wants of Kai.
  const context = $derived(view.context);
  // Pinned is the rest state (COI-6385). A waiting seat that is not pinned is in Waiting on you, not here.
  const groups = $derived(scope.all ? view.groups : onlyPinned(view.groups, pinnedNow));
  const roles = $derived(app.roles.length ? app.roles : app.knownRoles);
  // Another machine's pins go unread, so its role's own default is what pins its seats (see pins.md).
  const showOthers = (list: SeatGroup[]): SeatGroup[] =>
    scope.all ? list : list.map((group) => ({ ...group, sessions: group.sessions.filter((seat) => rolePinned(seat, roles) || seat.state === "failed") })).filter((group) => group.listing !== "listed" || group.sessions.length > 0);
  // A failed launch stays listed on pinned, but it is not a pinned seat, so it is not counted as one.
  const pinnedCount = $derived(view.groups.reduce((sum, group) => sum + group.seats.filter(pinnedNow).length, 0) + others.reduce((sum, group) => sum + group.sessions.filter((seat) => rolePinned(seat, roles)).length, 0));
  // The attached machine's other daemons list under this page's own name for it.
  const here = $derived(machineRows(app.hosts, app.attachedHostId, app.selectedHostId).find((row) => row.ids.includes(app.attachedHostId ?? "")));
  const beside = $derived(here ? others.filter((group) => group.machine === machineKey(here)) : []);
  const running = $derived(splitSessions(app.sessions).running.length);
  // Machines are pinned open or folded away. One flat page while this is the only machine.
  const answering = (row: MachineRow): boolean => daemonsOf(row).some((daemon) => [daemon.host, ...daemon.also].some((each) => each.kind === "daemon" && each.status.kind === "online"));
  const sections = $derived(machineSections(machineRows(app.hosts, app.attachedHostId, app.selectedHostId), app.attachedHostId, machinePins.list, answering));
  const multi = $derived(hasOtherMachines(sections));
  // A machine's fold flips the page's own default: while only pinned seats are listed, a machine that has some is open.
  let unfolded = $state<string[]>([]);
  const flipFold = (key: string): void => {
    unfolded = unfolded.includes(key) ? unfolded.filter((each) => each !== key) : [...unfolded, key];
  };
  const seatsOf = (key: string) => others.filter((group) => group.machine === key);
  const runningOn = (key: string): number => seatsOf(key).reduce((sum, group) => sum + splitSessions(group.sessions).running.length, 0);
  const waitingOn = (key: string): number => seatsOf(key).reduce((sum, group) => sum + group.sessions.filter(atPrompt).length, 0);
  const countText = (count: number): string => `${count} ${count === 1 ? "seat" : "seats"} running`;
  function detailOf(section: MachineSection): string {
    if (section.attached) return countText(running + runningOn(section.key));
    if (!answering(section.row)) return section.row.host.status.kind === "checking" ? "checking" : "not answering";
    const groups = seatsOf(section.key);
    if (groups.some((group) => group.listing === "locked")) return "locked";
    if (groups.some((group) => group.listing === "failed")) return "seats not listed";
    if (groups.some((group) => group.listing === "asking")) return "asking for its seats";
    return countText(runningOn(section.key));
  }
  // The stylesheet's own breakpoint, as the list tracks it, since Close stacks under a row on a phone.
  let narrow = $state(typeof matchMedia === "function" && matchMedia("(max-width: 720px)").matches);
  onMount(() => {
    const query = matchMedia("(max-width: 720px)");
    const read = () => (narrow = query.matches);
    read();
    query.addEventListener("change", read);
    return () => query.removeEventListener("change", read);
  });
  // Counted where they are listed, which is under the overview on a narrow screen.
  const total = $derived(running + (narrow || multi ? beside.reduce((sum, group) => sum + splitSessions(group.sessions).running.length, 0) : 0));

  function since(session: Session): string {
    const from = session.stateSince ?? session.quietSince;
    return from === undefined ? "" : ageText(Math.max(0, (now - from) / 1000));
  }

  /** What Kai can do, else how long the seat has been so. Read aloud and in the tooltip. */
  function status(session: Session, key: StateKey): string {
    if (session.state === "failed") return "launch failed";
    if (key === "needs" && askLineFor(session.id)) return "Answer";
    if (stalledAtStart(session, now)) return `${stalledText(session)} ${since(session)}`.trim();
    if (key === "needs") return "Open";
    if (session.limit) return limitText(session.limit, now);
    if (key === "working") return since(session);
    const age = since(session);
    if (app.unseen[session.id]) return age ? `your turn ${age}` : "your turn";
    return age ? `idle ${age}` : "idle";
  }

  /** The summary under the name: what it says it is doing, else its last reply, else its state. */
  function summary(session: Session, key: StateKey): Summary {
    const title = key === "needs" ? askTitleFor(session.id) : null;
    const asking = key === "needs" ? askLineFor(session.id) : null;
    return seatSummary({
      failure: session.state === "failed" ? (session.failure ?? "It did not start.") : undefined,
      // The ask title outranks the seat's own line, so Waiting says what the seat waits for.
      blocked: title ?? (key !== "needs" && session.limit ? limitText(session.limit, now) : undefined),
      said: session.activity && { text: session.activity.text, old: activityFlag(session.activity, now, session.stateSince) },
      lastReply: session.lastReply,
      state: asking ?? (key === "working" ? `working ${since(session)}`.trim() : status(session, key)),
    });
  }

  function about(session: Session, key: StateKey): string {
    return [`${roleFor(session, app.roles).displayName} on ${session.seat}`, status(session, key)].filter(Boolean).join(" // ");
  }

  function name(session: Session, key: StateKey, title: string): string {
    const role = roleFor(session, app.roles);
    return sessionLabel(session, role, [title, status(session, key), summary(session, key).text].filter(Boolean).join(", "));
  }
</script>

{#snippet attached()}
  {#if groups.length === 0 && split.hidden.length === 0 && view.groups.length === 0}
    <EmptyCanopy line="No one is up in the tree yet." detail={`Nothing is running on ${host?.label ?? "this host"}. Start a seat from the roles in the list.`} />
  {:else if groups.length === 0 && !scope.all && view.groups.length > 0}
    <p class="note" role="status">No pinned seat is up on {host?.label ?? "this host"}. <button type="button" class="button entry" onclick={() => setShowAll(true)}>Show all seats</button></p>
  {/if}

  <!-- A phone has no sidebar list beside this, so a Close's answer is said here. -->
  {#if narrow}<div><CloseNote /></div>{/if}

  {#each groups as group (group.key)}
    <section class="group" data-group={group.key} aria-labelledby={`overview-${group.key}`}>
      <h2 id={`overview-${group.key}`}>{group.title} <span class="n">{group.seats.length}</span></h2>
      <ul>
        {#each group.seats as session (session.id)}
          {@const role = roleFor(session, app.roles)}
          {@const key = group.key === "pinned" ? groupOf(session, context) : group.key}
          <li class="row" data-group={key} data-seat={session.id} style:--accent={role.color}>
            <button type="button" class="open" aria-label={name(session, key, group.title)} use:tip={about(session, key)} use:seatMenuOn={{ session, open: () => (key === "needs" ? openWaiting(session.id) : openByPerson(session.id)) }} onclick={() => (key === "needs" ? openWaiting(session.id) : openByPerson(session.id))}>
              <SeatCard name={session.identity} machine={multi ? (machine?.label ?? host?.label ?? "") : ""} summary={summary(session, key)} waiting={key === "needs"}>
                {#snippet creature()}<Creature role={role.slug} color={role.color} size={36} />{/snippet}
              </SeatCard>
            </button>
            {#if key === "done"}<CloseSeat {session} needsKai={needs.has(session.id)} where="row" />{/if}
            {#if session.state === "failed"}<div class="retry-line"><RetryLaunch {session} /></div>{/if}
          </li>
        {/each}
      </ul>
    </section>
  {/each}
  {#if scope.all && split.hidden.length}
    <p class="hidden-note" role="status">{split.hidden.length} {split.hidden.length === 1 ? "seat is" : "seats are"} hidden. <button type="button" class="button primary entry" onclick={showAllRoles}>Show them</button></p>
  {/if}
{/snippet}

<section class="overview" aria-labelledby="overview-title">
  <!-- The big mark, faint and still behind the page, as the empty canopy has it (COI-4139). -->
  <div class="backdrop" aria-hidden="true"><img src={canopy()} alt="" /></div>
  <button type="button" class="logo" aria-label="Treehouse. Logo screen" onclick={showLogo}><Wordmark size="hero" inline /></button>
  <header>
    <div class="who">
      <h1 id="overview-title" class="th-heading">Seats</h1>
      <p class="host">{machine?.label ?? host?.label ?? ""} // {total} {total === 1 ? "seat" : "seats"}</p>
    </div>
    <!-- One row, and the row wraps whole under the title when 320px has no room beside it. -->
    <div class="entries">
      {#if linearOffered}<button type="button" class="button entry" onclick={openLinear}>Linear</button>{/if}
      <button type="button" class="button entry" onclick={() => openNotifications()}>Notifications{#if needsYou}<span class="count" aria-label={`, ${needsYou} need you`}> {needsYou}</span>{/if}</button>
      <button type="button" class="button entry" onclick={openConfiguration}>Roles</button>
      <button type="button" class="button entry" onclick={openSettings}>Settings</button>
    </div>
    {#if machine?.also.length}<p class="host also">Also reached: {machine.also.map((each) => `${each.label} (${routeOf(each)})`).join(", ")}.</p>{/if}
  </header>

  {#if app.notice}<p class="note" role="status">{app.notice}</p>{/if}

  <WaitingOnYou {now} />

  <!-- Pinned is the rest state. All is one tap away and stays chosen on this device (COI-6385). -->
  <div class="scope" role="group" aria-label="Seats to list">
    <button type="button" class="button" aria-pressed={!scope.all} onclick={() => setShowAll(false)}>Pinned <span class="n">{pinnedCount}</span></button>
    <button type="button" class="button" aria-pressed={scope.all} onclick={() => setShowAll(true)}>All <span class="n">{total}</span></button>
  </div>

  <SeatSearch />

  <PagesList headingId="overview-pages" />
  <Widgets />

  {#if multi}
    {#each sections as section (section.key)}
      <MachineFold
        id={section.key}
        label={section.row.label}
        detail={detailOf(section)}
        waiting={section.attached ? needs.size + waitingOn(section.key) : waitingOn(section.key)}
        pinned={section.pinned}
        locked={section.expanded}
        open={unfolded.includes(section.key) !== (!scope.all && showOthers(seatsOf(section.key)).some((group) => group.sessions.length > 0))}
        ontoggle={() => flipFold(section.key)}
        onpin={() => toggleMachinePin(section.row)}
      >
        {#if section.attached}
          {@render attached()}
          {#if showOthers(beside).length}<RemoteSeats groups={showOthers(beside)} under={section.key} onopen={(group, session) => openSeatOn(group.host, session.id)} />{/if}
        {:else if showOthers(seatsOf(section.key)).length}
          <RemoteSeats groups={showOthers(seatsOf(section.key))} under={section.key} onopen={(group, session) => openSeatOn(group.host, session.id)} />
        {:else}
          <p class="note">{answering(section.row) ? (seatsOf(section.key).length ? "No pinned seat is up here." : "No one is up here.") : "This machine is not answering."}</p>
        {/if}
      </MachineFold>
    {/each}
  {:else}
    {@render attached()}
  {/if}
  <!-- Signed in, published pages are in "Pages for you" above, so this is only the way in. -->
  {#if app.accounts.status !== "signed-in"}<HostedPagesList compact />{/if}
  {#if !multi && narrow && showOthers(others).length}
    <div><RemoteSeats groups={showOthers(others)} under={here && machineKey(here)} onopen={(group, session) => openSeatOn(group.host, session.id)} /></div>
  {/if}
</section>

<style>
  .overview { isolation: isolate; flex: 1; min-width: 0; max-width: 760px; width: 100%; margin: 0 auto; padding: 20px var(--gutter) 32px; display: flex; flex-direction: column; gap: 18px; }
  /* Kept in view as the page scrolls, and out of the flow, so it takes no room and no gap. */
  .backdrop { position: sticky; top: 0; z-index: -1; height: 0; margin-bottom: -18px; pointer-events: none; }
  .backdrop img { display: block; width: min(100%, 460px); height: auto; margin: 72px auto 0; opacity: 0.08; }
  :global(:root[data-theme="light"]) .backdrop img { opacity: 0.11; }
  header { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
  .who { flex: 1 1 120px; min-width: 0; }
  .host { margin: 2px 0 0; font-size: 13px; color: var(--muted); overflow-wrap: anywhere; }
  .also { flex-basis: 100%; }
  .logo { align-self: flex-start; max-width: 100%; min-height: 44px; padding: 4px; margin: -4px; border: none; border-radius: 12px; background: transparent; color: inherit; text-align: left; }
  .entry { flex: none; font-size: 14px; }
  .entries { flex: none; margin-left: auto; display: flex; gap: 8px; }
  .logo:focus-visible, .open:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .note { margin: 0; color: var(--text-soft); font-size: 14px; }
  .scope { display: flex; gap: 8px; }
  .scope .button[aria-pressed="true"] { border-color: var(--brand); box-shadow: inset 0 0 0 1px var(--brand); }
  .scope .n { font-weight: 400; color: var(--muted); }
  .hidden-note { margin: 0; font-size: 14px; color: var(--muted); display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  .group { display: flex; flex-direction: column; gap: 6px; }
  h2 { margin: 0 4px; font-family: var(--font-display); font-size: 13px; font-weight: 600; letter-spacing: 0.12em; text-transform: uppercase; color: var(--muted); }
  .group[data-group="needs"] h2 { color: var(--warn-text); }
  .n { margin-left: 4px; font-weight: 400; }
  ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 6px; }
  .row { position: relative; display: flex; flex-wrap: wrap; align-items: center; min-width: 0; border-radius: 10px; border: 1px solid var(--line); background: var(--terminal); }
  .row:has(.open:hover) { border-color: var(--brand); }
  /* Close takes the top corner, so the summary under it keeps the card's full width. */
  .row > :global(.icon-button) { position: absolute; top: 4px; right: 4px; }
  .row:has(> :global(.icon-button)) .open :global(.title) { padding-right: 44px; }
  .open { flex: 1; min-width: 0; min-height: 54px; display: flex; padding: 8px 12px; border: none; border-radius: 9px; background: transparent; color: var(--text); text-align: left; font: inherit; }
  /* The same faint tint and thin outline a waiting seat gets in the list, so the two read as one thing. */
  /* Retry sits under the reason, at the right, so the reason keeps the card's width. */
  .retry-line { flex: 1 0 100%; display: flex; justify-content: flex-end; padding: 0 8px 8px; }
  .row[data-group="needs"] { background: var(--warn-fill); box-shadow: inset 0 0 0 1px var(--warn); }
  .row[data-group="needs"] :global(.summary[data-tone="quiet"] .words) { color: var(--warn-text); }
  /* On a phone the host and role rows follow straight on, so the list does not end in a hole. */
  @media (max-width: 720px) {
    .overview { padding-bottom: 12px; }
  }
</style>
