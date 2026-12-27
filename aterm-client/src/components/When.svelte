<script lang="ts">
  import { clockTime, fullTime, lateText, now, relativeTime, times } from "../lib/when.svelte";

  // `tap` swaps every time between "4m ago" and the clock, and `stop` puts this one in the tab order.
  let { at, sentAt, late = false, tap = false, stop = false }: { at: number; sentAt?: number; late?: boolean; tap?: boolean; stop?: boolean } = $props();

  const clock = $derived(times.clock && tap);
  const words = $derived(clock ? clockTime(at, now()) : relativeTime(at, now()));
  const sent = $derived(sentAt === undefined ? "" : `Sent ${fullTime(sentAt)}. `);
</script>

{#snippet time()}<time datetime={new Date(at).toISOString()} title={fullTime(at)}>{words}</time>{/snippet}

<span class="stamp">
  <!-- In clock form it names the send time, which a phone has no hover to show. -->
  {#if late}
    <span class="late" title={`${sent}Delivered ${fullTime(at)}.`}>{clock && sentAt !== undefined ? `Late, sent ${clockTime(sentAt, now())}` : lateText(sentAt, at)}</span>
  {/if}
  {#if tap}
    <button type="button" class="when" tabindex={stop ? 0 : -1} title={fullTime(at)} onclick={() => (times.clock = !times.clock)}>{@render time()}</button>
  {:else}
    <span class="when">{@render time()}</span>
  {/if}
</span>

<style>
  .stamp { display: inline-flex; flex: none; align-items: center; gap: 8px; margin-left: auto; font: 400 12px/1.5 var(--font-body); color: var(--muted); white-space: nowrap; font-variant-numeric: tabular-nums; }
  /* Amber is "take care": the words may be older than they look. */
  .late { padding: 0 6px; border: 1px solid var(--warn); border-radius: 999px; background: var(--warn-fill); color: var(--warn-text); font-weight: 600; }
  .when { position: relative; padding: 0; border: 0; background: none; font: inherit; color: inherit; }
  /* A finger gets more than the words, mostly upward so no link below is covered. */
  button.when::after { content: ""; position: absolute; inset: -12px -8px -4px; }
  button.when:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
</style>
