// One read-aloud: a person's click sends the first piece to ElevenLabs, the later pieces
// follow while it plays, and anything else falls back to the device voice (COI-6398).
import { BrokerError, type TtsRequest } from "./broker";
import { chunkText } from "./page-text";

export interface Synth {
  speak(request: TtsRequest): Promise<{ audio: Blob; chars: number }>;
}
/** One audio element for the whole read, so the click that made it keeps the gesture. */
export interface Player {
  /** Plays a clip and settles when it ends. A stop settles it quietly. */
  play(audio: Blob): Promise<void>;
  pause(): void;
  resume(): void;
  stop(): void;
  /** How far through the clip, 0 to 1. */
  fraction(): number;
}
export interface Device {
  available(): boolean;
  /** Settles when the engine has taken the text, and rejects when it refuses it. */
  speak(text: string, end: () => void, fail: (message: string, code?: string) => void): Promise<void>;
  /** Absent where the voice can only stop, such as the phone's engine. */
  pause?(): void;
  resume?(): void;
  stop(): void;
}
export interface ReadDeps {
  /** Null where there is no ElevenLabs route, which reads in the device voice. */
  synth: Synth | null;
  maxChars: number;
  player: Player;
  device: Device | null;
  newId: () => string;
}
export type ReadView = {
  phase: "idle" | "loading" | "playing" | "paused" | "done" | "error";
  voice: "elevenlabs" | "device";
  /** Characters read so far, of `total`. */
  done: number;
  total: number;
  /** Characters ElevenLabs billed for this read. */
  used: number;
  note: string;
  canPause: boolean;
  /** Why a read ended in error, when the engine said: `focus`, `interrupted`. */
  code?: string;
};

const IDLE: ReadView = { phase: "idle", voice: "elevenlabs", done: 0, total: 0, used: 0, note: "", canPause: true };

/** Why ElevenLabs did not read, in the words the person sees. */
export function whyDevice(error: unknown): string {
  const code = error instanceof BrokerError ? error.code : "";
  if (code === "quota") return "ElevenLabs credit is used up.";
  if (code === "passkey_required") return "Unlock this device to use the ElevenLabs voice.";
  if (code === "rate_limited") return "ElevenLabs asked for a pause.";
  return "ElevenLabs could not be reached.";
}

export class ReadSession {
  view: ReadView = { ...IDLE };
  readonly #deps: ReadDeps;
  readonly #listeners = new Set<(view: ReadView) => void>();
  // A new read or a stop bumps this, so a loop from before it ends where it stands.
  #generation = 0;
  #base = 0;
  #chunkLength = 0;
  #tick: ReturnType<typeof setInterval> | undefined;
  #started: { ok: () => void; no: (error: Error) => void } | null = null;

  constructor(deps: ReadDeps) {
    this.#deps = deps;
  }

  subscribe(listener: (view: ReadView) => void): () => void {
    this.#listeners.add(listener);
    return () => void this.#listeners.delete(listener);
  }

  #set(patch: Partial<ReadView>): void {
    this.view = { ...this.view, ...patch };
    for (const listener of this.#listeners) listener(this.view);
  }

