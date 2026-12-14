// The app window has no browser Reload, so this stands in for it (COI-4800). A native
// menu item only has to dispatch `RELOAD_EVENT`. A browser keeps its own reload.
import { app, openHostedPage } from "./app.svelte";

export const RELOAD_EVENT = "treehouse:reload";

/** An open page is fetched again. With none open the whole client loads again. */
export function reloadHere(): void {
  const open = app.hostedPages.open;
  if (open) void openHostedPage(open.page, { fresh: true });
  else location.reload();
}
