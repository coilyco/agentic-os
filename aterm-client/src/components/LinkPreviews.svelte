<script lang="ts">
  import { onMount } from "svelte";
  import { layout } from "../lib/app.svelte";
  import { cardWords, COMPACT_QUERY, isStockCard, previewUrls, type PreviewChannel } from "../lib/link-preview";
  import { previewOf, wantPreview } from "../lib/link-preview-cache.svelte";
  import type { LinkPattern } from "../lib/link-refs";

  let { source, channel, patterns = [], unlocked = true, onopen, ongrow }: { source: string; channel: PreviewChannel; patterns?: readonly LinkPattern[]; unlocked?: boolean; onopen: (href: string) => void; ongrow?: () => void } = $props();

  // Every address in the message is asked about at once, a seat's included: Kai decided on 2026-12-15 that a tap was obnoxious (COI-5135, references/link-preview.md).
  const urls = $derived(previewUrls(source, patterns));
  // Only a page with something to show draws, so a private or empty address leaves no hole.
  const cards = $derived(urls.flatMap((url) => {
    const preview = previewOf(channel, url);
    return preview?.state === "ok" && preview.title && !isStockCard(preview) ? [preview] : [];
  }));

  const wanted = $derived(urls.join("\n"));
  $effect(() => {
    void unlocked; // An unlock asks again at once.
    for (const url of wanted ? wanted.split("\n") : []) wantPreview(channel, url);
  });
  // A card lands after its message, so the reader on the newest line is kept there.
  $effect(() => {
    if (cards.length) ongrow?.();
  });

  const host = (url: string) => new URL(url).host;

  // A phone, upright or on its side, gets short cards: the title and a small picture.
  let narrow = $state(typeof matchMedia === "function" && matchMedia(COMPACT_QUERY).matches);
  const compact = $derived(narrow || layout.reading);
  onMount(() => {
    const query = matchMedia(COMPACT_QUERY);
    const read = () => (narrow = query.matches);
    read();
    query.addEventListener("change", read);
    return () => query.removeEventListener("change", read);
  });
</script>

{#if cards.length}
  <ul class="previews" aria-label="Previews of addresses in this message">
    {#each cards as card (card.url)}
      {@const words = cardWords(card, host(card.url), compact)}
      <li>
        <a class="card" data-picture={!!card.image} data-compact={compact} href={card.url} rel="noopener noreferrer" onclick={(event) => { event.preventDefault(); onopen(card.url); }}>
          {#if card.image}<img src={card.image} alt="" />{/if}
          <span class="words">
            <span class="site">{words.site}</span>
            <span class="title">{words.title}</span>
            {#if words.about}<span class="about">{words.about}</span>{/if}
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
  .card:hover { background: var(--hover); }
  .card:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .card[data-compact="true"] { gap: 8px; padding: 6px 8px; }
  .card[data-compact="true"][data-picture="true"] { grid-template-columns: 40px minmax(0, 1fr); }
  .card[data-compact="true"] img { width: 40px; height: 40px; }
  img { width: 64px; height: 64px; object-fit: cover; border-radius: 4px; }
  .words { display: grid; gap: 2px; align-content: center; overflow-wrap: anywhere; }
  .site { font-size: 12px; color: var(--muted); }
  .title, .about { overflow: hidden; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; }
  .title { font-weight: 600; }
  .about { color: var(--text-soft); }
</style>
