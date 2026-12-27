<script lang="ts">
  import When from "./When.svelte";
  import { linear, loadList, openRecord } from "../lib/linear.svelte";
  import type { LinearChannel } from "../lib/linear";

  let { channel }: { channel: LinearChannel } = $props();
  const list = $derived(linear.list);
</script>

<!-- The empty and failed states come first: a list with no records is the usual state until a host's file names what waits on the user. -->
{#if list.phase === "loading" || list.phase === "idle"}
  <div class="th-empty" role="status">
    <p class="th-empty__title">Asking Linear.</p>
  </div>
{:else if list.phase === "failed"}
  <div class="th-empty" role="alert">
    <p class="th-empty__title">The list did not load.</p>
    <p class="th-empty__body">{list.words}</p>
    <button type="button" class="button" onclick={() => void loadList(channel)}>Try again</button>
  </div>
{:else if list.rows.length === 0}
  <div class="th-empty">
    <p class="th-empty__title">Nothing is waiting on you.</p>
    <p class="th-empty__body">Which records count as waiting comes from this host's Linear file. A host with no marker lists the records assigned to its sign-in.</p>
    <button type="button" class="button" onclick={() => void loadList(channel)}>Check again</button>
  </div>
{:else}
  <ul class="rows" aria-label="Records waiting on you">
    {#each list.rows as row (row.key)}
      <li>
        <button type="button" class="row" data-key={row.key} onclick={() => void openRecord(channel, row.key)}>
          <span class="line"><span class="key">{row.key}</span><span class="status">{row.status.name}</span></span>
          <span class="title">{row.title}</span>
          {#if row.updated !== undefined}<span class="meta">Updated <When at={row.updated} /></span>{/if}
        </button>
      </li>
    {/each}
  </ul>
  {#if list.more}<p class="hint">There are more than this host lists. Open Linear for the rest.</p>{/if}
  <button type="button" class="button refresh" onclick={() => void loadList(channel)}>Refresh</button>
{/if}

<style>
  .rows { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  .row { width: 100%; min-height: 44px; display: flex; flex-direction: column; align-items: flex-start; gap: 4px; padding: 12px 14px; border: 1px solid var(--line); border-radius: 12px; background: var(--surface); color: var(--text); text-align: left; cursor: pointer; }
  .row:hover { border-color: var(--control-line); }
  .line { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; max-width: 100%; }
  .key { font: 600 13px/1.3 var(--font-mono, monospace); color: var(--muted); }
  .status { padding: 0 8px; border: 1px solid var(--control-line); border-radius: 999px; font-size: 12px; line-height: 20px; color: var(--text-soft); overflow-wrap: anywhere; }
  .title { font-weight: 600; overflow-wrap: anywhere; }
  .meta { font-size: 13px; color: var(--muted); }
  .meta :global(.stamp) { margin-left: 0; font-size: inherit; }
  .hint { margin: 0; color: var(--muted); font-size: 13px; }
  .refresh { align-self: flex-start; }
</style>
