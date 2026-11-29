// A host saved by its bare name is Tailscale Serve on 443. Same-LAN drops were cut
// in that proxy (COI-3981), so the daemon's own listener is tried first (COI-4031).
export const DIRECT_PORT = 7419;
/** How long a Serve answer waits for the direct one, so a LAN keeps the direct path. */
export const DIRECT_GRACE_MS = 400;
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

export type Picked<T> = { path: "direct" | "serve"; value: T };

/** Which path to dial, from two probes run side by side. The direct one wins when it
 *  answers first, or within `graceMs` of Serve. A slow link waits on neither. */
export function pickPath<T>(direct: Promise<T>, serve: Promise<T>, graceMs: number): Promise<Picked<T>> {
  return new Promise((resolve, reject) => {
    type Done = { ok: true; value: T } | { ok: false; error: unknown };
    let fromDirect: Done | null = null;
    let fromServe: Done | null = null;
    let graceOver = false;
    let finished = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const settle = (): void => {
      if (finished) return;
      if (fromDirect?.ok) return done({ path: "direct", value: fromDirect.value });
      if (fromServe?.ok && (fromDirect || graceOver)) return done({ path: "serve", value: fromServe.value });
      if (fromServe?.ok && !timer) timer = setTimeout(() => ((graceOver = true), settle()), graceMs);
      if (fromServe && !fromServe.ok && fromDirect) {
        finished = true;
        reject(fromServe.error);
      }
    };
    const done = (picked: Picked<T>): void => {
      finished = true;
      clearTimeout(timer);
      resolve(picked);
    };
    direct.then((value) => ((fromDirect = { ok: true, value }), settle()), (error: unknown) => ((fromDirect = { ok: false, error }), settle()));
    serve.then((value) => ((fromServe = { ok: true, value }), settle()), (error: unknown) => ((fromServe = { ok: false, error }), settle()));
  });
}
