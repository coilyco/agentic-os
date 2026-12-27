// Whether this connection may type, as the daemon's typing guard reports it.
// A websocket the guard refuses can still watch. Frames: docs/aterm-daemon.md.
import { deviceWords } from "./device-words";

/** A remote device's passkey, as the daemon last said: one exists, or none yet. */
export type PasskeyStanding = "enrolled" | "unenrolled";

/** `passkey` rides on an allowed answer too, so an unlocked device can still enroll. */
export type Typing =
  | { allowed: true; passkey?: PasskeyStanding; deviceKey?: PasskeyStanding }
  | { allowed: false; reason: string; passkey?: PasskeyStanding; deviceKey?: PasskeyStanding };

export const TYPING_OPEN: Typing = { allowed: true };

import { PLACE, type Place } from "./build";

/** The `reason` values the daemon sends when it refuses a guarded frame. */
const REFUSAL_REASONS = new Set(["session_descendant", "peer_unread", "passkey_required", "unlock_refused"]);

/** A daemon refusal that carried its `reason`, so a lock reads apart from a failure. */
export class Refusal extends Error {
  constructor(
    message: string,
    readonly reason?: string,
  ) {
    super(message);
  }
}

/** `welcome.typing` or a `typing` push, or null from a daemon that predates the guard. */
export function parseTyping(raw: unknown): Typing | null {
  if (typeof raw !== "object" || raw === null) return null;
  const { allowed, reason, passkey, device_key } = raw as { allowed?: unknown; reason?: unknown; passkey?: unknown; device_key?: unknown };
  const standing: { passkey?: PasskeyStanding; deviceKey?: PasskeyStanding } = {};
  if (passkey === "enrolled" || passkey === "unenrolled") standing.passkey = passkey;
  if (device_key === "enrolled" || device_key === "unenrolled") standing.deviceKey = device_key;
  if (allowed === true) return standing.passkey || standing.deviceKey ? { allowed: true, ...standing } : TYPING_OPEN;
  if (allowed !== false) return null;
  return { allowed: false, reason: typeof reason === "string" && reason ? reason : "unspecified", ...standing };
}

/** An `error` frame the guard sent. Any other error, reason or not, is no refusal. */
export function refusalOf(frame: { reason?: unknown }): Typing | null {
  return typeof frame.reason === "string" && REFUSAL_REASONS.has(frame.reason) ? { allowed: false, reason: frame.reason } : null;
}

/** A refusal frame names no passkey standing, so keep the one the welcome gave. */
export function keepStanding(next: Typing, previous: Typing | undefined): Typing {
  if (next.allowed || !previous || previous.allowed || previous.reason !== next.reason) return next;
  const passkey = next.passkey ?? previous.passkey;
  const deviceKey = next.deviceKey ?? previous.deviceKey;
  return { ...next, ...(passkey ? { passkey } : {}), ...(deviceKey ? { deviceKey } : {}) };
}

/** What the passkey section offers. */
export interface PasskeyOffer {
  /** A sentence in place of every control, when no passkey can be held here. */
  blocked: string | null;
  /** Assertion with a passkey that already exists. Left out when none does. */
  unlock: boolean;
  /** The enrollment code field, which stays reachable even when nothing is locked. */
  enroll: boolean;
  /** Open by default, because no passkey is known to exist yet. */
  enrollOpen: boolean;
}

/** `always` is the host page. An unknown standing shows both paths, never none. */
export function passkeyOffer(typing: Typing, opts: { hosted: boolean; channel: boolean; always?: boolean; unsupported?: string | null }): PasskeyOffer | null {
  if (!opts.hosted || !opts.channel) return null;
  const locked = needsPasskey(typing);
  if (!locked && !opts.always) return null;
  // No passkey here and no key plugin: only another device can unlock.
  if (opts.unsupported) return { blocked: `${opts.unsupported} Use the Treehouse app on your phone or Mac to type into this host.`, unlock: false, enroll: false, enrollOpen: false };
  return { blocked: null, unlock: locked && typing.passkey !== "unenrolled", enroll: true, enrollOpen: typing.passkey !== "enrolled" };
}

/** True while a passkey can lift the lock. A refused `cancel_ask` stays disabled then. */
export function needsPasskey(typing: Typing): boolean {
  return !typing.allowed && typing.reason === "passkey_required";
}

/** What the person reads in place of the composer. Empty when typing is allowed. */
export function typingNotice(typing: Typing, place: Place | "reopen" = PLACE): string {
  if (typing.allowed) return "";
  switch (typing.reason) {
    case "session_descendant":
      return "This browser was started by an agent session, so it can watch but not type. Open this page in a browser you started yourself.";
    case "peer_unread":
      return "The daemon could not tell which program opened this page, so it blocks typing to be safe. You can still watch.";
    case "unlock_refused":
      return "The machine did not accept the unlock, so this connection can watch but not type. Unlock again to try a fresh check.";
    case "unlock_failed":
      return "Accounts could not unlock this connection, so it can watch but not type. Unlock again to retry.";
    case "passkey_required":
      if (place === "reopen") return "This device is locked. It can watch, and types once you unlock it with your account.";
      if (place === "account") return "This connection is locked. It can watch, and types once your account unlocks it.";
      if (place === "app-key") return `This device is locked. It can watch, and types after you unlock it with ${deviceWords().unlockWith}.`;
      if (place === "app") return "This device is locked, and the app cannot unlock it yet. It can watch but not type.";
      return place === "hosted"
        ? "This device is locked. It can watch, and types after you unlock it with a passkey."
        : "This device is locked, and passkeys only work from the hosted client at coilyco.dev. Open it there, add this host, and unlock it.";
    default:
      return `This connection can watch but not type (${typing.reason}).`;
  }
}
