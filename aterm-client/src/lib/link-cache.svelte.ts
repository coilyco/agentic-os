// One connection's answers, shared by every message that names the same ref (COI-4509).
import { LINK_BATCH, type LinkChannel, type LinkResult } from "./link-refs";

export type LinkAnswer = LinkResult | { ref: string; state: "loading" | "locked" };

/** An answer this old is asked for again, so a status stays live. */
export const LINK_STALE_MS = 60_000;

// Made here and not on first use: state made while a row renders is not tracked by it.
const answers = $state<Record<string, LinkAnswer>>({});

interface Cache {
  id: number;
  asked: Map<string, number>;
}

const caches = new WeakMap<LinkChannel, Cache>();
let made = 0;

function cacheOf(channel: LinkChannel): Cache {
  let cache = caches.get(channel);
  if (!cache) caches.set(channel, (cache = { id: ++made, asked: new Map() }));
  return cache;
}

const keyOf = (cache: Cache, ref: string): string => `${cache.id} ${ref}`;

export function linkAnswer(channel: LinkChannel, ref: string): LinkAnswer {
  return answers[keyOf(cacheOf(channel), ref)] ?? { ref, state: "loading" };
}

export function wantLinks(channel: LinkChannel, refs: readonly string[]): void {
  const cache = cacheOf(channel);
  const now = Date.now();
  const due = refs.filter((ref) => now - (cache.asked.get(ref) ?? -Infinity) >= LINK_STALE_MS);
  due.forEach((ref) => cache.asked.set(ref, now));
  for (let at = 0; at < due.length; at += LINK_BATCH) void ask(channel, cache, due.slice(at, at + LINK_BATCH));
}

async function ask(channel: LinkChannel, cache: Cache, refs: string[]): Promise<void> {
  try {
    const got = await channel.resolve(refs);
    for (const ref of refs) answers[keyOf(cache, ref)] = got.find((each) => each.ref === ref) ?? { ref, source: "", state: "unavailable" };
  } catch (error) {
    const locked = (error as { reason?: unknown } | null)?.reason === "passkey_required";
    for (const ref of refs) {
      answers[keyOf(cache, ref)] = locked ? { ref, state: "locked" } : { ref, source: "", state: "unavailable" };
      // Nothing was answered, so the next look asks again rather than waiting a minute.
      cache.asked.delete(ref);
    }
  }
}
