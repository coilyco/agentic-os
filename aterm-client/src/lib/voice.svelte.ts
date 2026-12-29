import { speechRoute } from "./app.svelte";
import type { TtsRequest } from "./broker";
import { nativeCore } from "./native-notify";
import { inAndroidApp } from "./open-external";
import { nativeSpeaker } from "./read-aloud";
import { browserPlayer, type BrowserPlayer } from "./voice-player";
import { deviceVoiceFor } from "./voice-device";
import { ReadSession, type ReadView, type Synth } from "./voice-read";

// The one read-aloud in this window. A click on any Read aloud button lands here, and a
// new click ends the read before it (COI-6398).
const IDLE: ReadView = { phase: "idle", voice: "elevenlabs", done: 0, total: 0, used: 0, note: "", canPause: true };
export const reading = $state<{ key: string | null; view: ReadView }>({ key: null, view: IDLE });

let player: BrowserPlayer | undefined;
// A click that is still waiting on the probe when Stop is pressed must not start a read.
let clicks = 0;
let session: ReadSession | undefined;
// Free to ask, so asked again after a few minutes rather than on every click.
let probed: { at: number; available: boolean; maxChars: number } | null = null;
const PROBE_MS = 5 * 60_000;

async function route(): Promise<{ synth: Synth | null; maxChars: number }> {
  const broker = speechRoute();
  if (!broker) return { synth: null, maxChars: 0 };
  if (!probed || Date.now() - probed.at > PROBE_MS) probed = { at: Date.now(), ...(await broker.ttsAvailable()) };
  return probed.available ? { synth: { speak: (request) => broker.speak(request) }, maxChars: probed.maxChars } : { synth: null, maxChars: 0 };
}

/** Voice mode's tap calls this, so the audio that follows is allowed to play. */
export function unlockVoice(): void {
  player ??= browserPlayer();
  player.unlock();
}

/** Starts reading `text`, called from a click or tap and from nowhere else. */
export const readAloud = (key: string, text: string, source: TtsRequest["source"]): Promise<void> => speakAloud(key, text, source).catch(() => undefined);

/** The same, for voice mode: settles when the voice has started and rejects when the
 * engine refused, so the loop can say why. */
export async function speakAloud(key: string, text: string, source: TtsRequest["source"]): Promise<void> {
  // Inside the click, before any wait: the browser lets this window play audio after it.
  player ??= browserPlayer();
  player.unlock();
  const mine = ++clicks;
  session?.stop();
  reading.key = key;
  reading.view = { ...IDLE, phase: "loading", total: text.trim().length };
  const { synth, maxChars } = await route();
  if (mine !== clicks) return;
  const core = inAndroidApp() ? nativeCore() : null;
  const made = new ReadSession({ synth, maxChars, player, device: deviceVoiceFor(core ? nativeSpeaker(core) : null), newId: () => crypto.randomUUID() });
  session = made;
  made.subscribe((view) => {
    if (session === made) reading.view = view;
  });
  // A caller that waits, such as voice mode, hears a refusal the engine gave.
  await made.start(text, source);
}

export const pauseReading = (): void => session?.pause();
export const resumeReading = (): void => session?.resume();
export function stopReading(): void {
  clicks++;
  session?.stop();
  reading.key = null;
  reading.view = IDLE;
}
