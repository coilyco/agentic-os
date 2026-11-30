// The seat sidebar as a sheet over the seat, below the split breakpoint.
import type { SideTab } from "./side-tab";

// The shell and remote page take Escape, so only the strip and reading tabs answer it.
export function escapeAnswered(tab: SideTab, inTabStrip: boolean): boolean {
  return inTabStrip || tab === "messages" || tab === "files" || tab === "views";
}

export function escapeHides(narrow: boolean, open: boolean, tab: SideTab, inTabStrip: boolean): boolean {
  return narrow && open && escapeAnswered(tab, inTabStrip);
}
