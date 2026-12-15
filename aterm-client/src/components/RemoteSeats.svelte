<script lang="ts">
  import Creature from "./Creature.svelte";
  import { app } from "../lib/app.svelte";
  import { atPrompt, remoteStateText, type SeatGroup } from "../lib/machine-seats";
  import { activityFlag } from "../lib/seat-activity";
  import { roleFor, sessionLabel, splitSessions } from "../lib/sessions";
  import { tablistKeys } from "../lib/tabs";
  import type { Session } from "../lib/protocol";

  // `under` is the machine the caller already headed, over its attached daemon's seats.
  let { groups, onopen, under }: { groups: SeatGroup[]; onopen: (group: SeatGroup, session: Session) => void; under?: string | undefined } = $props();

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

{#each blocks as block (block.machine)}
  <div class="group">
    {#if block.machine !== under}
      <h3 id={`seats-on-${block.machine}`}>{block.label}{#if block.groups.some((group) => group.listing === "listed")} <span class="count">{running(block.groups)}</span>{/if}</h3>
    {/if}
    {#each block.groups as group (group.host.id)}
      {#if group.listing === "asking"}
        <p class="said" role="status">Asking for its seats.</p>
      {:else if group.listing === "failed"}
        <p class="said" role="status">Its seats could not be listed. This list asks again on its own.</p>
      {:else}
        <div role="tablist" aria-labelledby={block.machine !== under ? `seats-on-${block.machine}` : undefined} aria-label={block.machine === under ? `More seats on ${block.label}` : undefined} aria-orientation="vertical" tabindex="-1" onkeydown={tablistKeys}>
          {#each group.sessions as session, index (session.id)}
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
            >
              <Creature role={role.slug} color={role.color} size={28} />
              <span class="text">
                <span class="who"><span class="name">{session.identity}</span><span class="harness mono">{session.seat}</span></span>
                <span class="state">{state}</span>
                {#if session.activity}
                  <span class="line" data-stale={flag !== ""}><span class="said-line">{session.activity.text}</span>{#if flag}<span class="age">{flag}</span>{/if}</span>
                {:else}
                  <span class="line" data-stale="true"><span class="said-line">{role.displayName}</span></span>
                {/if}
              </span>
            </button>
          {/each}
        </div>
      {/if}
    {/each}
  </div>
{/each}

<style>
  h3 { margin: 10px 10px 2px; font-size: 12px; font-weight: 600; color: var(--text-soft); }
  .count { margin-left: 0.35em; color: var(--muted); font-weight: 400; }
  .said { margin: 0 10px; font-size: 13px; color: var(--muted); }
  [role="tablist"] { display: flex; flex-direction: column; gap: 2px; }
  .row { width: 100%; min-height: 44px; display: flex; align-items: center; gap: 10px; padding: 5px 8px; border: none; border-radius: 8px; background: transparent; color: var(--text); text-align: left; }
  .row:hover { background: var(--hover); }
  .row[data-asking="true"] { background: var(--warn-fill); box-shadow: inset 0 0 0 1px var(--warn); }
  .text { flex: 1; min-width: 0; display: flex; flex-wrap: wrap; align-items: baseline; column-gap: 8px; }
  /* The tag wraps onto a line the cap clips, so the name and state keep the first line. */
  .who { flex: 1 1 0; min-width: min(9em, 100%); display: flex; flex-wrap: wrap; align-items: baseline; gap: 2em 6px; max-height: 1.5em; overflow: hidden; }
  .name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; font-size: 15px; }
  .harness { flex: none; font-size: 11px; padding: 0 5px; border-radius: 4px; border: 1px solid var(--control-line); color: var(--text-soft); }
  .state { font-size: 12px; color: var(--text-soft); }
  .row[data-asking="true"] .state { color: var(--warn-text); }
  .line { flex-basis: 100%; min-width: 0; display: flex; align-items: baseline; gap: 6px; font-size: 12px; color: var(--text-soft); }
  .said-line { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .line[data-stale="true"] .said-line { color: var(--muted); }
  .age { flex: none; color: var(--muted); }
</style>
