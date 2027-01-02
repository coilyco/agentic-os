// The app's half of a notification with the app closed: the push plugin's FCM
// token, registered with the broker. A browser keeps Web Push (push.ts). The plugin's
// commands and the broker's shapes: the aterm-client skill's android-push reference.
import { pageId } from "./page-link";
import { BrokerError } from "./broker";
import { askPermission, permissionOf, rememberAsked, type Core } from "./native-notify";
import { parseChoice, type Choice } from "./approvals";

/** Where the token goes: the broker's push app-register.v1 and app-unregister.v1. */
export interface AppRegistrar {
  register(token: string, device: string, version?: string): Promise<void>;
  unregister(token: string): Promise<void>;
}

/** A tapped push. `session` is null for a machine coming back, which opens its list. */
export interface PushTap {
  kind: string;
  daemonId: string;
  session: string | null;
  /** The push's tag, which names an approval (COI-3960). */
  tag?: string;
  /** Approve or Deny, when an approval's button was pressed rather than its body. */
  choice?: Choice | null;
  /** The Treehouse page the push is about, opened in place of the seat. */
  page?: string;
}

/** A failure already in words for the person. */
export class AppPushError extends Error {}

const KEY = "aterm.app-push.v1";

export const NOT_SET_UP = "Notifications with the app closed are not set up on this server. Notifications while the app is open still work.";
export const NOT_IN_THIS_APP = "This app cannot show notifications while it is closed. Notifications while it is open still work.";
export const SIGNED_OUT = "Sign in to your Treehouse account to turn this on.";
export const DENIED = "Notifications are off for Treehouse in this device's settings. Allow them there, then switch this on again.";
const NO_TOKEN = "The push service gave no token, so nothing was turned on. Check the connection and try again.";
const FAILED = "Notifications with the app closed could not be turned on. Try again.";

export function loadAppPushOn(): boolean {
  try {
    return localStorage.getItem(KEY) === "1";
  } catch {
    return false;
  }
}

export function storeAppPushOn(on: boolean): void {
  try {
    if (on) localStorage.setItem(KEY, "1");
    else localStorage.removeItem(KEY);
  } catch {
    // Storage can be off. The switch then reads off at the next launch.
  }
}

const codeOf = (error: unknown): string | undefined => {
  const code = (error as { code?: unknown } | null)?.code;
  return typeof code === "string" ? code : undefined;
};

/** What a person reads for a refusal from the plugin or the broker. `android` picks the
 * words for `push_off`: a phone build without the server's config, or the Mac app. */
export function refusal(error: unknown, android: boolean): string {
  if (error instanceof AppPushError) return error.message;
  const code = codeOf(error);
  if (code === "push_off") return android ? NOT_SET_UP : NOT_IN_THIS_APP;
  if (code === "no_token") return NO_TOKEN;
  if (code === "unauthorized") return SIGNED_OUT;
  // The broker writes its own words, a network failure included.
  if (error instanceof BrokerError && error.message) return error.message;
  return FAILED;
}

async function registered(core: Core): Promise<{ token: string; device: string; version?: string }> {
  const reply = (await core.invoke("plugin:push|register")) as { token?: unknown; device?: unknown; version?: unknown } | null;
  if (typeof reply?.token !== "string" || !reply.token) throw Object.assign(new Error("no token"), { code: "no_token" });
  // The broker takes 1 to 64 characters, and the plugin already cuts to 64.
  const device = typeof reply.device === "string" && reply.device ? reply.device.slice(0, 64) : "Android";
  // The broker only logs it, so a build the plugin cannot name sends none.
  const version = typeof reply.version === "string" && /^[A-Za-z0-9._+-]{1,32}$/.test(reply.version) ? reply.version : undefined;
  return { token: reply.token, device, version };
}

/** Asks for the system's permission if it was never asked, then registers the token. */
export async function enableAppPush(core: Core, registrar: AppRegistrar): Promise<void> {
  const permission = await permissionOf(core);
  if (permission === "denied") throw new AppPushError(DENIED);
  if (permission === "ask") {
    rememberAsked();
    if (!(await askPermission(core))) throw new AppPushError(DENIED);
  }
  const { token, device, version } = await registered(core);
  await registrar.register(token, device, version);
}

/** Drops this phone's token at the broker. No token means nothing was ever registered. */
export async function disableAppPush(core: Core, registrar: AppRegistrar): Promise<void> {
  const token = await core.invoke("plugin:push|token");
  if (typeof token === "string" && token) await registrar.unregister(token);
}

