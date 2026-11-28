<script lang="ts">
  import { onDestroy } from "svelte";
  import type { MediaItem } from "../lib/media";
  import type { MediaChannel } from "../lib/protocol";

  // What a seat shared, as one small chip at the transcript's bottom right with a look at the
  // newest file (COI-3896). It replaced a full-width row above the composer, room a phone needs.
  let { seat, items, unseen, channel, onopen }: { seat: string; items: MediaItem[]; unseen: number; channel?: MediaChannel; onopen: () => void } = $props();

  // A larger image waits for the viewer, as in the transcript.
  const PREVIEW_BYTES = 4_000_000;
  const newest = $derived(items[items.length - 1]);
  const count = $derived(items.length);
  const label = $derived(`${seat} shared ${count} ${count === 1 ? "file" : "files"}${unseen > 0 ? `, ${unseen} new` : ""}. Open in Files`);
  // A zip, an archive, or anything else gets a glyph by what it is.
  const glyph = $derived(!newest ? "file" : newest.kind === "video" ? "video" : /zip|tar|gzip|x-7z|rar/i.test(newest.mime) || /\.(zip|tar|tgz|gz|7z|rar)$/i.test(newest.name) ? "zip" : newest.kind === "image" ? "image" : "file");

  let url = $state<string | undefined>();
  let shownFor = "";

  $effect(() => {
    const item = newest;
    const via = channel;
    if (!item || !via || item.kind !== "image" || item.size > PREVIEW_BYTES || shownFor === item.id) return;
    shownFor = item.id;
    via.read(item).then(
      (blob) => {
        if (shownFor !== item.id) return;
        if (url) URL.revokeObjectURL(url);
        url = URL.createObjectURL(blob);
      },
      () => {},
    );
  });

  // A newer file that is not an image drops the old picture rather than showing it under a new count.
  $effect(() => {
    if (newest && newest.id !== shownFor && url) {
      URL.revokeObjectURL(url);
      url = undefined;
    }
  });

  onDestroy(() => {
    if (url) URL.revokeObjectURL(url);
  });
</script>

<button type="button" class="chip" aria-label={label} title={label} onclick={onopen}>
  <span class="look" aria-hidden="true">
    {#if url && newest?.kind === "image"}
      <img src={url} alt="" />
    {:else}
      <svg viewBox="0 0 24 24" width="22" height="22">
        {#if glyph === "zip"}
          <path d="M6 3h8l4 4v14H6z" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" /><path d="M11 3v2h2v2h-2v2h2v2h-2v2" fill="none" stroke="currentColor" stroke-width="1.6" /><rect x="10" y="14" width="4" height="4" rx="1" fill="none" stroke="currentColor" stroke-width="1.6" />
        {:else if glyph === "video"}
          <rect x="3" y="6" width="13" height="12" rx="2" fill="none" stroke="currentColor" stroke-width="1.6" /><path d="M16 10l5-3v10l-5-3z" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" />
        {:else if glyph === "image"}
          <rect x="3" y="4" width="18" height="16" rx="2" fill="none" stroke="currentColor" stroke-width="1.6" /><circle cx="9" cy="10" r="2" fill="currentColor" /><path d="M4 18l5-5 4 4 3-3 4 4" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" />
        {:else}
          <path d="M6 3h8l4 4v14H6z M14 3v4h4" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" />
        {/if}
      </svg>
    {/if}
  </span>
  <span class="count" aria-hidden="true">{count}</span>
  {#if unseen > 0}<span class="new" aria-hidden="true">{unseen > 9 ? "9+" : unseen}</span>{/if}
</button>

<style>
  .chip { position: relative; display: flex; align-items: center; gap: 8px; min-width: 44px; min-height: 44px; padding: 4px 12px 4px 4px; border: 1px solid var(--control-line); border-radius: 12px; background: var(--surface); color: var(--text); font: 600 14px var(--font-body); box-shadow: 0 4px 16px var(--shade); cursor: pointer; }
  .look { width: 40px; height: 40px; flex: none; display: grid; place-items: center; overflow: hidden; border-radius: 8px; background: var(--raised); color: var(--muted); }
  .look img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .count { font-variant-numeric: tabular-nums; }
  .new { position: absolute; top: -6px; right: -6px; min-width: 20px; height: 20px; padding: 0 5px; display: grid; place-items: center; border-radius: 999px; background: var(--brand); color: var(--brand-ink); font: 700 12px/1 var(--font-body); font-variant-numeric: tabular-nums; }
  .chip:hover { border-color: var(--brand); }
  .chip:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
</style>
