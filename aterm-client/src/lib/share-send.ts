// Sending images to a seat: upload each, then paste the paths and the words. The composer
// and the share sheet both end in `deliver`, so a change to the paste lands in both.
import { attachNote, pasteSteps, withImagePaths } from "./images";
import type { ImageChannel } from "./protocol";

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
  input(sessionId: string, data: string): void;
  /** `final` is the Enter that submits. It goes again if its link died unconfirmed. */
  later(run: () => void, ms: number, final?: boolean): void;
}

/** Pastes each path as its own attachment, then the words. `enterOk` guards the Enter. */
export function deliver(io: SendIo, target: Target, typed: string, paths: readonly string[], enterOk: () => boolean = () => true): void {
  if (target.paste) {
    const steps = pasteSteps(paths, typed, PASTE_OPEN, PASTE_CLOSE);
    for (const [index, step] of steps.entries()) {
      if (index === 0) io.input(target.id, step);
      else io.later(() => io.input(target.id, step), index * STEP_MS);
    }
    io.later(() => enterOk() && io.input(target.id, "\r"), (steps.length - 1) * STEP_MS + 300, true);
  } else {
    // No bracketed paste, so a path is only text. The harness may still open the file.
    io.input(target.id, `${withImagePaths(typed, paths).replace(/\r?\n/g, " ")}\r`);
  }
}

/** Uploads each file in turn, with `progress` before one and `uploaded` after. */
export async function uploadAll(
  channel: Pick<ImageChannel, "upload">,
  id: string,
  files: readonly File[],
  progress: (done: number, total: number) => void = () => {},
  uploaded: (path: string, file: File) => void = () => {},
): Promise<string[]> {
  const paths: string[] = [];
  for (const [index, file] of files.entries()) {
    progress(index, files.length);
    const path = await channel.upload(id, file);
    uploaded(path, file);
    paths.push(path);
  }
  return paths;
}

/** Uploads all files before the seat gets anything. Rejects in words. `hand` replaces the
 * paste, for a host that types a whole send itself. */
export async function sendToSeat(
  channel: Pick<ImageChannel, "upload">,
  io: SendIo,
  target: Target,
  words: string,
  files: readonly File[],
  progress: (done: number, total: number) => void = () => {},
  hand: (words: string, paths: string[]) => void = (typed, paths) => deliver(io, target, typed, paths),
  uploaded: (path: string, file: File) => void = () => {},
): Promise<string | null> {
  const paths = await uploadAll(channel, target.id, files, progress, uploaded);
  hand(words.trim(), paths);
  return (paths.length && attachNote(target.seat)) || null;
}
