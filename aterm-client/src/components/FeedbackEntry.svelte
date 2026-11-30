<script lang="ts">
  import { feedbackAvailability, openFeedback } from "../lib/feedback.svelte";

  // Where the menu or the seat sidebar puts itself away, so the sheet opens over the seat and not over it.
  let { onopen }: { onopen?: () => void } = $props();
  const availability = $derived(feedbackAvailability());

  function open(): void {
    if (!availability.ok) return;
    onopen?.();
    openFeedback();
  }
</script>

<!-- aria-disabled keeps the entry on the tab order, so the reason is read instead of the entry vanishing. -->
<button type="button" class="entry" aria-disabled={!availability.ok} aria-describedby={availability.ok ? undefined : "feedback-why"} onclick={open}>
  <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true" focusable="false"><path d="M4 5.5h16v10H9.5L5.5 19v-3.5H4z" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" /></svg>
  <span class="text">
    <span class="label">Send feedback</span>
    {#if !availability.ok}<span id="feedback-why" class="why">{availability.reason}</span>{/if}
  </span>
</button>

<style>
  .entry { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 44px; padding: 8px 12px; border: 1px solid var(--control-line); border-radius: 8px; background: transparent; color: var(--text-soft); text-align: left; }
  .entry:hover:not([aria-disabled="true"]) { color: var(--text); border-color: var(--brand); }
  .entry[aria-disabled="true"] { cursor: not-allowed; }
  .text { display: flex; flex-direction: column; min-width: 0; }
  .label { font-size: 15px; }
  .why { font-size: 12px; line-height: 1.3; color: var(--muted); }
</style>
