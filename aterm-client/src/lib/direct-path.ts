// A host saved by its bare name is Tailscale Serve on 443. Same-LAN drops were cut
// in that proxy (COI-3981), so the daemon's own listener is tried first (COI-4031).
export const DIRECT_PORT = 7419;
/** Short, so a host whose direct listener is shut costs a brief wait before Serve. */
export const DIRECT_PROBE_MS = 2500;
/** Redials the direct path gets before the connection moves to Serve for good. */
export const DIRECT_REDIALS = 2;

/** The daemon's own listener for a Serve address, or null when there is none to try. */
export function directCandidate(address: string): string | null {
  let url: URL;
  try {
    url = new URL(address);
  } catch {
    return null;
  }
  if (url.protocol !== "wss:" || url.port !== "" || !url.hostname.includes(".")) return null;
  if (url.hostname === "localhost" || /^\d{1,3}(\.\d{1,3}){3}$/.test(url.hostname)) return null;
  url.port = String(DIRECT_PORT);
  return url.href;
}
