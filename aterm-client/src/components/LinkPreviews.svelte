<script lang="ts">
  import { previewUrls, type PreviewChannel } from "../lib/link-preview";
  import { previewOf, wantPreview } from "../lib/link-preview-cache.svelte";
  import type { LinkPattern } from "../lib/link-refs";

  // `own` is false for a seat's words: a host that fetched an address a seat wrote would be
  // sending whatever the seat put in it, so a tap asks first (COI-5135).
  let { source, channel, patterns = [], unlocked = true, own = true, onopen, ongrow }: { source: string; channel: PreviewChannel; patterns?: readonly LinkPattern[]; unlocked?: boolean; own?: boolean; onopen: (href: string) => void; ongrow?: () => void } = $props();

  const urls = $derived(previewUrls(source, patterns));
  let tapped = $state<readonly string[]>([]);
  const asked = $derived(own ? urls : urls.filter((url) => tapped.includes(url) || previewOf(channel, url)));
  // Only a page with something to show draws, so a private or empty address leaves no hole.
  const cards = $derived(asked.flatMap((url) => {
    const preview = previewOf(channel, url);
    return preview?.state === "ok" && preview.title ? [preview] : [];
  }));
  // A seat's address is held until a tap, and the tap only ever asks about that one address.
  const held = $derived(own ? [] : urls.filter((url) => !asked.includes(url)));
  // A tap that found nothing says so, since a card that vanishes reads as a broken button.
  const empty = $derived(own ? [] : asked.filter((url) => tapped.includes(url) && previewOf(channel, url) && !cards.some((card) => card.url === url)));

  const wanted = $derived(asked.join("\n"));
  $effect(() => {
    void unlocked; // An unlock asks again at once.
    for (const url of wanted ? wanted.split("\n") : []) wantPreview(channel, url);
  });
  // A card lands after its message, so the reader on the newest line is kept there.
  $effect(() => {
    if (cards.length) ongrow?.();
  });

  const host = (url: string) => new URL(url).host;
</script>

{#if cards.length || held.length || empty.length}
  <ul class="previews" aria-label="Previews of addresses in this message">
    {#each held as url (url)}
      <li>
        <button type="button" class="card held" data-held={url} onclick={() => (tapped = [...tapped, url])}>
          <span class="site">{host(url)}</span>
          <span class="title">Show a preview of this address</span>
          <span class="about">A seat wrote it, so the host reads it only when you ask.</span>
        </button>
      </li>
    {/each}
    {#each empty as url (url)}
      <li><p class="card none">No preview for {host(url)}.</p></li>
    {/each}
    {#each cards as card (card.url)}
      <li>
        <a class="card" data-picture={!!card.image} href={card.url} rel="noopener noreferrer" onclick={(event) => { event.preventDefault(); onopen(card.url); }}>
          {#if card.image}<img src={card.image} alt="" />{/if}
          <span class="words">
            <!-- The real host is always shown: the page names its own site. -->
            <span class="site">{card.site ? `${card.site} // ${host(card.url)}` : host(card.url)}</span>
            <span class="title">{card.title}</span>
            {#if card.description}<span class="about">{card.description}</span>{/if}
          </span>
        </a>
      </li>
    {/each}
  </ul>
{/if}

<style>
  .previews { list-style: none; margin: 8px 0 0; padding: 0; display: grid; gap: 4px; }
  .card { display: grid; grid-template-columns: minmax(0, 1fr); gap: 10px; min-height: 44px; padding: 8px 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface); color: var(--text); font: 13px/1.35 var(--font-body); text-decoration: none; }
  .card[data-picture="true"] { grid-template-columns: 64px minmax(0, 1fr); }
  .none { margin: 0; color: var(--muted); }
  button.card { text-align: left; cursor: pointer; }
  .card:hover { background: var(--hover); }
  .card:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  img { width: 64px; height: 64px; object-fit: cover; border-radius: 4px; }
  .words { display: grid; gap: 2px; align-content: center; overflow-wrap: anywhere; }
  .site { font-size: 12px; color: var(--muted); }
  .title, .about { overflow: hidden; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; }
  .title { font-weight: 600; }
  .about { color: var(--text-soft); }
</style>
