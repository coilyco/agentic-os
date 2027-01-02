import type { Core } from "./native-notify";

// The phone hears phrases through the listen plugin (COI-6043). It has no event
// channel, so `poll` hands over the phrases finished since the last number seen.
const COMMAND = "plugin:listen|";

export interface Phrase {
  seq: number;
  text: string;
}

export interface Heard {
  listening: boolean;
  phrases: Phrase[];
  /** The newest phrase number, which is the next `after`. */
  seq: number;
  /** Android's recognizer error code once listening stopped on one. */
  error: number | null;
}

export interface Listener {
  /** True when this app has a recognizer. A failed call reads as none. */
  available(): Promise<boolean>;
  /** Asks for the microphone, then starts hearing. Rejects in words, with `code` set. */
  start(): Promise<void>;
  poll(after: number): Promise<Heard>;
  stop(): Promise<void>;
}

/** A plugin rejection: the words it carried, and its code such as `denied`. */
export class ListenRefused extends Error {
  constructor(message: string, readonly code: string) {
    super(message);
  }
}

const refusal = (error: unknown): ListenRefused => {
  const body = (error ?? {}) as { message?: unknown; code?: unknown };
  const text = typeof error === "string" ? error : typeof body.message === "string" ? body.message : "";
  return new ListenRefused(text, typeof body.code === "string" ? body.code : "other");
};

export function nativeListener(core: Core): Listener {
  return {
    available: async () => {
      try {
        return (await core.invoke(`${COMMAND}available`) as { available?: unknown } | null)?.available === true;
      } catch {
        return false;
      }
    },
    start: async () => {
      try {
        await core.invoke(`${COMMAND}start`);
      } catch (error) {
        throw refusal(error);
      }
    },
    poll: async (after) => {
      const read = (await core.invoke(`${COMMAND}poll`, { after })) as Partial<Heard> | null;
      return {
        listening: read?.listening === true,
        phrases: Array.isArray(read?.phrases) ? read.phrases : [],
        seq: typeof read?.seq === "number" ? read.seq : after,
        error: typeof read?.error === "number" ? read.error : null,
      };
    },
    stop: async () => void (await core.invoke(`${COMMAND}stop`).catch(() => null)),
  };
}
