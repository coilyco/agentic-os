// A seat's AGENTS.md, README.md and docs, read by the host at each ask (COI-4979).

export const SEAT_FILES_FEATURE = "seat-files";
export const AGENTS_FILE = "AGENTS.md";

export interface SeatFileEntry {
  path: string;
  size: number;
}

export interface SeatRepo {
  /** `<owner>/<repo>`, as the host names it. It is the only way to ask for a file. */
  repo: string;
  branch?: string;
  files: SeatFileEntry[];
}

export interface SeatFile {
  repo: string;
  branch?: string;
  path: string;
  text: string;
  updatedAt?: number;
  /** The host blanked what looked like a token. */
  redacted: boolean;
}

export interface SeatFileChannel {
  list(sessionId: string): Promise<SeatRepo[]>;
  /** Rejects with SeatFileRefused when the host names why. */
  read(sessionId: string, repo: string, path: string): Promise<SeatFile>;
}

const REFUSALS: Record<string, string> = {
  session_unknown: "This seat has ended, so its files cannot be read.",
  no_file: "That file is not there any more.",
  too_large: "That file is over 256 KiB, which is too large to send.",
  not_text: "That file is not text.",
  secret: "That file holds a private key, so the host does not send it.",
  passkey_required: "This device must be unlocked before it can read files.",
};

export class SeatFileRefused extends Error {
  constructor(readonly reason: string) {
    super(REFUSALS[reason] ?? "The host would not send that file.");
  }
}

export const isSeatFileRefusal = (reason: unknown): reason is string => typeof reason === "string" && Object.hasOwn(REFUSALS, reason);

type Frame = Record<string, unknown>;
const str = (value: unknown): string | undefined => (typeof value === "string" && value !== "" ? value : undefined);
const list = (value: unknown): Frame[] => (Array.isArray(value) ? value.filter((each): each is Frame => typeof each === "object" && each !== null) : []);

/** `repos` is absent when the seat has nothing to show. */
export function decodeRepos(frame: Frame): SeatRepo[] {
  return list(frame.repos).flatMap((each) => {
    const repo = str(each.repo);
    const files = list(each.files).flatMap((file) => {
      const path = str(file.path);
      return path ? [{ path, size: typeof file.size === "number" ? file.size : 0 }] : [];
    });
    const branch = str(each.branch);
    return repo && files.length ? [{ repo, ...(branch ? { branch } : {}), files }] : [];
  });
}

export function decodeFile(frame: Frame): SeatFile {
  const repo = str(frame.repo);
  const path = str(frame.path);
  // An empty file has no `text` on the wire.
  const text = frame.text ?? "";
  if (!repo || !path || typeof text !== "string") throw new Error("The host's answer held no file.");
  const branch = str(frame.branch);
  const at = Date.parse(str(frame.updated_at) ?? "");
  return { repo, path, text, redacted: frame.redacted === true, ...(branch ? { branch } : {}), ...(Number.isNaN(at) ? {} : { updatedAt: at }) };
}

/** Front matter drawn as Markdown loses its indentation, so it is fenced as written. */
export function asMarkdown(text: string): string {
  const front = /^---\r?\n([\s\S]*?)\r?\n---[ \t]*(?=\r?\n|$)/.exec(text);
  return front && !front[1]!.includes("```") ? "```\n" + front[1] + "\n```" + text.slice(front[0].length) : text;
}
