<script lang="ts">
  import { onMount } from "svelte";
  import ByCoilyco from "./ByCoilyco.svelte";
  import CloseNote from "./CloseNote.svelte";
  import CloseSeat from "./CloseSeat.svelte";
  import Creature from "./Creature.svelte";
  import EmptyCanopy from "./EmptyCanopy.svelte";
  import Icon from "./Icon.svelte";
  import HostedPagesList from "./HostedPagesList.svelte";
  import PagesList from "./PagesList.svelte";
  import SeatSearch from "./SeatSearch.svelte";
  import { app, askLineFor, openByPerson, openConfiguration, openPage, openSettings, pinnedNow, reconnecting, reopenDead, dismissDead, seatsOverview, selectedHost, showAllRoles, showLogo } from "../lib/app.svelte";
  import { deadDetail } from "../lib/dead-seats";
  import { pageRows } from "../lib/artifact-pages";
  import { ageText } from "../lib/age";
  import { limitText } from "../lib/usage-limit";
  import { groupOf, type StateKey } from "../lib/overview";
  import type { Session } from "../lib/protocol";
  import { tip } from "../lib/tip";
  import { activityFlag } from "../lib/seat-activity";
  import { orderSessions, roleFor, sessionLabel, splitSessions } from "../lib/sessions";

  // Where the app rests (COI-3518): every seat, sorted by what it wants of Kai. The host is a label.
  const host = $derived(selectedHost());
  // Shared with keyboard paging, so the two orders never drift (COI-3946).
  const view = $derived(seatsOverview());
  const needs = $derived(view.needs);
  const split = $derived(view.split);
  // A pinned row still says what its seat wants of Kai (COI-3908).
  const context = $derived(view.context);
  const groups = $derived(view.groups);
  const running = $derived(splitSessions(app.sessions).running.length);
  const pages = $derived(pageRows(Object.values(app.artifacts), app.sessions));
  const canReopen = $derived(!!app.connection?.reopenSeat && app.connection.canReopen === true && app.typing.allowed && !reconnecting());
  const canDismiss = $derived(!!app.connection?.dismissSeat && app.connection.canDismiss === true && app.typing.allowed && !reconnecting());
  // The stylesheet's own breakpoint, as the list tracks it, since Close stacks under a row on a phone.
  let narrow = $state(typeof matchMedia === "function" && matchMedia("(max-width: 720px)").matches);
  onMount(() => {
    const query = matchMedia("(max-width: 720px)");
    const read = () => (narrow = query.matches);
    read();
    query.addEventListener("change", read);
    return () => query.removeEventListener("change", read);
  });

  // Times count up on their own, so the rows are redrawn every ten seconds.
  let now = $state(Date.now());
  $effect(() => {
    const timer = setInterval(() => (now = Date.now()), 10_000);
    return () => clearInterval(timer);
  });

  function since(session: Session): string {
    const from = session.stateSince ?? session.quietSince;
    return from === undefined ? "" : ageText(Math.max(0, (now - from) / 1000));
  }

  /** The words at the right of a row: what Kai can do, else how long it has been so. */
  function trailing(session: Session, key: StateKey): string {
    if (session.state === "failed") return "launch failed";
    if (key === "needs") return askLineFor(session.id) ? "Answer" : "Open";
    if (session.limit) return limitText(session.limit, now);
    if (key === "working") return since(session);
    const age = since(session);
    if (app.unseen[session.id]) return age ? `your turn ${age}` : "your turn";
    return age ? `idle ${age}` : "idle";
  }

  /** The one line under the name: what the seat asks, else what it says it is doing, else its last reply. */
  function line(session: Session, key: StateKey): { text: string; old: string } {
    const asking = key === "needs" ? askLineFor(session.id) : null;
    if (asking) return { text: asking, old: "" };
    if (session.state === "failed") return { text: session.failure ?? "It did not start.", old: "" };
    if (session.activity) return { text: session.activity.text, old: activityFlag(session.activity, now, session.stateSince) };
    return { text: session.lastReply ?? "", old: "" };
  }

  function name(session: Session, key: StateKey, title: string): string {
    const role = roleFor(session, app.roles);
    const said = line(session, key);
    return sessionLabel(session, role, [title, trailing(session, key), said.text].filter(Boolean).join(", "));
  }
</script>

