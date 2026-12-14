<script lang="ts">
  import { app, dismissPageNews, openHostedPage } from "../lib/app.svelte";
  import { putAway } from "../lib/page-dismissals.svelte";
  import { unseenPages } from "../lib/page-news";

  // A page a seat published since this device last looked: one tap opens it from any screen (COI-4646).
  const SHOWN = 3;
  // Re-read on each list refresh, which is when a page can turn up.
  // A page put away on another device is not news here either (COI-4804).
  const news = $derived(app.hostedPages.open ? [] : unseenPages(app.hostedPages.list, app.pagesSeen, Date.now()).filter((entry) => !putAway(entry.page, Date.parse(entry.updated))));
  const rest = $derived(Math.max(news.length - SHOWN, 0));
</script>

<!-- Present from the first frame, since a status inserted with its text is not always announced. -->
<div role="status" aria-live="polite">
  {#if news.length}
    <section class="card" aria-label="New pages for you">
      <p class="who">{news.length === 1 ? "A page for you" : `${news.length} pages for you`}</p>
      {#each news.slice(0, SHOWN) as entry (entry.page)}
        <button type="button" class="button primary open" onclick={() => openHostedPage(entry.page)} aria-busy={app.hostedPages.opening === entry.page}>{entry.title}</button>
      {/each}
      {#if app.hostedPages.openError}<p class="failure" role="alert">{app.hostedPages.openError}</p>{/if}
      <div class="more">
        {#if rest}<span>{rest} more under Your pages</span>{/if}
        <button type="button" class="button" onclick={() => dismissPageNews(news)}>Not now</button>
      </div>
    </section>
  {/if}
</div>

<style>
  .card { pointer-events: auto; display: flex; flex-direction: column; gap: 6px; padding: 12px 16px; border-radius: 10px; border: 1px solid var(--brand); background: var(--surface); color: var(--text); box-shadow: 0 6px 24px var(--shade); font-family: var(--font-display); }
  p { margin: 0; }
  .who { font-weight: 600; font-size: 15px; }
  .failure { color: var(--danger-text); font-size: 13px; }
  .open { min-height: 44px; justify-content: center; text-align: center; overflow-wrap: anywhere; }
  .more { display: flex; justify-content: flex-end; align-items: center; gap: 8px; color: var(--text-soft); font-size: 13px; }
  .more :global(.button) { min-height: 44px; }
  .card { animation: edge-in 220ms var(--ease-arrive); }
</style>
