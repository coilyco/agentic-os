<script lang="ts">
  import UtcText from "./UtcText.svelte";
  import { fadeInNew } from "../lib/motion";
  import { app, openHostedPage, refreshHostedPages, signIn, signInThroughBrowser } from "../lib/app.svelte";
  import Vine from "./Vine.svelte";

  // The account's pages. They come from the pages server, not a machine, so this list fills while every machine is offline.
  const pages = $derived(app.hostedPages);
  // Beside the seats only the newest show, and a signed-out window says how to get them.
  let { compact = false }: { compact?: boolean } = $props();
  const NEWEST = 5;
  let all = $state(false);
  const listed = $derived(compact && !all ? pages.list.slice(0, NEWEST) : pages.list);
  const busy = $derived(app.accounts.status === "signing-in" || app.accounts.checking);

  function when(iso: string): string {
    const at = new Date(iso);
    return Number.isNaN(at.getTime()) ? "" : at.toLocaleString(undefined, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });
  }
</script>

{#if pages.configured && app.accounts.status === "signed-in"}
  <section class="pages" aria-labelledby="pages-title">
    <h2 id="pages-title">Your pages</h2>
    {#if pages.listError}
      <div class="alert" role="alert">
        <p>{pages.listError}{pages.listed ? " The list below is the last one this window got." : ""}</p>
        <button class="button" type="button" onclick={() => refreshHostedPages()}>Check again</button>
      </div>
    {/if}
    {#if pages.openError && !pages.open}
      <p class="failure" role="alert">{pages.openError}</p>
    {/if}
    {#if !pages.listed && !pages.listError}
      <p role="status">Asking for your pages.</p>
    {:else if pages.listed && pages.list.length === 0 && !pages.listError}
      <p>No pages yet. When a seat publishes one, it shows up here, and it opens even while your machines are off.</p>
    {:else if pages.list.length > 0}
      <ul>
        {#each listed as entry (entry.page)}
          <li>
            <button class="row" type="button" data-page={entry.page} onclick={() => openHostedPage(entry.page)} aria-busy={pages.opening === entry.page}>
              <span class="title"><UtcText text={entry.title} /></span>
              <span class="meta">{pages.opening === entry.page ? "Opening" : `Updated ${when(entry.updated)}`}</span>
              {#if pages.opening === entry.page}<span class="row-vine"><Vine seed={4125} shape="rule" sides="end" reach={8} growing /></span>{/if}
            </button>
          </li>
        {/each}
      </ul>
      {#if listed.length < pages.list.length}
        <button class="button" type="button" onclick={(event) => { fadeInNew(event.currentTarget.parentElement, "li"); all = true; }}>Show all {pages.list.length} pages</button>
      {/if}
    {/if}
  </section>
{:else if compact && pages.configured}
  <section class="pages" aria-labelledby="pages-title">
    <h2 id="pages-title">Your pages</h2>
    <p>Sign in to see the pages seats send you.</p>
    <button class="button primary" type="button" disabled={busy} onclick={() => (app.accounts.hop ? signInThroughBrowser() : signIn())}>{busy ? "Waiting to finish" : "Sign in"}</button>
    {#if app.accounts.error}<p class="failure" role="alert">{app.accounts.error}</p>{/if}
  </section>
{/if}

<style>
  .pages { display: flex; flex-direction: column; gap: 10px; padding: 16px; border: 1px solid var(--control-line); border-radius: 10px; }
  h2 { margin: 0; font-family: var(--font-display); font-size: 18px; font-weight: 600; }
  p { margin: 0; color: var(--text-soft); font-size: 15px; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
  .row:has(.row-vine) { position: relative; }
  .row-vine { position: absolute; left: 12px; right: 12px; bottom: 0; }
  .row {
    width: 100%; min-height: 52px; display: flex; flex-direction: column; align-items: flex-start; justify-content: center; gap: 2px;
    padding: 8px 14px; border: 1px solid var(--line); border-radius: 8px; background: var(--terminal); color: var(--text); text-align: left; cursor: pointer;
  }
  .row:hover { border-color: var(--control-line); }
  .row[aria-busy="true"] { cursor: progress; opacity: 0.7; }
  .title { font-weight: 600; overflow-wrap: anywhere; }
  .meta { font-size: 13px; color: var(--muted); }
  .alert { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; padding: 12px 16px; border: 1px solid var(--danger); border-radius: 10px; background: var(--danger-fill); }
  .alert p { flex: 1 1 220px; }
  .failure { color: var(--danger-text); }
</style>
