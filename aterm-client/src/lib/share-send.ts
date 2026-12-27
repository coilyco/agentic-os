// Sending attachments to a seat: upload each (attach.ts), then paste paths and words.
// The composer and the share sheet both end in `deliver`, so a change lands in both.
import { isImageType, uploadAll, type Channels, type Progress, type Source } from "./attach";
import { attachNote, isImagePath, pasteSteps, withImagePaths } from "./images";
import { rememberSent } from "./sent-images";

const PASTE_OPEN = "\x1b[200~";
const PASTE_CLOSE = "\x1b[201~";
const STEP_MS = 200;

export interface Target {
  id: string;
  seat: string;
  /** The program asked for bracketed paste, so a path arrives as an attachment. */
  paste: boolean;
}

export interface SendIo {
  input(sessionId: string, data: string, inputId?: string): void;
  /** `final` is the Enter that submits. It goes again if its link died unconfirmed. */
  later(run: () => void, ms: number, final?: boolean): void;
}

/** Pastes each path as its own attachment, then the words. `enterOk` guards the Enter. */
export function deliver(io: SendIo, target: Target, typed: string, paths: readonly string[], enterOk: () => boolean = () => true, inputBase?: string): void {
  // Each frame takes `<base>-<step>`, so a resend of the same send repeats the ids.
  const idOf = (step: number) => (inputBase ? `${inputBase}-${step}` : undefined);
  if (target.paste) {
    const steps = pasteSteps(paths, typed, PASTE_OPEN, PASTE_CLOSE);
    for (const [index, step] of steps.entries()) {
      if (index === 0) io.input(target.id, step, idOf(index));
      else io.later(() => io.input(target.id, step, idOf(index)), index * STEP_MS);
    }
    io.later(() => enterOk() && io.input(target.id, "\r", idOf(steps.length)), (steps.length - 1) * STEP_MS + 300, true);
  } else {
    // No bracketed paste, so a path is only text. The harness may still open the file.
    io.input(target.id, `${withImagePaths(typed, paths).replace(/\r?\n/g, " ")}\r`, idOf(0));
  }
}

/** Keeps this device's copy of a sent picture, so it shows with no round trip. */
export function rememberPicture(path: string, source: Source): void {
  if (source instanceof Blob && isImageType(source.type)) rememberSent(path, source);
}

/** Uploads everything before the seat gets anything. Rejects in words. `hand` replaces
 * paste, for a host that types a whole send itself. */
export async function sendToSeat(
  channels: Channels,
  io: SendIo,
  target: Target,
  words: string,
  sources: readonly Source[],
  progress: (at: Progress) => void = () => {},
  hand: (words: string, paths: string[]) => void = (typed, paths) => deliver(io, target, typed, paths),
  uploaded: (path: string, source: Source) => void = () => {},
  signal?: AbortSignal,
): Promise<string | null> {
  const paths = await uploadAll(channels, target.id, sources, progress, uploaded, signal);
  hand(words.trim(), paths);
  return (paths.some(isImagePath) && attachNote(target.seat)) || null;
}
