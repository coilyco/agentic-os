// Pull down from the very top to reload, on a touch screen (COI-4800).

/** How far a finger travels before letting go reloads. */
export const PULL_PX = 96;

export type Pull = "" | "pull" | "release";

export interface PullOptions {
  /** False while the top is not the end: earlier messages still load there. */
  enabled: boolean;
  reload: () => void;
  onPull: (state: Pull) => void;
}

export function pullToReload(node: HTMLElement, initial: PullOptions) {
  let options = initial;
  let from: number | null = null;
  let state: Pull = "";
  const show = (next: Pull) => {
    if (next !== state) options.onPull((state = next));
  };
  const start = (event: TouchEvent) => {
    from = options.enabled && node.scrollTop <= 0 && event.touches.length === 1 ? event.touches[0]!.clientY : null;
  };
  const move = (event: TouchEvent) => {
    if (from === null) return;
    const down = event.touches[0]!.clientY - from;
    show(node.scrollTop > 0 ? "" : down >= PULL_PX ? "release" : down > 16 ? "pull" : "");
  };
  const end = (event: TouchEvent) => {
    const fire = event.type === "touchend" && state === "release";
    from = null;
    show("");
    if (fire) options.reload();
  };
  node.addEventListener("touchstart", start, { passive: true });
  node.addEventListener("touchmove", move, { passive: true });
  node.addEventListener("touchend", end);
  node.addEventListener("touchcancel", end);
  return {
    update(next: PullOptions) {
      options = next;
    },
    destroy() {
      node.removeEventListener("touchstart", start);
      node.removeEventListener("touchmove", move);
      node.removeEventListener("touchend", end);
      node.removeEventListener("touchcancel", end);
    },
  };
}
