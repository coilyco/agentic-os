// Words each widget for the Android home screen (COI-4940). The page calls it, and the
// background refresh runs it alone in a bare JS isolate, so it imports only pure code.
import { decodeWidgets, drawWidget, widgetStatus, type DrawnBlock, type Widget } from "./widgets";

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

/** The tiles for one `widgets` frame as the daemon sent it, and "" for anything else. */
export function wordFrame(text: string, now: number): string {
  try {
    const frame = JSON.parse(text) as { widgets?: unknown } | null;
    if (!Array.isArray(frame?.widgets)) return "";
    return JSON.stringify(homeTiles(decodeWidgets(frame.widgets), now));
  } catch {
    return "";
  }
}
