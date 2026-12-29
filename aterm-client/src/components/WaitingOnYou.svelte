<script lang="ts">
  import Creature from "./Creature.svelte";
  import Icon from "./Icon.svelte";
  import { app } from "../lib/app.svelte";
  import { clearAllNotices, notices } from "../lib/notices.svelte";
  import { agoText } from "../lib/page-list";
  import { roleFor } from "../lib/sessions";
  import { waitingItems } from "../lib/waiting.svelte";

  // The one place on the Seats page for what waits on Kai (COI-6385): notes a seat sent that
  // she has not opened, open questions, pages left for her, and seats parked on a screen.
  let { now }: { now: number } = $props();

  const items = $derived(waitingItems(now));
  const noteCount = $derived(notices.list.length);
  // A long list is five rows and a button, so the seats below it stay on the first screen.
  const SHOWN = 5;
  let all = $state(false);
  const listed = $derived(all ? items : items.slice(0, SHOWN));
  const colorOf = (role: string): string => roleFor({ role, identity: "", seat: "" }, app.roles).color;
</script>

<section class="waiting" aria-labelledby="waiting-title" data-count={items.length}>
  <div class="head">
    <h2 id="waiting-title">Waiting on you <span class="n" aria-label={`${items.length}`}>{items.length}</span></h2>
    {#if noteCount > 1}<button type="button" class="tool" onclick={clearAllNotices}>Clear all notes ({noteCount})</button>{/if}
  </div>
  {#if items.length === 0}
    <p class="empty">Nothing is waiting on you.</p>
  {:else}
    <ul>
      {#each listed as item (item.key)}
        <li class="row" data-kind={item.kind} style:--accent={colorOf(item.role)}>
          <button type="button" class="open" aria-label={`${item.identity}, ${item.what}${item.at !== null ? `, ${agoText(item.at, now)}` : ""}`} onclick={item.open}>
            <Creature role={item.role} color={colorOf(item.role)} size={32} />
            <span class="text">
              <span class="name">{item.identity}{#if item.at !== null}<span class="when">{agoText(item.at, now)}</span>{/if}</span>
              <span class="what">{item.what}</span>
            </span>
          </button>
          <!-- One tap to the seat, whatever the row itself opens (COI-6385). -->
          <span class="side">
            <button type="button" class="seat" aria-label={`Open ${item.identity}'s seat`} onclick={item.openSeat}>Open seat</button>
            {#if item.clear}<button type="button" class="clear" aria-label={`Clear the note from ${item.identity}`} onclick={item.clear}><Icon name="close" /></button>{/if}
          </span>
        </li>
      {/each}
    </ul>
    {#if items.length > SHOWN}
      <button type="button" class="tool more" aria-expanded={all} onclick={() => (all = !all)}>{all ? "Show fewer" : `Show all ${items.length}`}</button>
    {/if}
  {/if}
</section>

<style>
  .waiting { display: flex; flex-direction: column; gap: 6px; }
  .head { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; }
  h2 { margin: 0 4px; font-family: var(--font-display); font-size: 13px; font-weight: 600; letter-spacing: 0.12em; text-transform: uppercase; color: var(--muted); }
  .waiting:not([data-count="0"]) h2 { color: var(--warn-text); }
  .n { margin-left: 4px; font-weight: 400; }
  .empty { margin: 0 4px; font-size: 14px; color: var(--muted); }
  ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 6px; }
  .row { display: flex; flex-wrap: wrap; align-items: stretch; min-width: 0; border-radius: 10px; border: 1px solid var(--warn-line); background: var(--warn-fill); box-shadow: inset 0 0 0 1px var(--warn); }
  .row:has(.open:hover) { border-color: var(--brand); }
  .open { flex: 1 1 200px; min-width: 0; min-height: 52px; display: flex; align-items: center; gap: 10px; padding: 8px 12px; border: none; border-radius: 9px; background: transparent; color: var(--text); text-align: left; font: inherit; }
  .open:focus-visible, .clear:focus-visible, .tool:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .text { min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .name { display: flex; align-items: baseline; gap: 8px; font-weight: 600; font-size: 16px; }
  .when { flex: none; font-weight: 400; font-size: 12px; color: var(--muted); }
  .what { font-size: 13px; color: var(--warn-text); overflow-wrap: anywhere; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; }
  .side { flex: none; margin-left: auto; display: flex; align-items: center; gap: 2px; padding-right: 4px; }
  .seat { flex: none; min-height: 44px; padding: 0 10px; border: none; border-radius: 9px; background: transparent; color: var(--brand); font: 600 13px/1 var(--font-body); text-decoration: underline; }
  .seat:hover { background: var(--hover); }
  .seat:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .clear { flex: none; width: 44px; min-height: 44px; display: inline-flex; align-items: center; justify-content: center; padding: 0; border: none; border-radius: 9px; background: transparent; color: var(--muted); }
  .clear:hover { background: var(--hover); color: var(--text); }
  .tool { align-self: flex-start; min-height: 44px; padding: 0 8px; border: none; border-radius: 8px; background: transparent; color: var(--text-soft); font: inherit; font-size: 13px; text-decoration: underline; }
  .tool:hover { background: var(--hover); }
</style>
