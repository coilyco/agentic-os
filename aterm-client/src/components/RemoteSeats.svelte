<script lang="ts">
  import Creature from "./Creature.svelte";
  import { app, needsKaiIds, unlockSeatList } from "../lib/app.svelte";
  import { atPrompt, remoteStateText, rolePinned, type SeatGroup } from "../lib/machine-seats";
  import { activityFlag } from "../lib/seat-activity";
  import { roleFor, sessionLabel, splitSessions } from "../lib/sessions";
  import { seatSummary } from "../lib/seat-summary";
  import { tip } from "../lib/tip";
  import SeatCard from "./SeatCard.svelte";
  import { tablistKeys } from "../lib/tabs";
  import type { Session } from "../lib/protocol";
  import SeatFold from "./SeatFold.svelte";
  import { splitFold } from "../lib/seat-fold";
  import { foldOpen, toggleFold } from "../lib/seat-fold.svelte";

  // `under` is the machine the caller already headed, over its attached daemon's seats.
  // `fold` is the sidebar's: the overview folds whole machines itself, so it lists every seat.
  const needs = $derived(needsKaiIds());
  let { groups, onopen, under, fold = false }: { groups: SeatGroup[]; onopen: (group: SeatGroup, session: Session) => void; under?: string | undefined; fold?: boolean } = $props();

  // One heading per machine, over the seats of each of its daemons.
  const blocks = $derived(
    groups.reduce<{ machine: string; label: string; groups: SeatGroup[] }[]>((list, group) => {
      const last = list.at(-1);
      if (last?.machine === group.machine) last.groups.push(group);
      else list.push({ machine: group.machine, label: group.label, groups: [group] });
      return list;
    }, []),
  );
  const running = (held: SeatGroup[]): number => held.reduce((sum, group) => sum + splitSessions(group.sessions).running.length, 0);

  let now = $state(Date.now());
  $effect(() => {
    const timer = setInterval(() => (now = Date.now()), 10_000);
    return () => clearInterval(timer);
  });

  const roles = $derived(app.roles.length ? app.roles : app.knownRoles);
</script>

<!-- One list of rows. A machine lists the seats its roles pin by default and folds the rest behind a count (COI-5263). -->
{#snippet rows(group: SeatGroup, sessions: Session[], label: { by?: string; plain?: string }, id?: string)}
  <div {id} role="tablist" aria-labelledby={label.by} aria-label={label.plain} aria-orientation="vertical" tabindex="-1" onkeydown={tablistKeys}>
    {#each sessions as session, index (session.id)}
      {@const role = roleFor(session, roles)}
      {@const state = remoteStateText(session, now)}
      {@const flag = session.activity ? activityFlag(session.activity, now, session.stateSince) : ""}
      <button
        type="button"
        role="tab"
        id={`tab-remote-${group.host.id}-${session.id}`}
        aria-selected="false"
        aria-controls="main-panel"
        aria-label={sessionLabel(session, role, [`on ${group.label}`, state, session.activity?.text].filter(Boolean).join(", "))}
        tabindex={index === 0 ? 0 : -1}
        class="row"
        data-asking={atPrompt(session)}
        onclick={() => onopen(group, session)}
        use:tip={`${role.displayName} on ${session.seat} // ${state}`}
      >
        <SeatCard name={session.identity} role={role.displayName} machine={group.label} waiting={atPrompt(session)} summary={seatSummary({
          failure: session.state === "failed" ? (session.failure ?? "It did not start.") : undefined,
          blocked: session.limit ? state : undefined,
          said: session.activity && { text: session.activity.text, old: flag },
          lastReply: session.lastReply,
          state,
        })}>
          {#snippet creature()}<Creature role={role.slug} color={role.color} size={28} />{/snippet}
        </SeatCard>
      </button>
    {/each}
  </div>
{/snippet}


{#each blocks as block (block.machine)}
  {@const parts = block.groups.map((group) => ({ group, ...splitFold(group.sessions, (seat) => !fold || rolePinned(seat, roles) || atPrompt(seat) || needs.has(seat.id)) }))}
  {@const folded = parts.flatMap((part) => part.folded)}
  {@const open = foldOpen(block.machine)}
  {@const lead = block.machine !== under}
  <div class="group">
    {#if lead}
      <h3 id={`seats-on-${block.machine}`}>{block.label}{#if block.groups.some((group) => group.listing === "listed")} <span class="count">{running(block.groups)}</span>{/if}</h3>
    {/if}
    {#each parts as part, at (part.group.host.id)}
      <!-- A machine's daemons share one notice, so two daemons on one machine say it once. -->
      {@const again = parts.findIndex((each) => each.group.listing === part.group.listing) !== at}
      {#if part.group.listing === "asking"}
        {#if !again}<p class="said" role="status">Asking for its seats.</p>{/if}
      {:else if part.group.listing === "failed"}
        {#if !again}<p class="said" role="status">Its seats could not be listed. This list asks again on its own.</p>{/if}
      {:else if part.group.listing === "locked"}
        {#if !again}
          <p class="said" role="status">Locked, so its seats are hidden.</p>
          <button type="button" class="button unlock" onclick={() => unlockSeatList()}>{app.accounts.restored ? "Sign in to unlock" : "Unlock"}</button>
        {/if}
      {:else if part.shown.length}
        {@render rows(part.group, part.shown, lead ? { by: `seats-on-${block.machine}` } : { plain: `More seats on ${block.label}` })}
      {/if}
    {/each}
    <!-- The attached machine's own row is in the sidebar, which holds this machine's one fold. -->
    {#if lead && folded.length}
      <SeatFold machine={block.machine} label={block.label} count={folded.length} {open} controls={`seats-more-${block.machine}`} ontoggle={() => toggleFold(block.machine)} />
    {/if}
    {#if open}
      {#each parts as part (part.group.host.id)}
        {#if part.folded.length}{@render rows(part.group, part.folded, { plain: `More seats on ${block.label}` }, lead ? `seats-more-${block.machine}` : undefined)}{/if}
      {/each}
    {/if}
  </div>
{/each}

<style>
  h3 { margin: 10px 10px 2px; font-size: 12px; font-weight: 600; color: var(--text-soft); }
  .count { margin-left: 0.35em; color: var(--muted); font-weight: 400; }
  .said { margin: 0 10px; font-size: 13px; color: var(--muted); }
  .unlock { margin: 4px 10px; min-height: 44px; align-self: flex-start; }
  [role="tablist"] { display: flex; flex-direction: column; gap: 2px; }
  .row { width: 100%; min-height: 44px; display: flex; padding: 6px 8px; border: none; border-radius: 8px; background: transparent; color: var(--text); text-align: left; }
  .row:hover { background: var(--hover); }
  .row[data-asking="true"] { background: var(--warn-fill); box-shadow: inset 0 0 0 1px var(--warn); }
</style>
