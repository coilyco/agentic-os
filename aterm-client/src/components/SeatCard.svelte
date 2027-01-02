<script lang="ts">
  import UtcText from "./UtcText.svelte";
  import type { Snippet } from "svelte";
  import type { Summary } from "../lib/seat-summary";

  // The seat card: creature and name, then the work summary under both at full
  // width. Role and harness are in the row's tooltip and the seat's own sidebar.
  // The caller draws the creature and its own rings. The "?" is here, so every list marks
  // a seat waiting on the person the same way.
  let { name, code = "", machine = "", summary, creature, waiting = false }: { name: string; code?: string; machine?: string; summary: Summary; creature: Snippet; waiting?: boolean } = $props();
</script>

<span class="card">
  <span class="mark">{@render creature()}{#if waiting}<span class="ask-badge" aria-hidden="true">?</span>{/if}</span>
  <span class="title"><span class="name">{name}</span>{#if code}<span class="code mono">{code}</span>{/if}</span>
  {#if machine}<span class="machine mono" data-seat-machine>{machine}</span>{/if}
  <span class="summary" data-tone={summary.tone} data-stale={summary.old !== ""}>
    <span class="words"><UtcText text={summary.text} /></span>{#if summary.old}<span class="age">{summary.old}</span>{/if}
  </span>
</span>

<style>
  .card { flex: 1; min-width: 0; display: grid; grid-template-columns: auto minmax(0, 1fr); align-items: center; column-gap: 6px; row-gap: 4px; }
  /* Badges overhang less than the gap, so the name sits right beside the creature. */
  .mark { position: relative; display: inline-flex; }
  .ask-badge {
    position: absolute; top: -6px; right: -3px; z-index: 2; width: 18px; height: 18px;
    border-radius: 9px; background: var(--warn); color: var(--ground); box-shadow: 0 0 0 2px var(--ground);
    font: 700 12px/18px var(--font-body); text-align: center;
  }
  .title { display: flex; align-items: baseline; gap: 6px; min-width: 0; }
  .name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; font-size: 17px; line-height: 1.2; }
  /* One line under the name, so a narrow sheet keeps the name. */
  .machine { grid-column: 2; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 11px; line-height: 1; color: var(--muted); margin-top: -3px; }
  .code { flex: none; font-size: 11px; color: var(--muted); }
  .summary { grid-column: 1 / -1; display: flex; align-items: flex-end; gap: 6px; min-width: 0; font-size: 13px; line-height: 1.3; color: var(--text-soft); }
  /* Two lines, then an ellipsis. A long unbroken word wraps before it is cut. */
  .words { flex: 1; min-width: 0; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; overflow-wrap: anywhere; }
  .age { flex: none; color: var(--muted); }
  .summary:is([data-stale="true"], [data-tone="quiet"]) .words { color: var(--muted); }
  .summary[data-tone="warn"] .words { color: var(--warn-text); }
  .summary[data-tone="danger"] .words { color: var(--danger-detail); }
</style>
