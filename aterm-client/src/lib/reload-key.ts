// Cmd+R is the Mac menu's, which also hears it while a framed page holds focus. The
// page takes Ctrl+R, but not in a terminal, where it searches the shell's history.
export function isReloadKey(event: KeyboardEvent): boolean {
  if (event.key.toLowerCase() !== "r" || !event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return false;
  return !(event.target as Element | null)?.closest?.(".xterm");
}
