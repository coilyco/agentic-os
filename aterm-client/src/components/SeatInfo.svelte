<script lang="ts">
  import { app } from "../lib/app.svelte";
  import { contextPercent, contextText } from "../lib/context";
  import { harnessRows } from "../lib/harness-state";
  import { roleFor } from "../lib/sessions";
  import type { Session } from "../lib/protocol";

  // What the seat header used to carry, as a reading beside the settings (COI-4150).
  // Mode, model and effort join it (COI-4117), from a host that reads them.
  let { session }: { session: Session } = $props();
  const reading = $derived(session.context);
  // The seat card names neither (COI-5075), and dispatch still addresses a seat by its role.
  const role = $derived(roleFor(session, app.roles.length ? app.roles : app.knownRoles));
  const percent = $derived(reading ? contextPercent(reading) : null);
  const settings = $derived(app.connection?.readsHarness ? harnessRows(session.harness) : []);
</script>

<section class="info" aria-label={`${session.identity} info`}>
  <dl>
    <div class="setting">
      <dt>Role</dt>
      <dd>{role.displayName}</dd>
    </div>
    <div class="setting">
      <dt>Harness</dt>
      <dd class="mono">{session.seat}</dd>
    </div>
    <div>
      <dt>Context</dt>
      <dd class="mono" title={reading ? `context read from ${reading.source}` : undefined}>
        {#if reading}
          {contextText(reading)}
          {#if percent !== null}<span class="bar" aria-hidden="true" style:--fill={`${Math.min(percent, 100)}%`}></span>{/if}
        {:else}
          <span class="none">Not read yet</span>
        {/if}
      </dd>
    </div>
    {#each settings as row (row.label)}
      <div class="setting">
        <dt>{row.label}</dt>
        <dd class="mono" class:none={row.value === "unknown"}>{row.value}</dd>
      </div>
    {/each}
  </dl>
</section>

<style>
  .info { flex: none; padding: 10px 12px; border-bottom: 1px solid var(--line); }
  dl { margin: 0; }
  dl > div { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 28px; }
  /* A mode name is one long word, so it drops below its label before it would break. */
  dl > .setting { flex-wrap: wrap; row-gap: 0; }
  dt { font: 600 13px var(--font-body); color: var(--text-soft); }
  dd { margin: 0; margin-left: auto; font-size: 12px; color: var(--text); text-align: right; }
  .setting dd { overflow-wrap: anywhere; }
  .none { color: var(--muted); }
  .bar { display: inline-block; position: relative; width: 48px; height: 6px; margin-left: 8px; border-radius: 3px; overflow: hidden; vertical-align: middle; background: var(--line); }
  .bar::after { content: ""; position: absolute; inset: 0 auto 0 0; width: var(--fill); background: var(--muted); }
</style>
