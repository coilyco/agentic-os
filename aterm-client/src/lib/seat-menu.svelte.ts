// The seat row menu: right-click, long-press, or the context-menu key on a seat row opens
// one shared menu (COI-6560). The rows only say which seat and how to open it.
import type { Session } from "./protocol";

export interface SeatMenuAt {
  id: string;
  x: number;
  y: number;
  open: () => void;
  origin: HTMLElement;
}

export const seatMenu = $state<{ at: SeatMenuAt | null }>({ at: null });

export const openSeatMenu = (at: SeatMenuAt): void => void (seatMenu.at = at);

/** Closes it, and gives the keyboard back to the row it came from when `back` is set. */
export function closeSeatMenu(back = false): void {
  const origin = seatMenu.at?.origin;
  seatMenu.at = null;
  if (back) origin?.focus();
}

export const HOLD_MS = 500;
const HOLD_SLOP = 10;

export interface SeatMenuRow {
  session: Session;
  open: () => void;
}

/** `use:seatMenuOn` on what opens a seat. A long-press swallows its own click. */
export function seatMenuOn(node: HTMLElement, row: SeatMenuRow) {
  let current = row;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let from = { x: 0, y: 0 };
  let swallow = false;

  const show = (x: number, y: number): void => openSeatMenu({ id: current.session.id, x, y, open: current.open, origin: node });
  const beside = (): [number, number] => {
    const box = node.getBoundingClientRect();
    return [box.left + Math.min(box.width / 2, 48), box.bottom - 4];
  };
  const stop = (): void => clearTimeout(timer);

  function context(event: MouseEvent): void {
    event.preventDefault();
    // A key press reports no pointer, so the menu hangs from the row.
    if (event.clientX === 0 && event.clientY === 0) show(...beside());
    else show(event.clientX, event.clientY);
  }

  function key(event: KeyboardEvent): void {
    if (event.key !== "ContextMenu" && !(event.key === "F10" && event.shiftKey)) return;
    event.preventDefault();
    show(...beside());
  }

  function down(event: PointerEvent): void {
    swallow = false;
    if (event.pointerType === "mouse") return;
    from = { x: event.clientX, y: event.clientY };
    stop();
    timer = setTimeout(() => {
      swallow = true;
      show(from.x, from.y);
    }, HOLD_MS);
  }

  function move(event: PointerEvent): void {
    if (Math.hypot(event.clientX - from.x, event.clientY - from.y) > HOLD_SLOP) stop();
  }

  function click(event: MouseEvent): void {
    if (!swallow) return;
    swallow = false;
    event.preventDefault();
    event.stopImmediatePropagation();
  }

  node.addEventListener("contextmenu", context);
  node.addEventListener("keydown", key);
  node.addEventListener("pointerdown", down);
  node.addEventListener("pointermove", move);
  node.addEventListener("pointerup", stop);
  node.addEventListener("pointercancel", stop);
  node.addEventListener("click", click, true);
  return {
    update: (next: SeatMenuRow) => void (current = next),
    destroy: () => {
      stop();
      node.removeEventListener("contextmenu", context);
      node.removeEventListener("keydown", key);
      node.removeEventListener("pointerdown", down);
      node.removeEventListener("pointermove", move);
      node.removeEventListener("pointerup", stop);
      node.removeEventListener("pointercancel", stop);
      node.removeEventListener("click", click, true);
    },
  };
}