/** How long a sent token is trusted before the broker hears it again (COI-6377). */
export const REREGISTER_EVERY_MS = 10 * 60 * 1000;

/** Whether the broker should hear this launch's token now: never sent, or sent long ago.
 * The broker drops a token FCM calls unregistered, and only a send puts it back. */
export const dueForRegistration = (lastOkAt: number | null, now: number): boolean => lastOkAt === null || now - lastOkAt >= REREGISTER_EVERY_MS;

/** Words for a re-registration that kept failing with none of its own. */
export const STILL_FAILING = "This device could not register for notifications with the app closed, so none will arrive yet. It tries again when you reopen the app.";

/** How long each retry of a failed re-registration waits. The count is the retries. */
export const RETRY_WAITS_MS = [2000, 10000, 30000, 120000];

export type Registered = { ok: true } | { ok: false; error: unknown };

/** Whether another try could change the answer. A refusal needing a person does not. */
function worthRetrying(error: unknown): boolean {
  if (error instanceof BrokerError) return error.status === 0 || error.status === 429 || error.status >= 500;
  const code = codeOf(error);
  return code !== "push_off" && code !== "unauthorized";
}

export interface ReRegisterOptions {
  /** Pauses between tries. A test hands in its own. */
  wait?: (ms: number) => Promise<void>;
  /** False once the person signed out or switched it off, which ends the retries. */
  proceed?: () => boolean;
}

/** At every sign-in with the switch on: the broker wants the token on each launch. A cold
 * start often has no network yet, so a transient failure retries before it shows. */
export async function reRegister(core: Core, registrar: AppRegistrar, options: ReRegisterOptions = {}): Promise<Registered> {
  const wait = options.wait ?? ((ms) => new Promise<void>((resolve) => setTimeout(resolve, ms)));
  let failure: unknown;
  for (let attempt = 0; attempt <= RETRY_WAITS_MS.length; attempt++) {
    if (attempt > 0) {
      await wait(RETRY_WAITS_MS[attempt - 1]!);
      if (options.proceed && !options.proceed()) return { ok: false, error: failure };
    }
    try {
      const { token, device, version } = await registered(core);
      await registrar.register(token, device, version);
      return { ok: true };
    } catch (error) {
      failure = error;
      if (!worthRetrying(error)) break;
    }
  }
  return { ok: false, error: failure };
}

/** What a person reads when re-registering failed for good. */
export function reRegisterRefusal(error: unknown, android: boolean): string {
  const words = refusal(error, android);
  return words === FAILED ? STILL_FAILING : words;
}

/** The plugin's tap, or null for anything that is not one. */
export function parseTap(value: unknown): PushTap | null {
  const tap = value as { kind?: unknown; daemon_id?: unknown; session?: unknown; tag?: unknown; choice?: unknown; page?: unknown } | null;
  if (!tap || typeof tap.daemon_id !== "string" || !tap.daemon_id) return null;
  // A note tap opens the machine like `reachable`, not its sender's seat (COI-5213).
  const session = typeof tap.session === "string" && tap.session && tap.kind !== "note" ? tap.session : null;
  return { kind: typeof tap.kind === "string" ? tap.kind : "", daemonId: tap.daemon_id, session, ...(typeof tap.tag === "string" && tap.tag ? { tag: tap.tag } : {}), ...(parseChoice(tap.choice) ? { choice: parseChoice(tap.choice) } : {}), ...(pageId(tap.page) ? { page: pageId(tap.page)! } : {}) };
}

/** The tap that started or woke the app, once. */
export async function takeTap(core: Core): Promise<PushTap | null> {
  try {
    return parseTap(await core.invoke("plugin:push|take_tap"));
  } catch {
    return null;
  }
}

/** A plugin event for as long as the page lives. Returns how to stop. */
async function listen(core: Core, event: string, callback: (payload: unknown) => void): Promise<() => void> {
  if (!core.addPluginListener) return () => {};
  try {
    const listener = await core.addPluginListener("push", event, callback);
    return () => void listener.unregister();
  } catch {
    return () => {};
  }
}

/** A tap on a push while the app is running. */
export function listenForPushTaps(core: Core, onTap: (tap: PushTap) => void): Promise<() => void> {
  return listen(core, "tap", (payload) => {
    const tap = parseTap(payload);
    if (tap) onTap(tap);
  });
}

/** FCM rotated the token, so the broker needs the new one. */
export function listenForTokenRefresh(core: Core, onRefresh: () => void): Promise<() => void> {
  return listen(core, "tokenRefresh", () => onRefresh());
}
