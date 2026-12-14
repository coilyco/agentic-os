// The app's unlock: a key held by the phone's Keystore behind the fingerprint prompt.
// The plugin is the app's. This reads what it returns and says what went wrong.
import { deviceWords, type DeviceWords } from "./device-words";

/** Whether the phone can ask for a fingerprint or screen lock, per the plugin. */
export type Biometric = "ready" | "none_enrolled" | "unsupported" | "invalidated";

export interface KeyStatus {
  enrolled: boolean;
  keyId: string | null;
  biometric: Biometric;
}

export interface EnrolledKey {
  keyId: string;
  publicKey: string;
  /** The certificate chain, leaf first. Empty for a Mac key. */
  attestation: string[];
  /** Set only by a Mac key: `macos-software` (COI-4187). */
  attestationKind?: string;
  /** A Mac key's proof of possession. Present exactly when the kind is. */
  signature?: string;
}

export interface Signed {
  keyId: string;
  signature: string;
}

/** A failure in words. `reason` names the daemon's refusal, when it was one. */
export class DeviceKeyError extends Error {
  constructor(message: string, readonly reason?: string) {
    super(message);
  }
}

/** The plugin's own call, present only inside the app. */
export type Invoke = (command: string, args?: Record<string, unknown>) => Promise<unknown>;

/** The page's bridge to the plugin, or null in a browser and in an app without it. */
export function bridge(scope: unknown = globalThis): Invoke | null {
  const invoke = (scope as { __TAURI__?: { core?: { invoke?: unknown } } }).__TAURI__?.core?.invoke;
  return typeof invoke === "function" ? (invoke as Invoke) : null;
}

const BIOMETRICS: readonly Biometric[] = ["ready", "none_enrolled", "unsupported", "invalidated"];
const str = (value: unknown): string | null => (typeof value === "string" && value !== "" ? value : null);
const COMMAND = "plugin:devicekey|";

export function parseStatus(raw: unknown): KeyStatus {
  const { enrolled, key_id, biometric } = (raw ?? {}) as { enrolled?: unknown; key_id?: unknown; biometric?: unknown };
  // An unreadable answer is the cautious one: no prompt to rely on.
  const known = BIOMETRICS.find((each) => each === biometric) ?? "unsupported";
  return { enrolled: enrolled === true, keyId: str(key_id), biometric: known };
}

const MAC_KIND = "macos-software";

export function parseEnrolled(raw: unknown): EnrolledKey {
  const { key_id, public_key, attestation, attestation_kind, signature } = (raw ?? {}) as Record<string, unknown>;
  const keyId = str(key_id);
  const publicKey = str(public_key);
  const listed = Array.isArray(attestation) && attestation.every((cert) => str(cert) !== null) ? (attestation as string[]) : null;
  const unreadable = new DeviceKeyError(`The ${deviceWords().device} made a key the app could not read.`);
  if (!keyId || !publicKey || !listed) throw unreadable;
  // A Mac key has no chain and signs instead. Android keeps its chain.
  if (attestation_kind === undefined) {
    if (listed.length === 0) throw unreadable;
    return { keyId, publicKey, attestation: listed };
  }
  const proof = str(signature);
  if (attestation_kind !== MAC_KIND || !proof) throw unreadable;
  return { keyId, publicKey, attestation: listed, attestationKind: MAC_KIND, signature: proof };
}

export function parseSigned(raw: unknown): Signed {
  const { key_id, signature } = (raw ?? {}) as Record<string, unknown>;
  const keyId = str(key_id);
  const proof = str(signature);
  if (!keyId || !proof) throw new DeviceKeyError(`The ${deviceWords().device} answered the prompt in a way the app could not read.`);
  return { keyId, signature: proof };
}

/** What a person reads when the device cannot ask, or null when it can. */
export function biometricNotice(biometric: Biometric, words: DeviceWords = deviceWords()): string | null {
  switch (biometric) {
    case "none_enrolled":
      return words.noneEnrolled;
    case "unsupported":
      return words.unsupported;
    case "invalidated":
      return words.invalidated;
    default:
      return null;
  }
}

/** The plugin rejects with a code and a message. Anything else is a plain stop. */
export function deviceKeyFailure(error: unknown, words: DeviceWords = deviceWords()): string {
  const code = (error as { code?: unknown } | null)?.code;
  switch (code) {
    case "cancelled":
      return "You closed the prompt, so nothing was unlocked.";
    case "lockout":
      return words.lockout;
    case "none_enrolled":
    case "unsupported":
    case "invalidated":
      return biometricNotice(code, words) ?? "";
    default:
      return `The ${words.device} stopped the ${words.biometric} prompt.`;
  }
}

/** The failure after the daemon spent a code, so the person knows to ask for another. */
export const KEY_CODE_SPENT = "That code is used up. Run `treehouse passkey enroll` again for a new one.";

async function call(invoke: Invoke, command: string, args?: Record<string, unknown>): Promise<unknown> {
  try {
    return await invoke(`${COMMAND}${command}`, args);
  } catch (error) {
    if (error instanceof DeviceKeyError) throw error;
    throw new DeviceKeyError(deviceKeyFailure(error));
  }
}

// `label` picks which of the phone's keys a call reads or makes (COI-4006). `forUse`: a
// signature follows, so the Mac may ask its password to read the key (COI-4784).
export async function keyStatus(invoke: Invoke, label: string, forUse = false): Promise<KeyStatus> {
  return parseStatus(await call(invoke, "status", { label, ...(forUse ? { read: true } : {}) }));
}

export async function enrollKey(invoke: Invoke, challenge: string, label: string): Promise<EnrolledKey> {
  return parseEnrolled(await call(invoke, "enroll", { challenge, label }));
}

export async function signChallenge(invoke: Invoke, challenge: string, prompt: string, label: string): Promise<Signed> {
  return parseSigned(await call(invoke, "sign", { challenge, prompt, label }));
}

/** Signs an approval's challenge. The plugin adds the approval prefix itself, so a page
 * can never turn an unlock signature into an approval (COI-3960). */
export async function signApproval(invoke: Invoke, challenge: string, prompt: string, label: string): Promise<Signed> {
  return parseSigned(await call(invoke, "sign_approval", { challenge, prompt, label }));
}

/** A phone that can ask may enroll. One that cannot would only waste the code. */
export function mayEnroll(status: KeyStatus): boolean {
  return status.biometric === "ready" || status.biometric === "invalidated";
}

/** What the unlock section offers. `standing` is the daemon's word, null if unsaid. */
export interface KeyOffer {
  /** A sentence in place of any control, because nothing here can help yet. */
  blocked: string | null;
  unlock: boolean;
  enroll: boolean;
  enrollOpen: boolean;
}

export function keyOffer(status: KeyStatus | null, standing: "enrolled" | "unenrolled" | null, unknownToDaemon: boolean): KeyOffer | null {
  if (status === null) return null;
  const notice = biometricNotice(status.biometric);
  if (notice && !mayEnroll(status)) return { blocked: notice, unlock: false, enroll: false, enrollOpen: false };
  const canUnlock = status.enrolled && status.biometric === "ready" && standing !== "unenrolled" && !unknownToDaemon;
  return { blocked: notice, unlock: canUnlock, enroll: true, enrollOpen: !canUnlock };
}
