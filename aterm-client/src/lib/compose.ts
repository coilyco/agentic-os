// A composer send as one `compose` frame the daemon types itself. Design:
// references/compose.md in tooling-aterm-client.
import type { MessageState } from "./protocol";

/** `welcome.features` names this when the daemon takes a `compose` frame. */
export const COMPOSE_FEATURE = "compose";

/** `welcome.features` names this when the daemon drops a repeated `input_id`. */
export const INPUT_ID_FEATURE = "input_id";

/** What the daemon said of a send: its state at the receipt, or when it settled. */
export interface ComposeReceipt {
  state: MessageState;
  reason?: string;
}

// The daemon takes 8 to 64 of A-Za-z0-9_-, and a retry must repeat the id it chose.
export function newSendId(): string {
  const bytes = new Uint8Array(12);
  if (globalThis.crypto?.getRandomValues) globalThis.crypto.getRandomValues(bytes);
  else for (let at = 0; at < bytes.length; at++) bytes[at] = Math.floor(Math.random() * 256);
  return `s${Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("")}`;
}
