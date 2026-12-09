// On a touch screen the return key makes a newline and Send sends (COI-3514). This
// per-device switch makes the return key send there too (COI-3515). Off by default.
const STORE = "aterm.enter-sends.v1";

function read(): boolean {
  try {
    return localStorage.getItem(STORE) === "1";
  } catch {
    return false;
  }
}

export const enterSends = $state({ on: read() });

export function setEnterSends(on: boolean): void {
  enterSends.on = on;
  try {
    if (on) localStorage.setItem(STORE, "1");
    else localStorage.removeItem(STORE);
  } catch {
    // Storage can be off. The switch then holds for this page only.
  }
}
