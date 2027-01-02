<script lang="ts">
  import { planUsage, usageStatus, WARN_AT, type UsageWindow } from "../lib/plan-usage";
  import type { Widget } from "../lib/widgets";

  // The daemon's Claude plan usage, as two bars. No reading, or a failed one, says so and
  // leaves the rest of the home page alone (COI-6552).
  let { widget, now, onpin }: { widget: Widget; now: number; onpin?: () => Promise<boolean> } = $props();

  const usage = $derived(planUsage(widget, now));
  const status = $derived(usageStatus(widget, now));
  let pinFailed = $state(false);

  async function pin(): Promise<void> {
    pinFailed = !(await onpin!());
  }

  const shown = (percent: number) => `${Math.round(percent * 10) / 10}%`;
</script>

{#snippet bar(each: UsageWindow, warn: boolean, mark: boolean)}
  <div class="window" data-warn={warn}>
    <p class="row">
      <span class="name">{each.name}</span>
      {#if each.percent === null}
        <span class="value">No reading</span>
      {:else}
        <span class="value">{shown(each.percent)}{#if warn}<span class="over">&nbsp;// over {WARN_AT}%</span>{/if}</span>
      {/if}
    </p>
    {#if each.percent !== null}
      <div class="track" class:mark style:--warn-at={`${WARN_AT}%`} role="progressbar" aria-label={`${each.name} usage`} aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(each.percent)} aria-valuetext={shown(each.percent)}>
        <div class="fill" style:width={`${each.percent}%`}></div>
      </div>
    {/if}
    {#if each.resets}<p class="resets">{each.resets}</p>{/if}
  </div>
{/snippet}

<section class="usage" aria-labelledby="plan-usage" data-tone={status.tone}>
  <h2 id="plan-usage">Claude plan usage</h2>
  <div class="card">
    {#if usage}
      {@render bar(usage.week, usage.warn, true)}
      {@render bar(usage.fiveHour, false, false)}
      {#if usage.pace}<p class="pace">{usage.pace}</p>{/if}
    {:else}
      <p class="none">Usage unavailable</p>
    {/if}
    <div class="foot">
      <p class="status">{status.words}</p>
      {#if onpin}<button type="button" class="button quiet tool" onclick={pin}>Add to home screen</button>{/if}
    </div>
    {#if pinFailed}<p class="failed" role="alert">Android did not add it. Touch and hold your home screen, then pick Widgets.</p>{/if}
  </div>
</section>

<style>
  .usage { display: flex; flex-direction: column; gap: 12px; }
  h2 { margin: 0 4px; font-family: var(--font-display); font-size: 13px; font-weight: 600; letter-spacing: 0.12em; text-transform: uppercase; color: var(--muted); }
  .card { min-width: 0; display: flex; flex-direction: column; gap: 16px; padding: 16px; border: 1px solid var(--line); border-radius: 12px; background: var(--terminal); }
  p { margin: 0; }
  .window { display: flex; flex-direction: column; gap: 6px; }
  .row { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; }
  .name { font: 600 18px/1.25 var(--font-display); }
  .value { font-family: var(--font-display); font-size: 18px; font-variant-numeric: tabular-nums; }
  .over { font-size: 14px; color: var(--warn-text); }
  .track { position: relative; height: 10px; border-radius: 5px; background: var(--track); overflow: hidden; }
  .fill { height: 100%; background: var(--brand); }
  .window[data-warn="true"] .fill { background: var(--warn); }
  /* A tick where the week turns amber, so the line is there before it is crossed. */
  .track.mark::after { content: ""; position: absolute; top: 0; bottom: 0; left: var(--warn-at); width: 2px; background: var(--ground); }
  .resets, .pace { font-size: 14px; color: var(--text-soft); }
  .none { font-size: 14px; color: var(--muted); }
  .foot { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 8px; }
  .status { min-height: 24px; font-size: 12px; color: var(--muted); }
  .usage[data-tone="warn"] .status { color: var(--warn-text); }
  .tool { flex: none; color: var(--brand); }
  .failed { font-size: 13px; color: var(--danger-text); }
</style>
