<script lang="ts">
  import { onDestroy } from "svelte";
  import type { MediaItem } from "../lib/media";
  import type { MediaChannel } from "../lib/protocol";
  import Icon from "./Icon.svelte";

  // What a seat shared, as one small chip with a look at the newest file (COI-3896), and a way
  // to put it away. It has its own slim row above the composer, so it covers no text (COI-4789).
  let { seat, items, unseen, channel, onopen, ondismiss }: { seat: string; items: MediaItem[]; unseen: number; channel?: MediaChannel; onopen: () => void; ondismiss: (byKeyboard: boolean) => void } = $props();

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

  // Escape is taken here, or it would also step out to Seats.
  function escape(event: KeyboardEvent): void {
    if (event.key !== "Escape") return;
    event.preventDefault();
    ondismiss(true);
  }
</script>

<div class="shared-files">
<button type="button" class="chip" aria-label={label} title={label} onclick={onopen} onkeydown={escape}>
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
<button type="button" class="away" aria-label={`Hide ${seat}'s files until the next one`} title="Hide until the next file" onclick={(event) => ondismiss(event.detail === 0)} onkeydown={escape}>
  <Icon name="close" />
</button>
</div>

<style>
  .shared-files { display: flex; align-items: center; gap: 4px; }
  .away { width: 44px; height: 44px; display: inline-flex; align-items: center; justify-content: center; padding: 0; border: 1px solid var(--control-line); border-radius: 12px; background: var(--surface); color: var(--text-soft); cursor: pointer; }
  .away:hover { border-color: var(--brand); color: var(--text); }
  .away:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  /* With a mouse the x waits for the pointer or for focus. A finger has no hover, so it stays. */
  @media (hover: hover) and (pointer: fine) {
    .away { opacity: 0; }
    .shared-files:hover .away, .shared-files:focus-within .away { opacity: 1; }
  }
  .chip { position: relative; display: flex; align-items: center; gap: 8px; min-width: 44px; min-height: 44px; padding: 4px 12px 4px 4px; border: 1px solid var(--control-line); border-radius: 12px; background: var(--surface); color: var(--text); font: 600 14px var(--font-body); cursor: pointer; }
  .look { width: 34px; height: 34px; flex: none; display: grid; place-items: center; overflow: hidden; border-radius: 8px; background: var(--raised); color: var(--muted); }
  .look img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .count { font-variant-numeric: tabular-nums; }
  .new { position: absolute; top: -6px; right: -6px; min-width: 20px; height: 20px; padding: 0 5px; display: grid; place-items: center; border-radius: 999px; background: var(--brand); color: var(--brand-ink); font: 700 12px/1 var(--font-body); font-variant-numeric: tabular-nums; }
  .chip:hover { border-color: var(--brand); }
  .chip:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
</style>