<section class="overview" aria-labelledby="overview-title">
  <button type="button" class="logo" aria-label="Treehouse by coilyco. Logo screen" onclick={showLogo}><ByCoilyco size="hero" inline /></button>
  <header>
    <div class="who">
      <h1 id="overview-title">Seats</h1>
      <p class="host">{host?.label ?? ""} // {running} {running === 1 ? "seat" : "seats"}</p>
    </div>
    <!-- One row, and the row wraps whole under the title when 320px has no room beside it. -->
    <div class="entries">
      <button type="button" class="button primary entry" onclick={openConfiguration}>Roles</button>
      <button type="button" class="button primary entry" onclick={openSettings}>Settings</button>
    </div>
  </header>

  {#if app.notice}<p class="note" role="status">{app.notice}</p>{/if}

  <SeatSearch />

  {#if pages.length}<PagesList rows={pages} onopen={openPage} headingId="overview-pages" />{/if}

  {#if groups.length === 0 && split.hidden.length === 0}
    <EmptyCanopy line="No one is up in the tree yet." detail={`Nothing is running on ${host?.label ?? "this host"}. Start a seat from the roles in the list.`} />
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
          {@const said = line(session, key)}
          <li class="row" data-group={key} data-seat={session.id} style:--accent={role.color}>
            <button type="button" class="open" aria-label={name(session, key, group.title)} onclick={() => openByPerson(session.id)}>
              <Creature role={role.slug} color={role.color} size={36} />
              <span class="text">
                <span class="top"><span class="name">{session.identity}</span><span class="role">{role.displayName}</span></span>
                {#if said.text}
                  <span class="line" data-stale={said.old !== ""}><span class="said">{said.text}</span>{#if said.old}<span class="old">{said.old}</span>{/if}</span>
                {/if}
              </span>
              <span class="act" data-act={key === "needs"} data-limited={key !== "needs" && session.state !== "failed" && !!session.limit}>{trailing(session, key)}</span>
            </button>
            {#if key === "done"}<CloseSeat {session} needsKai={needs.has(session.id)} where="row" />{/if}
          </li>
        {/each}
      </ul>
    </section>
  {/each}
  {#if app.deadSeats.length}
    <section class="group" data-group="dead" aria-labelledby="overview-dead">
      <h2 id="overview-dead">Dead <span class="n">{app.deadSeats.length}</span></h2>
      <ul class="dead">
        {#each app.deadSeats as seat (`${seat.name}@${seat.ref}`)}
          {@const role = app.roles.find((each) => each.slug === seat.role)}
          <li class="row">
            <span class="gone">
              <span class="text">
                <span class="top"><span class="name">{seat.identity}</span></span>
                <span class="line"><span class="said">{deadDetail(role?.displayName ?? seat.role, seat.endedAt, now)}</span></span>
              </span>
            </span>
            {#if canReopen}<button type="button" class="icon-button" aria-label={`Reopen ${seat.identity}`} use:tip={`Reopen ${seat.identity}`} onclick={() => reopenDead(seat)}><Icon name="reopen" /></button>{/if}
            {#if canDismiss}<button type="button" class="icon-button" aria-label={`Close ${seat.identity}, off the Dead list`} use:tip={`Close ${seat.identity}, off the Dead list`} onclick={(event) => dismissDead(seat, event.currentTarget, "overview-title")}><Icon name="close" /></button>{/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}
  {#if split.hidden.length}
    <p class="hidden-note" role="status">{split.hidden.length} {split.hidden.length === 1 ? "seat is" : "seats are"} hidden. <button type="button" class="button primary entry" onclick={showAllRoles}>Show them</button></p>
  {/if}
  <HostedPagesList compact />
</section>

<style>
  .overview { flex: 1; min-width: 0; max-width: 760px; width: 100%; margin: 0 auto; padding: 20px var(--gutter) 32px; display: flex; flex-direction: column; gap: 18px; }
  header { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
  .who { flex: 1 1 120px; min-width: 0; }
  h1 { margin: 0; font-family: var(--font-display); font-weight: 600; font-size: 20px; line-height: 1.1; }
  .host { margin: 2px 0 0; font-size: 13px; color: var(--muted); overflow-wrap: anywhere; }
  .logo { align-self: flex-start; max-width: 100%; min-height: 44px; padding: 4px; margin: -4px; border: none; border-radius: 12px; background: transparent; color: inherit; text-align: left; }
  .entry { flex: none; font-size: 14px; }
  .entries { flex: none; margin-left: auto; display: flex; gap: 8px; }
  .logo:focus-visible, .open:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .note { margin: 0; color: var(--text-soft); font-size: 14px; }
  .hidden-note { margin: 0; font-size: 14px; color: var(--muted); display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  .group { display: flex; flex-direction: column; gap: 6px; }
  h2 { margin: 0 4px; font-family: var(--font-display); font-size: 13px; font-weight: 600; letter-spacing: 0.12em; text-transform: uppercase; color: var(--muted); }
  .group[data-group="needs"] h2 { color: var(--warn-text); }
  .n { margin-left: 4px; font-weight: 400; }
  ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 6px; }
  .row { display: flex; flex-wrap: wrap; align-items: center; min-width: 0; border-radius: 10px; border: 1px solid var(--line); background: var(--terminal); }
  .row:has(.open:hover) { border-color: var(--brand); }
  .row > :global(.icon-button) { margin-right: 4px; }
  .open { flex: 1; min-width: 0; min-height: 54px; display: flex; align-items: center; gap: 12px; padding: 8px 12px; border: none; border-radius: 9px; background: transparent; color: var(--text); text-align: left; font: inherit; }
  .dead .row { border-style: dashed; background: transparent; }
  .gone { flex: 1; min-width: 0; min-height: 54px; display: flex; align-items: center; padding: 8px 12px; color: var(--text); }
  /* The same faint tint and thin outline a waiting seat gets in the list, so the two read as one thing. */
  .row[data-group="needs"] { background: var(--warn-fill); box-shadow: inset 0 0 0 1px var(--warn); }
  .text { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .top { display: flex; align-items: baseline; gap: 8px; min-width: 0; }
  .name { font-weight: 600; font-size: 15px; white-space: nowrap; }
  .role { font-size: 12px; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .line { display: flex; gap: 8px; min-width: 0; font-size: 13px; color: var(--text-soft); }
  .said { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .line[data-stale="true"] .said { color: var(--muted); }
  .old { flex: none; color: var(--muted); }
  .act { flex: none; max-width: 40%; font-size: 13px; color: var(--muted); text-align: right; overflow-wrap: anywhere; }
  .act[data-act="true"] { color: var(--warn-text); font-weight: 700; }
  .act[data-limited="true"] { color: var(--warn-text); white-space: nowrap; }
  /* On a phone the host and role rows follow straight on, so the list does not end in a hole. */
  @media (max-width: 720px) {
    .overview { padding-bottom: 12px; }
  }
  @media (max-width: 420px) {
    .act { max-width: 34%; }
    /* The Close icon is inside the card, so the role takes its own line to stay readable. */
    .top { flex-wrap: wrap; row-gap: 0; }
    .role { max-width: 100%; }
  }
</style>
