import type { Core } from "./native-notify";

// The phone reads a seat's reply aloud through the speak plugin (COI-6042).
// It has no event channel, so `poll` says when the engine ends.
const COMMAND = "plugin:speak|";

export interface Speaker {
  /** True when this app has an engine to speak with. A failed call reads as none. */
  available(): Promise<boolean>;
  /** Flushes whatever is speaking and starts this text. Rejects in words. */
  speak(id: string, text: string): Promise<void>;
  stop(): Promise<void>;
  /** The engine's phase. A failed call reads as idle. */
  phase(): Promise<Phase>;
}

export type Phase = "idle" | "speaking" | "done" | "error";

export function nativeSpeaker(core: Core): Speaker {
  return {
    available: async () => {
      try {
        return (await core.invoke(`${COMMAND}available`) as { available?: unknown } | null)?.available === true;
      } catch {
        return false;
      }
    },
    speak: async (id, text) => void (await core.invoke(`${COMMAND}speak`, { id, text })),
    stop: async () => void (await core.invoke(`${COMMAND}stop`).catch(() => null)),
    phase: async () => {
      try {
        const phase = (await core.invoke(`${COMMAND}poll`) as { phase?: unknown } | null)?.phase;
        return phase === "speaking" || phase === "done" || phase === "error" ? phase : "idle";
      } catch {
        return "idle";
      }
    },
  };
}

/** A reply as it is said: markup that reads badly aloud is dropped, its words kept. */
export function speakable(markdown: string): string {
  return markdown
    .replace(/```[\s\S]*?```/g, " code omitted. ")
    .replace(/`([^`]*)`/g, "$1")
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/^\s{0,3}(#{1,6}|>|[-*+]|\d+\.)\s+/gm, "")
    .replace(/[*_~]{1,3}([^*_~\n]+)[*_~]{1,3}/g, "$1")
    .replace(/\s+/g, " ")
    .trim();
}
