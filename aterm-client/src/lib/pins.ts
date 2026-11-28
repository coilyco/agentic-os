// Seats pinned to the top of the list (COI-3346). Per device, keyed by session name: a
// reused name is retired for a day, so a pin on a gone seat is inert.
const KEY = "aterm.pins.v1";

export interface Pins {
  pinned: string[];
  /** Seats a person unpinned, so a role's default pin does not come back on them. */
  unpinned: string[];
}

export const NO_PINS: Pins = { pinned: [], unpinned: [] };

const names = (value: unknown): string[] => (Array.isArray(value) ? value.filter((each): each is string => typeof each === "string") : []);

/** A set as a `pins` frame or the stored copy carries it. Anything else is none. */
export function pinsFrom(raw: unknown): Pins {
  if (typeof raw !== "object" || raw === null) return NO_PINS;
  return { pinned: names((raw as Pins).pinned), unpinned: names((raw as Pins).unpinned) };
}

export function parsePins(text: string | null): Pins {
  try {
    return pinsFrom(JSON.parse(text ?? "null"));
  } catch {
    return NO_PINS;
  }
}

// Daemons this device handed its local pins to (COI-3917). After that the daemon's set
// is the only one read for it, so a pin removed elsewhere never comes back from here.
const MERGED_KEY = "aterm.pins-merged.v1";

export function mergedHosts(): string[] {
  try {
    return names(JSON.parse(localStorage.getItem(MERGED_KEY) ?? "[]"));
  } catch {
    return [];
  }
}

export function markMerged(host: string): void {
  try {
    const hosts = mergedHosts();
    if (!hosts.includes(host)) localStorage.setItem(MERGED_KEY, JSON.stringify([...hosts, host]));
  } catch {
    // Storage can be off. The merge is sent again, and the daemon's choices still win.
  }
}

export function loadPins(): Pins {
  try {
    return parsePins(localStorage.getItem(KEY));
  } catch {
    return NO_PINS;
  }
}

export function storePins(pins: Pins): void {
  try {
    localStorage.setItem(KEY, JSON.stringify(pins));
  } catch {
    // Storage can be off (a private window). The pins last until reload.
  }
}

/** A person's own pin or unpin wins. With neither, the role's default decides. */
export function isPinned(id: string, pins: Pins, roleDefault: boolean): boolean {
  if (pins.pinned.includes(id)) return true;
  if (pins.unpinned.includes(id)) return false;
  return roleDefault;
}

/** The pins after a person flips one seat. */
export function flipPin(id: string, pinnedNow: boolean, pins: Pins): Pins {
  const rest = (list: string[]) => list.filter((each) => each !== id);
  return pinnedNow ? { pinned: rest(pins.pinned), unpinned: [...rest(pins.unpinned), id] } : { pinned: [...rest(pins.pinned), id], unpinned: rest(pins.unpinned) };
}
