import type { SideTab } from "./side-tab";

/** The open seat's sidebar, opened from the phone bar or the header (COI-4088). */
export const seatSidebar = $state<{
  open: boolean;
  tab: SideTab | null;
  toggle: (() => void) | null;
  identity: string;
}>({ open: false, tab: null, toggle: null, identity: "" });

export const SIDEBAR_BUTTON = "side-toggle";

/** Gives focus back on close: a phone's button, or the rail's for the view (COI-4717). */
export function focusSidebarButton(): void {
  (document.getElementById(SIDEBAR_BUTTON) ?? document.querySelector<HTMLElement>("[data-rail-current]"))?.focus();
}
