// What Android's Share menu handed the app: files read on demand, and words.
// Shapes: models.rs in the sharetarget plugin. Design: references/android-sharetarget.md.
import { isImageType, MAX_ATTACHMENTS, type Source } from "./attach";
import { bridge, type Invoke } from "./device-key";
import { formatSize } from "./images";

const TAKE = "plugin:sharetarget|take";
const READ = "plugin:sharetarget|read";
const RELEASE = "plugin:sharetarget|release";

/** The plugin's copy cap per item, `ShareRules.MAX_BYTES` in Kotlin. */
export const SHARE_READ_MAX_BYTES = 1_000_000_000;
/** A picture up to this is read at once, for its thumbnail and for shrinking. */
export const SHARE_PICTURE_MAX_BYTES = 25_000_000;
const PICTURE_PIECE = 1_000_000;

export type SkipReason = "too_big" | "unreadable" | "too_many" | "no_space";
const REASONS: readonly SkipReason[] = ["too_big", "unreadable", "too_many", "no_space"];

/** What was shared: files, the words that came with them, and what was left out. */
export interface Shared {
  files: Source[];
  text: string;
  notes: string[];
}

export function skipWords(name: string, reason: SkipReason): string {
  switch (reason) {
    case "too_big":
      return `${name} is over ${formatSize(SHARE_READ_MAX_BYTES)}, too big to take from the Share menu.`;
    case "unreadable":
      return `${name} could not be read. The app that shared it may have taken it back, so share it again.`;
    case "too_many":
      return `A message carries ${MAX_ATTACHMENTS} attachments at most, so ${name} was left out.`;
    case "no_space":
      return `${name} did not fit in this phone's free space, so it was left out.`;
  }
}

function decode(data: string): Uint8Array<ArrayBuffer> {
  const raw = atob(data);
  const bytes = new Uint8Array(raw.length);
  for (let index = 0; index < raw.length; index++) bytes[index] = raw.charCodeAt(index);
  return bytes;
}

/** The app's cached copy of one shared item, read a piece at a time over the bridge. */
export class SharedFile implements Source {
  constructor(
    private invoke: Invoke,
    private id: string,
    readonly name: string,
    readonly type: string,
    readonly size: number,
  ) {}

  slice(start: number, end: number): { arrayBuffer(): Promise<ArrayBuffer> } {
    return {
      arrayBuffer: async () => {
        const length = Math.max(0, Math.min(end, this.size) - start);
        if (length === 0) return new ArrayBuffer(0);
        const answer = (await this.invoke(READ, { id: this.id, offset: start, length })) as { data?: unknown };
        if (typeof answer?.data !== "string") throw new Error(`${this.name} could not be read. Share it again.`);
        return decode(answer.data).buffer;
      },
    };
  }

  release(): void {
    void this.invoke(RELEASE, { ids: [this.id] }).catch((error: unknown) => console.warn("share target: release failed", error));
  }
}

/** A small picture as a `File`, or null when it could not be read. */
async function picture(source: SharedFile): Promise<File | null> {
  try {
    const pieces: ArrayBuffer[] = [];
    for (let at = 0; at < source.size; at += PICTURE_PIECE) pieces.push(await source.slice(at, at + PICTURE_PIECE).arrayBuffer());
    return new File(pieces, source.name, { type: source.type });
  } catch {
    return null;
  } finally {
    source.release();
  }
}

const str = (value: unknown): string => (typeof value === "string" ? value : "");

/** The answer as files and words, or null if none waited. A bad item is a note. */
export async function parseShared(raw: unknown, invoke: Invoke): Promise<Shared | null> {
  const { files: items, skipped, text } = (raw ?? {}) as { files?: unknown; skipped?: unknown; text?: unknown };
  const files: Source[] = [];
  const notes: string[] = [];
  for (const item of Array.isArray(items) ? items : []) {
    const { id, name, mime, size } = (item ?? {}) as Record<string, unknown>;
    const label = str(name) || "A file";
    if (!str(id) || typeof size !== "number") {
      notes.push(skipWords(label, "unreadable"));
      continue;
    }
    const source = new SharedFile(invoke, str(id), label, str(mime) || "application/octet-stream", size);
    if (!isImageType(source.type) || size > SHARE_PICTURE_MAX_BYTES) {
      files.push(source);
      continue;
    }
    const read = await picture(source);
    if (read) files.push(read);
    else notes.push(skipWords(label, "unreadable"));
  }
  for (const item of Array.isArray(skipped) ? skipped : []) {
    const { name, reason } = (item ?? {}) as Record<string, unknown>;
    const known = REASONS.find((each) => each === reason) ?? "unreadable";
    notes.push(skipWords(str(name) || "An item", known));
  }
  const words = str(text).trim();
  if (files.length === 0 && notes.length === 0 && !words) return null;
  return { files, text: words, notes };
}

// Null in a browser, an app without the plugin, and on failure. A failure looks like an
// old app, and a sheet on every launch is worse than a repeat share.
export async function takeShared(invoke: Invoke | null = bridge()): Promise<Shared | null> {
  if (!invoke) return null;
  try {
    return await parseShared(await invoke(TAKE), invoke);
  } catch (error) {
    console.warn("share target: take failed", error);
    return null;
  }
}
