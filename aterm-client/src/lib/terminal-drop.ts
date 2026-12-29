// A file dropped on the shell beside a seat goes up to the host the shell runs on, and
// its path is typed at the cursor, quoted, with no Enter, so the person reads the line
// before running it. COI-6292, references/terminal-split.md.
import { prepare, uploadAll, uploadLine, type Source } from "./attach";
import type { FileChannel } from "./protocol";

/** What a drop needs of the host that holds the shell. */
export interface ShellHost {
  readonly files?: FileChannel;
  input(sessionId: string, data: string): void;
}

export const carriesFiles = (event: DragEvent): boolean => Array.from(event.dataTransfer?.types ?? []).includes("Files");

/** POSIX single quotes, with each inner quote closed, escaped and reopened. */
export const shellQuote = (path: string): string => `'${path.replaceAll("'", `'\\''`)}'`;

// A control byte would end the line or press a key, and the daemon names none.
const CONTROL = /[\u0000-\u001f\u007f]/;

/** Uploads each source, then types the quoted paths as one input. */
export async function dropOnShell(host: ShellHost, shellId: string, sources: readonly Source[], say: (words: string) => void): Promise<void> {
  const channels = host.files ? { files: host.files } : {};
  const { ready, refusal } = await prepare(sources, 0, channels);
  if (ready.length === 0) return say(refusal ?? "Nothing was dropped.");
  try {
    const paths = await uploadAll(channels, shellId, ready, (at) => say(uploadLine(at)));
    if (paths.some((path) => CONTROL.test(path))) return say("The host named a file with a character a shell would act on, so its path was not typed.");
    host.input(shellId, paths.map(shellQuote).join(" "));
    say(refusal ?? "");
  } catch (error) {
    say(error instanceof Error ? error.message : "The file could not be sent to this host.");
  }
}
