// Where an app rests a direct connection's unlock proof across a discarded page or
// WebView (COI-5411), in the device key plugin's resume slot. A browser page keeps none.
import type { Core } from "./native-notify";

/** One proof per saved host address. Reads, writes and clears never throw. */
export interface ProofStore {
  read(host: string): Promise<string | null>;
  write(host: string, proof: string): Promise<void>;
  clear(host: string): Promise<void>;
}

// Commands of their own, so a shell whose plugin predates them rejects the call. A slot
// argument it ignored would read or erase the kept sign-in.
const COMMAND = "plugin:devicekey|";

function parse(text: unknown): Record<string, string> {
  if (typeof text !== "string") return {};
  try {
    const held: unknown = JSON.parse(text);
    if (!held || typeof held !== "object" || Array.isArray(held)) return {};
    return Object.fromEntries(Object.entries(held).filter((entry): entry is [string, string] => typeof entry[1] === "string" && entry[1] !== ""));
  } catch {
    return {};
  }
}

/** The one slot holds a JSON map, and each change runs after the last one finished. */
export function nativeProofStore(core: Core): ProofStore {
  const quietly = (command: string, args?: unknown) => core.invoke(COMMAND + command, args).catch(() => null);
  const held = async () => parse(((await quietly("resume_read")) as { value?: unknown } | null)?.value);
  let turn: Promise<unknown> = Promise.resolve();
  const change = (edit: (all: Record<string, string>) => void): Promise<void> => {
    const next = turn.then(async () => {
      const all = await held();
      edit(all);
      await (Object.keys(all).length ? quietly("resume_write", { value: JSON.stringify(all) }) : quietly("resume_clear"));
    });
    turn = next.catch(() => undefined);
    return next.then(() => undefined, () => undefined);
  };
  return {
    read: async (host) => (await turn.then(held))[host] ?? null,
    write: (host, proof) => change((all) => void (all[host] = proof)),
    clear: (host) => change((all) => void delete all[host]),
  };
}
