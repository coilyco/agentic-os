/** The open seat's sidebar, opened from the phone bar or the header (COI-4088). */
export const seatSidebar = $state<{
  open: boolean;
  toggle: (() => void) | null;
  identity: string;
}>({ open: false, toggle: null, identity: "" });

export const SIDEBAR_BUTTON = "side-toggle";

/** Gives focus back to the one button, after the sidebar closes. */
export function focusSidebarButton(): void {
  document.getElementById(SIDEBAR_BUTTON)?.focus();
}
