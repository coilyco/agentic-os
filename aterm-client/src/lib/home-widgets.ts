// The Android home screen's copy of the widgets (COI-4940). TypeScript words each tile,
// so the native side only draws. Shapes: tooling-aterm-client/references/widgets.md.
import { bridge, type Invoke } from "./device-key";
import { inAndroidApp } from "./open-external";
import { homeTiles } from "./home-words";
import type { Widget } from "./widgets";

const COMMAND = "plugin:homewidgets|";

/** The HTTP address of the listener behind a daemon socket, `ws` or `wss`. */
export function widgetsReadUrl(socket: string): string {
  return new URL("/widgets", socket).href.replace(/^ws/, "http");
}

/** The invoke of the Android app, and null anywhere with no home screen to draw on. */
export function homeScreen(): Invoke | null {
  return inAndroidApp() ? bridge() : null;
}

/** Replaces one host's home-screen copy. `read` is where a closed app fetches it again,
 * and "" when nowhere. A failure leaves the last copy up. */
export async function syncHomeWidgets(host: string, widgets: Widget[], read = "", invoke: Invoke | null = homeScreen(), now = Date.now()): Promise<void> {
  await invoke?.(`${COMMAND}sync`, { host, tiles: JSON.stringify(homeTiles(widgets, now)), read })?.catch(() => {});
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
