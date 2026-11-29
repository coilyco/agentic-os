// Paging through seats from the keyboard (COI-3946), in the Seats view's order.
// Plain Shift+Tab stays the browser's reverse focus and Claude Code's mode cycle.

export type Step = 1 | -1;

type Keys = Pick<KeyboardEvent, "key" | "code" | "ctrlKey" | "metaKey" | "shiftKey" | "altKey">;

/** Ctrl+Tab and Ctrl+Shift+Tab, or Cmd+Shift+] and Cmd+Shift+[ as a Mac pages tabs. */
export function pageStep(event: Keys): Step | null {
  if (event.altKey) return null;
  if (event.key === "Tab" && event.ctrlKey && !event.metaKey) return event.shiftKey ? -1 : 1;
  if (event.metaKey && event.shiftKey && !event.ctrlKey) {
    // Shift turns ] into } on a US layout, so the physical key decides.
    if (event.code === "BracketRight" || event.key === "]" || event.key === "}") return 1;
    if (event.code === "BracketLeft" || event.key === "[" || event.key === "{") return -1;
  }
  return null;
}

/** The seat a step lands on, wrapping at both ends. From Seats, forward is the first. */
export function pageTo(order: readonly string[], current: string | null, step: Step): string | null {
  if (order.length === 0) return null;
  const at = current === null ? -1 : order.indexOf(current);
  if (at === -1) return (step === 1 ? order[0] : order[order.length - 1]) ?? null;
  return order[(at + step + order.length) % order.length] ?? null;
}
