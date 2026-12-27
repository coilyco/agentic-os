import { ListenRefused, type Listener } from "./listen";
import { speakable, type Speaker } from "./read-aloud";

// The hands-free turn loop (COI-6045): hear a phrase, send it to the seat, wait for
// the seat's finished reply, speak it, hear again. One turn at a time.
export type VoiceState = "starting" | "listening" | "waiting" | "speaking" | "stopped";

export interface VoiceIo {
  listener: Listener;
  speaker: Speaker;
  /** Changes when the seat finishes a reply. */
  replyKey(): string;
  /** The whole reply, or the first line when the whole is out of reach. */
  replyText(): Promise<string>;
  /** The seat is showing a choice or menu, so typing would answer it. */
  blocked(): boolean;
  send(words: string): void;
  now(): number;
}

// The recognizer stays on while the phone talks, so the service keeps the microphone
// with the screen off. Its own voice, and the 1.5 s after it, is dropped (see the doc).
export const GRACE_MS = 1500;
// Polls of an idle engine that never began, before it counts as failed.
const NO_START = 4;
const WORDS = {
  denied: "The microphone permission was denied.",
  notifications_denied: "The notification permission was denied, and listening needs its notification.",
  unavailable: "This phone has no speech recognizer.",
} as const;

export class VoiceLoop {
  state: VoiceState = "stopped";
  /** What the loop is doing or why it stopped, in words. */
  note = "";
  private after = 0;
  private base = "";
  private deafUntil = 0;
  private heard = false;
  private idle = 0;
  private busy = false;
  private turn = 0;

  constructor(private io: VoiceIo, private onchange: () => void = () => {}) {}

  get running(): boolean {
    return this.state !== "stopped";
  }

  async start(): Promise<void> {
    if (this.running) return;
    this.set("starting", "Starting the microphone.");
    try {
      if (!(await this.io.listener.available())) return void this.halt(WORDS.unavailable);
      await this.io.listener.start();
    } catch (error) {
      const code = error instanceof ListenRefused ? error.code : "other";
      const known = (WORDS as Record<string, string>)[code];
      return void this.halt(known ?? (error instanceof Error && error.message ? error.message : "Listening did not start."));
    }
    if (this.state !== "starting") return void this.io.listener.stop();
    this.after = (await this.io.listener.poll(0).catch(() => null))?.seq ?? 0;
    this.set("listening", "Listening.");
  }

  /** Ends the loop and its microphone and voice, and says why. */
  async stop(why = "Stopped."): Promise<void> {
    if (!this.running) return;
    this.halt(why);
    await Promise.all([this.io.listener.stop(), this.io.speaker.stop()]);
  }

  /** One beat of the loop. The component calls it twice a second. */
  async step(): Promise<void> {
    if (this.busy || !this.running || this.state === "starting") return;
    this.busy = true;
    const turn = this.turn;
    try {
      if (this.state === "listening" || this.state === "waiting") await this.hear();
      if (turn !== this.turn || !this.running) return;
      if (this.state === "waiting") await this.reply();
      else if (this.state === "speaking") await this.follow();
    } catch (error) {
      void this.stop(`Stopped. ${error instanceof Error && error.message ? error.message : "The phone stopped answering."}`);
    } finally {
      this.busy = false;
    }
  }

  private async hear(): Promise<void> {
    const read = await this.io.listener.poll(this.after);
    this.after = Math.max(this.after, read.seq);
    if (!read.listening) {
      const why = read.error === null ? "Listening was stopped from its notification." : `The phone's recognizer stopped (error ${read.error}).`;
      return void this.stop(`Stopped. ${why}`);
    }
    // One turn at a time, and nothing the phone itself said is a phrase.
    if (this.state !== "listening" || this.io.now() < this.deafUntil) return;
    const words = read.phrases.map((phrase) => phrase.text.trim()).filter(Boolean).join(" ");
    if (!words) return;
    if (this.io.blocked()) {
      this.note = "Not sent. The seat is waiting on a choice.";
      return void this.onchange();
    }
    this.base = this.io.replyKey();
    this.io.send(words);
    this.set("waiting", `Sent. Waiting for the seat's reply to "${words}".`);
  }

  private async reply(): Promise<void> {
    if (this.io.replyKey() === this.base) return;
    const turn = this.turn;
    const words = speakable(await this.io.replyText());
    if (turn !== this.turn || !this.running) return;
    if (!words) return void this.listen();
    try {
      await this.io.speaker.speak(`voice-${this.io.replyKey()}`, words);
    } catch (error) {
      const focus = (error as { code?: unknown } | null)?.code === "focus";
      return void this.stop(focus ? "Stopped. Another app holds the audio." : `Stopped. ${error instanceof Error && error.message ? error.message : "The phone could not speak."}`);
    }
    this.heard = false;
    this.idle = 0;
    this.set("speaking", "Speaking the reply.");
  }

  private async follow(): Promise<void> {
    const phase = await this.io.speaker.phase();
    if (phase === "speaking") {
      this.heard = true;
      this.idle = 0;
    } else if (phase === "done") {
      this.listen();
    } else if (phase === "error") {
      void this.stop("Stopped. The phone's voice engine failed.");
    } else if (this.heard) {
      // Idle after speaking, with no done: Android took the audio away mid-reply.
      void this.stop("Stopped. Another app took the audio.");
    } else if (++this.idle >= NO_START) {
      void this.stop("Stopped. The phone's voice engine did not start.");
    }
  }

  private listen(): void {
    this.deafUntil = this.io.now() + GRACE_MS;
    this.set("listening", "Listening.");
  }

  private halt(why: string): void {
    this.turn++;
    this.set("stopped", why);
  }

  private set(state: VoiceState, note: string): void {
    this.state = state;
    this.note = note;
    this.onchange();
  }
}
