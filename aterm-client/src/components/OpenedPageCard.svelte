<script lang="ts">
  import { app, dismissPage, sessionById, showPage } from "../lib/app.svelte";
  import { openLink } from "../lib/link-notice.svelte";
  import { inApp, isArtifactUrl } from "../lib/open-external";
  import { cardText, pageLabel, type OpenedPage } from "../lib/pages";
  import { isSignInPage } from "../lib/sign-in-pages";

  // The newest link leads, since it is the one a seat is waiting on. The rest are counted.
  let { page, others }: { page: OpenedPage; others: number } = $props();
  const seat = $derived(sessionById(page.sessionId));
  const label = $derived(pageLabel(page.url));
  // The device's own browser opens an artifact, where Kai is signed in, since the seat's streamed
  // browser is not and claude.ai refuses framing. It also opens every page when the host serves no browser.
  // A sign-in page always opens there, since Cloudflare's check never passes in the seat's browser (COI-3803).
  const outside = $derived(isSignInPage(page.url) || (inApp() && (isArtifactUrl(page.url) || !app.connection?.browser)));

  async function openOutside(id: number, url: string): Promise<void> {
    // A failed open keeps the card, so the address stays to copy and the person can try again.
    if (await openLink(url)) dismissPage(id);
  }
</script>

<section class="card" aria-label="A seat opened a page">
  <p class="who">{cardText(seat?.identity ?? page.sessionId, others)}</p>
  <p class="url">{label}</p>
  <div class="actions">
    {#if outside}
      <button type="button" class="button primary" aria-label={`Open in browser: ${label}`} onclick={() => openOutside(page.id, page.url)}>Open in browser</button>
    {:else}
      <button type="button" class="button primary" aria-label={`Show here: ${label}`} onclick={() => showPage(page.id)}>Show here</button>
    {/if}
    <button type="button" class="button" onclick={() => dismissPage(page.id)}>Not now</button>
  </div>
</section>

<style>
  .card { display: flex; flex-direction: column; gap: 6px; padding: 12px 16px; border-radius: 10px; border: 1px solid var(--brand); background: var(--surface); color: var(--text); box-shadow: 0 6px 24px var(--shade); font-family: var(--font-display); animation: edge-in 220ms var(--ease-arrive); }
  .who { margin: 0; font-weight: 600; font-size: 15px; }
  .url { margin: 0; font: 13px/1.4 var(--font-mono); color: var(--text-soft); overflow-wrap: anywhere; }
  .actions { display: flex; gap: 8px; margin-top: 4px; }
  .actions :global(.button) { min-height: 44px; flex: 1; justify-content: center; }
</style>
