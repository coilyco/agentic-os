// Which seats the Seats page lists (COI-6385). Pinned ones are the rest state, so only a
// person's choice to see them all is stored, per device.
const KEY = "aterm.overview-all.v1";

export const parseAll = (text: string | null): boolean => text === "1";

export function loadAll(): boolean {
  try {
    return parseAll(localStorage.getItem(KEY));
  } catch {
    return false;
  }
}

export function storeAll(all: boolean): void {
  try {
    if (all) localStorage.setItem(KEY, "1");
    else localStorage.removeItem(KEY);
  } catch {
    // Storage can be off (a private window). The choice lasts until reload.
  }
}

/** The groups holding only what the page lists on pinned: pinned seats, and a failed
 * launch, an error nobody should have to unfold to find. An emptied group goes. */
export function onlyPinned<G extends { seats: { state: string }[] }>(groups: readonly G[], pinned: (seat: G["seats"][number]) => boolean): G[] {
  return groups.map((group) => ({ ...group, seats: group.seats.filter((seat) => pinned(seat) || seat.state === "failed") })).filter((group) => group.seats.length > 0);
}
