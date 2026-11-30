/** The open seat's sidebar, opened from the phone bar or the header (COI-4088). */
export const seatSidebar = $state<{
  open: boolean;
  toggle: (() => void) | null;
  /** Messages waiting in it, so the count still shows while it is closed. */
  count: number;
  identity: string;
}>({ open: false, toggle: null, count: 0, identity: "" });

export const SIDEBAR_BUTTON = "side-toggle";

/** Gives focus back to the one button, after the sidebar closes. */
export function focusSidebarButton(): void {
  document.getElementById(SIDEBAR_BUTTON)?.focus();
}
