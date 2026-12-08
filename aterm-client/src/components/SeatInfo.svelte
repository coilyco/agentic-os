<script lang="ts">
  import { contextPercent, contextText } from "../lib/context";
  import type { Session } from "../lib/protocol";

  // What the seat header used to carry, as a reading beside the settings (COI-4150).
  // COI-4108's mode, model and effort rows join this list when the client has them.
  let { session }: { session: Session } = $props();
  const reading = $derived(session.context);
  const percent = $derived(reading ? contextPercent(reading) : null);
</script>

<section class="info" aria-label={`${session.identity} info`}>
  <dl>
    <dt>Context</dt>
    <dd class="mono" title={reading ? `context read from ${reading.source}` : undefined}>
      {#if reading}
        {contextText(reading)}
        {#if percent !== null}<span class="bar" aria-hidden="true" style:--fill={`${Math.min(percent, 100)}%`}></span>{/if}
      {:else}
        <span class="none">Not read yet</span>
      {/if}
    </dd>
  </dl>
</section>

<style>
  .info { flex: none; padding: 10px 12px; border-bottom: 1px solid var(--line); }
  dl { margin: 0; display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 28px; }
  dt { font: 600 13px var(--font-body); color: var(--text-soft); }
  dd { margin: 0; font-size: 12px; color: var(--text); text-align: right; }
  .none { color: var(--muted); }
  .bar { display: inline-block; position: relative; width: 48px; height: 6px; margin-left: 8px; border-radius: 3px; overflow: hidden; vertical-align: middle; background: var(--line); }
  .bar::after { content: ""; position: absolute; inset: 0 auto 0 0; width: var(--fill); background: var(--muted); }
</style>