  /** The only way a request leaves: a click calls this, nothing else does. */
  start(text: string, source: TtsRequest["source"]): Promise<void> {
    this.stop();
    const generation = ++this.#generation;
    // Settles when the voice has started or refused, for a caller that waits on it.
    const started = new Promise<void>((ok, no) => (this.#started = { ok, no }));
    started.catch(() => undefined);
    const words = text.trim();
    if (!words) {
      this.#set({ ...IDLE, phase: "error", note: "There is nothing here to read aloud." });
      this.#settle(new Error("There is nothing here to read aloud."));
      return started;
    }
    this.#base = 0;
    this.#set({ ...IDLE, phase: "loading", total: words.length, voice: this.#deps.synth ? "elevenlabs" : "device" });
    if (!this.#deps.synth) this.#device(words, generation, "ElevenLabs is not available here.");
    else void this.#run(words, source, generation);
    return started;
  }

  #settle(error?: Error): void {
    const waiting = this.#started;
    this.#started = null;
    if (error) waiting?.no(error);
    else waiting?.ok();
  }

  pause(): void {
    if (this.view.phase !== "playing") return;
    if (this.view.voice === "elevenlabs") this.#deps.player.pause();
    else this.#deps.device?.pause?.();
    this.#set({ phase: "paused" });
  }

  resume(): void {
    if (this.view.phase !== "paused") return;
    if (this.view.voice === "elevenlabs") this.#deps.player.resume();
    else this.#deps.device?.resume?.();
    this.#set({ phase: "playing" });
  }

  stop(): void {
    this.#generation++;
    clearInterval(this.#tick);
    this.#deps.player.stop();
    this.#deps.device?.stop();
    this.#settle();
    if (this.view.phase !== "idle" && this.view.phase !== "done" && this.view.phase !== "error") this.#set({ phase: "idle", done: 0 });
  }

  async #run(text: string, source: TtsRequest["source"], generation: number): Promise<void> {
    const { synth, player } = this.#deps;
    const chunks = chunkText(text, this.#deps.maxChars);
    const readId = this.#deps.newId();
    const pieces = new Map<number, Promise<Blob>>();
    const fetchPiece = (seq: number): Promise<Blob> => {
      const asked = synth!.speak({ text: chunks[seq]!, read_id: readId, seq, source }).then((reply) => {
        if (generation === this.#generation) this.#set({ used: this.view.used + reply.chars });
        return reply.audio;
      });
      pieces.set(seq, asked);
      return asked;
    };
    for (let seq = 0; seq < chunks.length; seq++) {
      let audio: Blob;
      try {
        audio = await (pieces.get(seq) ?? fetchPiece(seq));
      } catch (error) {
        if (generation !== this.#generation) return;
        return this.#device(chunks.slice(seq).join(" "), generation, whyDevice(error));
      }
      if (generation !== this.#generation) return;
      this.#chunkLength = chunks[seq]!.length;
      this.#set({ phase: this.view.phase === "paused" ? "paused" : "playing" });
      this.#watch(generation);
      this.#settle();
      // The next piece is asked for while this one plays, never while it is paused.
      if (seq + 1 < chunks.length && !pieces.has(seq + 1) && this.view.phase === "playing") void fetchPiece(seq + 1).catch(() => undefined);
      try {
        await player.play(audio);
      } catch {
        if (generation !== this.#generation) return;
        return this.#device(chunks.slice(seq).join(" "), generation, "The ElevenLabs audio would not play.");
      }
      if (generation !== this.#generation) return;
      this.#base += this.#chunkLength;
      this.#set({ done: this.#base });
    }
    clearInterval(this.#tick);
    this.#set({ phase: "done", done: this.view.total });
  }

  // Progress inside the piece that is playing.
  #watch(generation: number): void {
    clearInterval(this.#tick);
    this.#tick = setInterval(() => {
      if (generation !== this.#generation) return clearInterval(this.#tick);
      if (this.view.phase === "playing") this.#set({ done: Math.min(this.view.total, this.#base + Math.round(this.#deps.player.fraction() * this.#chunkLength)) });
    }, 250);
  }

  #device(text: string, generation: number, why: string): void {
    clearInterval(this.#tick);
    const device = this.#deps.device;
    if (!device?.available()) {
      this.#set({ phase: "error", note: `${why} This device has no voice to read with.` });
      return this.#settle(new Error("This device has no voice to read with."));
    }
    this.#set({ phase: "playing", voice: "device", note: `${why} Reading in this device's voice.`, canPause: device.pause !== undefined });
    const failed = (message: string, code?: string): void => {
      if (generation === this.#generation) this.#set({ phase: "error", note: `Not read aloud. ${message}`, ...(code ? { code } : {}) });
    };
    device
      .speak(
        text,
        () => generation === this.#generation && this.#set({ phase: "done", done: this.view.total }),
        failed,
      )
      .then(
        () => generation === this.#generation && this.#settle(),
        (error: unknown) => {
          const code = (error as { code?: unknown } | null)?.code;
          failed(error instanceof Error ? error.message : String(error), typeof code === "string" ? code : undefined);
          this.#settle(Object.assign(new Error(this.view.note), code ? { code } : {}));
        },
      );
  }
}
