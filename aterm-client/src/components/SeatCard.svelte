<script lang="ts">
  import type { Snippet } from "svelte";
  import type { Summary } from "../lib/seat-summary";

  // The seat card (COI-5075): creature and name, then the work summary under both at full
  // width. Role and harness are in the row's tooltip and the seat's own sidebar.
  // The caller draws the creature, so its rings and badges stay with the list that owns them.
  let { name, code = "", summary, creature }: { name: string; code?: string; summary: Summary; creature: Snippet } = $props();
</script>

<span class="card">
  {@render creature()}
  <span class="title"><span class="name">{name}</span>{#if code}<span class="code mono">{code}</span>{/if}</span>
  <span class="summary" data-tone={summary.tone} data-stale={summary.old !== ""}>
    <span class="words">{summary.text}</span>{#if summary.old}<span class="age">{summary.old}</span>{/if}
  </span>
</span>

<style>
  .card { flex: 1; min-width: 0; display: grid; grid-template-columns: auto minmax(0, 1fr); align-items: center; column-gap: 10px; row-gap: 4px; }
  .title { display: flex; align-items: baseline; gap: 6px; min-width: 0; }
  .name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; font-size: 15px; }
  .code { flex: none; font-size: 11px; color: var(--muted); }
  .summary { grid-column: 1 / -1; display: flex; align-items: flex-end; gap: 6px; min-width: 0; font-size: 13px; line-height: 1.3; color: var(--text-soft); }
  /* Two lines, then an ellipsis. A long unbroken word wraps before it is cut. */
  .words { flex: 1; min-width: 0; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; overflow-wrap: anywhere; }
  .age { flex: none; color: var(--muted); }
  .summary:is([data-stale="true"], [data-tone="quiet"]) .words { color: var(--muted); }
  .summary[data-tone="warn"] .words { color: var(--warn-text); }
  .summary[data-tone="danger"] .words { color: var(--danger-detail); }
</style>
