// Android's Back goes up one level: the newest overlay, else the view (COI-3736).
// Design: tooling-aterm-client references/android-back.md.
import { inAndroidApp } from "./open-external";

type Close = () => void;
type Up = Close | false | null | undefined;

const open: { close: Close }[] = [];
const layers = $state({ count: 0 });

/** `use:backCloses` on an overlay's root. A falsy value means it is not up. */
export function backCloses(_node: Element, close: Up) {
  let entry: { close: Close } | null = null;
  const set = (next: Up) => {
    if (next) {
      if (entry) entry.close = next;
      else open.push((entry = { close: next }));
    } else if (entry) {
      open.splice(open.indexOf(entry), 1);
      entry = null;
    }
    layers.count = open.length;
  };
  set(close);
  return { update: set, destroy: () => set(null) };
}

export const overlayUp = (): boolean => layers.count > 0;

/** Closes the newest overlay. False when none is up. */
export function closeNewest(): boolean {
  const top = open.at(-1);
  top?.close();
  return top !== undefined;
}

export interface BackCore {
  invoke: (command: string, args?: unknown) => Promise<unknown>;
  addPluginListener?: (plugin: string, event: string, callback: () => void) => Promise<{ channelId?: number; unregister: () => Promise<void> }>;
}

// Native listeners outlive a page reload, and a dead one would swallow Back at the top.
const HELD = "aterm.back-listener";

/** Holds the back-button listener only while wanted, so the top level stays Android's. */
export function backHolder(core: BackCore, back: Close, store: Pick<Storage, "getItem" | "setItem" | "removeItem">): (wanted: boolean) => Promise<void> {
  let listener: { unregister: () => Promise<void> } | null = null;
  const stale = store.getItem(HELD);
  let queue: Promise<unknown> = stale ? core.invoke("plugin:app|remove_listener", { event: "back-button", channelId: Number(stale) }) : Promise.resolve();
  store.removeItem(HELD);
  // An app built without the permission rejects, and keeps Android's own Back.
  return (wanted) =>
    (queue = queue
      .catch(() => {})
      .then(async () => {
        if (wanted === (listener !== null)) return;
        if (wanted) {
          const next = await core.addPluginListener!("app", "back-button", back);
          listener = next;
          if (next.channelId !== undefined) store.setItem(HELD, String(next.channelId));
        } else {
          await listener!.unregister();
          listener = null;
          store.removeItem(HELD);
        }
      })
      .catch(() => {})) as Promise<void>;
}

/** The holder in the Android app, or null anywhere else. */
export function androidBack(back: Close): ((wanted: boolean) => Promise<void>) | null {
  const core = (globalThis as { __TAURI__?: { core?: BackCore } }).__TAURI__?.core;
  return core?.addPluginListener && inAndroidApp() ? backHolder(core, back, sessionStorage) : null;
}
