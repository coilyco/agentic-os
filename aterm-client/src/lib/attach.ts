// The one upload path for a message's attachments, shared by the composer and the share
// sheet. A picture goes as `image_upload` so a harness can attach it, and everything else
// goes in pieces as `file_upload`. Design: references/attachments.md.
import { fitImage, formatSize, IMAGE_TYPES, isImagePath, MAX_IMAGES } from "./images";
import type { FileChannel, ImageChannel } from "./protocol";

/** What can be attached: a browser `File`, or a phone share read in pieces. */
export interface Source {
  readonly name: string;
  readonly type: string;
  readonly size: number;
  slice(start: number, end: number): { arrayBuffer(): Promise<ArrayBuffer> };
  /** Lets go of a copy held for this source, once it is sent or dropped. */
  release?(): void;
}

export interface Channels {
  images?: Pick<ImageChannel, "maxBytes" | "upload">;
  files?: FileChannel;
}

/** Most attachments one message carries. */
export const MAX_ATTACHMENTS = MAX_IMAGES;

export const isImageType = (type: string): boolean => (IMAGE_TYPES as readonly string[]).includes(type);

/** Most raw bytes one `image_upload` frame carries. The broker drops a socket over 1 MiB
 * and base64 is 4/3 the size (COI-6423). */
export const SINGLE_FRAME_BYTES = 700_000;

/** True when this goes as a picture: the host takes images and this one fits as it is.
 * A bigger one goes in pieces where the host takes files, beside the pictures. */
function asImage(source: Source, channels: Channels): channels is Channels & { images: NonNullable<Channels["images"]> } {
  const { images, files } = channels;
  if (images === undefined || typeof Blob === "undefined" || !(source instanceof Blob) || !isImageType(source.type)) return false;
  return source.size <= images.maxBytes && (source.size <= SINGLE_FRAME_BYTES || files === undefined);
}

const TYPE_EXTENSION: Record<string, string> = { "image/png": "png", "image/jpeg": "jpg", "image/gif": "gif", "image/webp": "webp" };

/** A picture sent in pieces keeps an extension the seat reads as an image, since a camera
 * or a paste may name it nothing. */
function pictureNamed(source: Source): Source {
  const extension = TYPE_EXTENSION[source.type];
  if (!extension || isImagePath(source.name.toLowerCase())) return source;
  const name = `${source.name.replace(/\.[^./]*$/, "") || "image"}.${extension}`;
  return { name, type: source.type, size: source.size, slice: (start, end) => source.slice(start, end), release: () => source.release?.() };
}

const nameOf = (source: Source): string => source.name || "That file";

/** Why this host cannot take this one, in words, or null when it can. */
export function refusalFor(source: Source, channels: Channels): string | null {
  const { images, files } = channels;
  if (!images && !files) return "This host cannot take attachments, so nothing was added. It needs a newer Treehouse.";
  if (asImage(source, channels)) return null;
  // A still picture over the limit is shrunk on the way in, so it is not refused here.
  if (images && source instanceof Blob && isImageType(source.type) && source.type !== "image/gif") return null;
  if (!files) {
    if (source.type === "image/gif") return `${nameOf(source)} is ${formatSize(source.size)}, over the ${formatSize(images!.maxBytes)} this host takes, and a GIF cannot be shrunk without losing its motion.`;
    return `${nameOf(source)} was left out. This host takes PNG, JPEG, GIF and WebP pictures only, so it needs a newer Treehouse for other files.`;
  }
  if (source.size === 0) return `${nameOf(source)} was left out. It is empty, or it is a folder.`;
  if (source.size > files.maxBytes) return `${nameOf(source)} is ${formatSize(source.size)}, over the ${formatSize(files.maxBytes)} this host takes.`;
  return null;
}

/** A message over the seat's whole budget would push out its own earliest files. */
export function budgetRefusal(sources: readonly Source[], channels: Channels): string | null {
  const budget = channels.files?.budgetBytes;
  const total = sources.reduce((sum, source) => sum + source.size, 0);
  return budget !== undefined && total > budget ? `These come to ${formatSize(total)}, over the ${formatSize(budget)} this host holds for one seat. Remove some and send the rest.` : null;
}

