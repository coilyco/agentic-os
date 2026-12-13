// Whether this device keeps the seat sidebar shrunk to icons (COI-4717).
const KEY = "aterm.sidebar-icons";

export function loadSidebarIcons(): boolean {
  try {
    return localStorage.getItem(KEY) === "1";
  } catch {
    return false;
  }
}

export function storeSidebarIcons(on: boolean): void {
  try {
    if (on) localStorage.setItem(KEY, "1");
    else localStorage.removeItem(KEY);
  } catch {
    // A device that refuses storage keeps the choice until the page reloads.
  }
}
