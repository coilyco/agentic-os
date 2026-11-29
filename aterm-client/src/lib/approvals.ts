// A guarded action a seat asked for, which only a signature from Kai's key settles
// (COI-3960). The daemon half is COI-4014. See references/approvals.md.

export interface Approval {
  id: string;
  kind: string;
  /** What the action does, in the daemon's words. */
  what: string;
  host: string;
  /** The seat that asked. */
  asker: string;
  /** Epoch milliseconds. */
  expires: number;
}

/** What a push carries for an approval: its tag, and the button pressed on it. */
export type Choice = "approve" | "deny";

const TAG_PREFIX = "treehouse-approval-";

/** The `approvals` list, keeping only rows with every field a prompt shows. */
export function parseApprovals(raw: unknown): Approval[] {
  if (!Array.isArray(raw)) return [];
  const out: Approval[] = [];
  for (const row of raw) {
    const each = row as Record<string, unknown> | null;
    if (!each) continue;
    const { id, kind, what, host, asker } = each;
    const expires = typeof each.expires === "string" ? Date.parse(each.expires) : NaN;
    if ([id, kind, what, host, asker].every((field) => typeof field === "string" && field !== "") && Number.isFinite(expires)) {
      out.push({ id: id as string, kind: kind as string, what: what as string, host: host as string, asker: asker as string, expires });
    }
  }
  // The one that runs out first is asked first.
  return out.sort((a, b) => a.expires - b.expires);
}

/** The approval a push names, from its `treehouse-approval-<id>` tag. */
export function approvalIdOfTag(tag: unknown): string | null {
  return typeof tag === "string" && tag.startsWith(TAG_PREFIX) && tag.length > TAG_PREFIX.length ? tag.slice(TAG_PREFIX.length) : null;
}

export function parseChoice(value: unknown): Choice | null {
  return value === "approve" || value === "deny" ? value : null;
}

/** "4m 10s left", "40s left", or "Expired". */
export function timeLeft(expires: number, now: number): string {
  const seconds = Math.ceil((expires - now) / 1000);
  if (seconds <= 0) return "Expired";
  const minutes = Math.floor(seconds / 60);
  return minutes ? `${minutes}m ${seconds % 60}s left` : `${seconds}s left`;
}

/** The kind as a phrase for the title, e.g. `passkey-enroll` reads "passkey enroll". */
export function kindWords(kind: string): string {
  return kind.replace(/[-_]+/g, " ").trim();
}

/** Which key signs: the app's device key, else a passkey, else none on this device. */
export type Signer = "device-key" | "passkey" | null;

export function pickSigner(options: { deviceKey: boolean; passkeyOffered: boolean; passkeyUsable: boolean }): Signer {
  if (options.deviceKey) return "device-key";
  if (options.passkeyOffered && options.passkeyUsable) return "passkey";
  return null;
}