export interface Prepared {
  ready: Source[];
  /** Why something was left out, in words a person can act on. */
  refusal: string | null;
  /** Said, not refused: a picture was shrunk to fit. */
  info: string | null;
}

/** Screens what was picked or dropped, and shrinks a still over the image limit. */
export async function prepare(sources: readonly Source[], waiting: number, channels: Channels): Promise<Prepared> {
  const ready: Source[] = [];
  const shrunk: string[] = [];
  let refusal: string | null = null;
  const limit = channels.images?.maxBytes;
  // The caller releases: the share sheet keeps a refused file, for a host that takes it.
  const leave = (words: string): void => void (refusal ??= words);
  for (const source of sources) {
    const refused = refusalFor(source, channels);
    if (refused) {
      leave(refused);
      continue;
    }
    if (waiting + ready.length >= MAX_ATTACHMENTS) {
      leave(`A message carries ${MAX_ATTACHMENTS} attachments at most. Send these, then add more.`);
      continue;
    }
    if (limit === undefined || !isImageType(source.type) || source.size <= limit || source.type === "image/gif" || !(source instanceof File)) {
      ready.push(source);
      continue;
    }
    const fitted = await fitImage(source, limit);
    if (fitted) {
      ready.push(fitted);
      shrunk.push(`${source.name || "A picture"} went from ${formatSize(source.size)} to ${formatSize(fitted.size)}`);
    } else if (channels.files && source.size <= channels.files.maxBytes) {
      ready.push(source);
    } else {
      leave(`${source.name || "That picture"} is ${formatSize(source.size)} and could not be shrunk under ${formatSize(limit)}.`);
    }
  }
  return { ready, refusal, info: shrunk.length ? `Shrunk to fit the ${formatSize(limit!)} limit. ${shrunk.join(". ")}.` : null };
}

export interface Progress {
  /** Attachments already up, of how many. */
  done: number;
  total: number;
  /** The one going up now, and how much of it has landed. */
  name: string;
  sent: number;
  bytes: number;
}

export function uploadLine(progress: Progress | null): string {
  if (!progress || progress.done >= progress.total) return "Sending your message.";
  const { done, total, name, sent, bytes } = progress;
  const which = total > 1 ? `${done + 1} of ${total}, ` : "";
  // A share that fits in one piece has no percent worth reading.
  const part = sent > 0 && sent < bytes ? `, ${Math.floor((sent / bytes) * 100)}% of ${formatSize(bytes)}` : `, ${formatSize(bytes)}`;
  return `Uploading ${which}${name || "a file"}${part}.`;
}

export const CANCELLED = "Upload cancelled.";

/** Uploads each in turn for its path. Rejects in words, so nothing half sends. */
export async function uploadAll(
  channels: Channels,
  sessionId: string,
  sources: readonly Source[],
  progress: (at: Progress) => void = () => {},
  uploaded: (path: string, source: Source) => void = () => {},
  signal?: AbortSignal,
): Promise<string[]> {
  const over = budgetRefusal(sources, channels);
  if (over) throw new Error(over);
  const paths: string[] = [];
  for (const [index, source] of sources.entries()) {
    if (signal?.aborted) throw new Error(CANCELLED);
    const at = { done: index, total: sources.length, name: source.name, bytes: source.size };
    progress({ ...at, sent: 0 });
    let path: string;
    if (asImage(source, channels)) {
      path = await channels.images.upload(sessionId, source as unknown as Blob);
      if (signal?.aborted) throw new Error(CANCELLED);
    } else {
      const refused = refusalFor(source, channels);
      if (refused || !channels.files) throw new Error(refused ?? `${nameOf(source)} could not be sent to this host.`);
      path = await channels.files.upload(sessionId, pictureNamed(source), (sent) => progress({ ...at, sent }), signal);
    }
    uploaded(path, source);
    paths.push(path);
  }
  return paths;
}
