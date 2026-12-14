// The Android home screen's copy of the widgets (COI-4940). The page words each tile, so
// the native side only draws. Shapes: tooling-aterm-client/references/widgets.md.
import { bridge, type Invoke } from "./device-key";
import { inAndroidApp } from "./open-external";
import { drawWidget, widgetStatus, type DrawnBlock, type Widget } from "./widgets";

const COMMAND = "plugin:homewidgets|";

export interface HomeTile {
  id: string;
  title: string;
  blocks: DrawnBlock[];
  status: string;
  warn: boolean;
  link: string;
}

/** The status carries its date, since a home screen shows it on later days too. */
export function homeTiles(widgets: Widget[], now: number): HomeTile[] {
  return widgets.map((widget) => {
    const status = widgetStatus(widget, now, true);
    return { id: widget.id, title: widget.title, blocks: drawWidget(widget), status: status.words, warn: status.tone === "warn", link: widget.link ?? "" };
  });
}

/** The invoke of the Android app, and null anywhere with no home screen to draw on. */
export function homeScreen(): Invoke | null {
  return inAndroidApp() ? bridge() : null;
}

/** Replaces one host's home-screen copy. A failure leaves the last one up. */
export async function syncHomeWidgets(host: string, widgets: Widget[], invoke: Invoke | null = homeScreen(), now = Date.now()): Promise<void> {
  await invoke?.(`${COMMAND}sync`, { host, tiles: JSON.stringify(homeTiles(widgets, now)) })?.catch(() => {});
}

/** Asks Android to add this widget to the home screen. False when it will not. */
export async function pinToHome(host: string, id: string, invoke: Invoke | null = homeScreen()): Promise<boolean> {
  if (!invoke) return false;
  try {
    return ((await invoke(`${COMMAND}pin`, { host, id })) as { asked?: unknown } | null)?.asked === true;
  } catch {
    return false;
  }
}
