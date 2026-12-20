// The Windows app's open-at-sign-in switch (COI-5626). Off until the person chooses it.
// Only that app registers the autostart plugin, so elsewhere the first call is refused.

type Invoke = (command: string) => Promise<unknown>;

const ASKED = "aterm.open-at-login.asked.v1";

export const openAtLogin = $state({ available: false, on: false, ask: false, failed: false });

function invoker(): Invoke | null {
  const invoke = (globalThis as { __TAURI__?: { core?: { invoke?: unknown } } }).__TAURI__?.core?.invoke;
  return typeof invoke === "function" ? (invoke as Invoke) : null;
}

function asked(): boolean {
  try {
    return localStorage.getItem(ASKED) === "1";
  } catch {
    return false;
  }
}

function answered(): void {
  openAtLogin.ask = false;
  try {
    localStorage.setItem(ASKED, "1");
  } catch {
    // Storage can be off. The question then comes back at the next start.
  }
}

export async function loadOpenAtLogin(): Promise<void> {
  const invoke = invoker();
  if (!invoke) return;
  try {
    openAtLogin.on = (await invoke("plugin:autostart|is_enabled")) === true;
  } catch {
    return;
  }
  openAtLogin.available = true;
  openAtLogin.ask = !openAtLogin.on && !asked();
}

export async function setOpenAtLogin(on: boolean): Promise<void> {
  const invoke = invoker();
  if (!invoke) return;
  openAtLogin.failed = false;
  try {
    await invoke(`plugin:autostart|${on ? "enable" : "disable"}`);
  } catch {
    openAtLogin.failed = true;
    return;
  }
  openAtLogin.on = on;
  answered();
}

export function declineOpenAtLogin(): void {
  answered();
}
