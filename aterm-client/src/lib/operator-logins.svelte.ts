import { SvelteSet } from "svelte/reactivity";
import { app } from "./app.svelte";
import { loginOver, type OperatorLogin } from "./operator-logins";

// The sign-in cards (COI-4701). The daemon pushes the list as a login moves, and it is
// asked again on connect, on return to the page, and once this device may type.
export const operatorLogins = $state({
  list: [] as OperatorLogin[],
  /** Put off with Not now. The login keeps running on the host. */
  putOff: [] as string[],
  /** A refusal or failure to send, in words, by login id. */
  errors: {} as Record<string, string>,
});

/** Logins this page showed while live, so their ending is shown once. */
export const seenLogins = new SvelteSet<string>();

let asked = 0;

export function takeLogins(list: OperatorLogin[]): void {
  for (const login of list) if (!loginOver(login)) seenLogins.add(login.id);
  operatorLogins.list = list;
}

export async function refreshOperatorLogins(): Promise<void> {
  const channel = app.connection?.operatorLogins;
  if (!channel) {
    operatorLogins.list = [];
    return;
  }
  const mine = ++asked;
  try {
    const list = await channel.list();
    // A slower, older answer must not undo a newer one.
    if (mine === asked) takeLogins(list);
  } catch {
    // The host is reconnecting. The next ask tries again.
  }
}

async function send(id: string, act: () => Promise<void> | undefined): Promise<void> {
  operatorLogins.errors[id] = "";
  try {
    await act();
  } catch (error) {
    operatorLogins.errors[id] = error instanceof Error && error.message ? error.message : "The host did not take that.";
    void refreshOperatorLogins();
  }
}

export const sendLoginCode = (id: string, code: string) => send(id, () => app.connection?.operatorLogins?.code(id, code));
export const cancelLogin = (id: string) => send(id, () => app.connection?.operatorLogins?.cancel(id));

export function putOffLogin(id: string): void {
  if (!operatorLogins.putOff.includes(id)) operatorLogins.putOff = [...operatorLogins.putOff, id];
}
