// The Android app's WebView can report no safe-area insets while it draws under the
// status bar and the gesture bar (COI-3907), so the app hands over its window's own.

interface InsetsBridge {
  get?: () => string;
}

const SIDES = ["top", "right", "bottom", "left"] as const;

/** "t,r,b,l" in CSS pixels, or null when any side is missing or not a number. */
export function parseInsets(raw: unknown): Record<(typeof SIDES)[number], number> | null {
  if (typeof raw !== "string") return null;
  const parts = raw.split(",").map((part) => Number(part));
  if (parts.length !== 4 || parts.some((n) => !Number.isFinite(n) || n < 0)) return null;
  return { top: parts[0]!, right: parts[1]!, bottom: parts[2]!, left: parts[3]! };
}

/** Reads the app's insets now and on each change. A browser has no bridge, so env(). */
export function startNativeInsets(win: Window = window): void {
  const bridge = (win as unknown as { TreehouseInsets?: InsetsBridge }).TreehouseInsets;
  if (!bridge?.get) return;
  const apply = () => {
    const insets = parseInsets(bridge.get?.());
    if (!insets) return;
    for (const side of SIDES) win.document.documentElement.style.setProperty(`--safe-${side}`, `${insets[side]}px`);
  };
  (win as unknown as { __treehouseInsets?: () => void }).__treehouseInsets = apply;
  apply();
}
