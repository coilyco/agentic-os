// Which machines have their seat accordion open (COI-5263). Per device, by machine key.
// Closed is the rest state, so only the open ones are stored.
const KEY = "aterm.seat-folds.v1";

export function parseOpen(text: string | null): string[] {
  try {
    const raw: unknown = JSON.parse(text ?? "null");
    return Array.isArray(raw) ? raw.filter((each): each is string => typeof each === "string") : [];
  } catch {
    return [];
  }
}

export function loadOpen(): string[] {
  try {
    return parseOpen(localStorage.getItem(KEY));
  } catch {
    return [];
  }
}

export function storeOpen(machines: readonly string[]): void {
  try {
    localStorage.setItem(KEY, JSON.stringify(machines));
  } catch {
    // Storage can be off (a private window). The choice lasts until reload.
  }
}

/** The open machines after a person flips one. */
export function flipOpen(machine: string, open: readonly string[]): string[] {
  return open.includes(machine) ? open.filter((each) => each !== machine) : [...open, machine];
}

/** A machine lists the seats `keep` names, and the rest wait behind a count. */
export function splitFold<T>(seats: readonly T[], keep: (seat: T) => boolean): { shown: T[]; folded: T[] } {
  const out = { shown: [] as T[], folded: [] as T[] };
  for (const seat of seats) (keep(seat) ? out.shown : out.folded).push(seat);
  return out;
}

/** The accordion row's count. */
export const moreText = (count: number): string => `${count} more`;
