import type { Host } from "./protocol";
import type { PageEntry } from "./treehouse-pages";

/** The publishing seat and its machine, or null when the page names no pair or the
 * device lists no such machine (COI-6390). */
export function publisherOf(entry: Pick<PageEntry, "seat" | "daemon"> | undefined, hosts: readonly Host[]): { host: Host; seat: string } | null {
  if (!entry?.seat || !entry.daemon) return null;
  const host = hosts.find((each) => each.daemonId === entry.daemon || each.brokered?.daemonId === entry.daemon);
  return host ? { host, seat: entry.seat } : null;
}
