// One connection's previews, shared by messages that name the same address (COI-4809).
import type { LinkPreview, PreviewChannel } from "./link-preview";

/** The daemon reuses an answer this long, so asking sooner learns nothing. */
export const PREVIEW_STALE_MS = 10 * 60_000;

// Made here and not on first use: state made while a card renders is not tracked by it.
const previews = $state<Record<string, LinkPreview>>({});
const caches = new WeakMap<PreviewChannel, { id: number; asked: Map<string, number> }>();
let made = 0;

function cacheOf(channel: PreviewChannel): { id: number; asked: Map<string, number> } {
  let cache = caches.get(channel);
  if (!cache) caches.set(channel, (cache = { id: ++made, asked: new Map() }));
  return cache;
}

export function previewOf(channel: PreviewChannel, url: string): LinkPreview | undefined {
  return previews[`${cacheOf(channel).id} ${url}`];
}

export function wantPreview(channel: PreviewChannel, url: string): void {
  const cache = cacheOf(channel);
  const now = Date.now();
  if (now - (cache.asked.get(url) ?? -Infinity) < PREVIEW_STALE_MS) return;
  cache.asked.set(url, now);
  channel.read(url).then(
    (preview) => (previews[`${cache.id} ${url}`] = preview),
    // Nothing was answered, a locked device included, so the next look asks again.
    () => cache.asked.delete(url),
  );
}
