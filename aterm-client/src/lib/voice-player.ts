import type { Player } from "./voice-read";

// A tiny silent clip. Playing it inside the click keeps the browser's permission to play
// the real audio, which arrives after a network wait the gesture would not outlast.
const SILENCE = "data:audio/wav;base64,UklGRiQAAABXQVZFZm10IBAAAAABAAEAQB8AAEAfAAABAAgAZGF0YQAAAAA=";

export interface BrowserPlayer extends Player {
  /** Call it inside the click that starts a read. */
  unlock(): void;
}

export function browserPlayer(): BrowserPlayer {
  const audio = new Audio();
  let url = "";
  let settle: (() => void) | null = null;
  const release = (): void => {
    if (url) URL.revokeObjectURL(url);
    url = "";
  };
  return {
    unlock: () => {
      audio.src = SILENCE;
      void Promise.resolve(audio.play()).catch(() => undefined);
    },
    play: (blob) =>
      new Promise<void>((resolve, reject) => {
        release();
        url = URL.createObjectURL(blob);
        settle = resolve;
        audio.onended = () => resolve();
        audio.onerror = () => reject(new Error("The audio would not play."));
        audio.src = url;
        Promise.resolve(audio.play()).catch(reject);
      }),
    pause: () => audio.pause(),
    resume: () => void Promise.resolve(audio.play()).catch(() => undefined),
    stop: () => {
      audio.pause();
      audio.onended = null;
      audio.onerror = null;
      settle?.();
      settle = null;
      release();
    },
    fraction: () => (audio.duration > 0 ? audio.currentTime / audio.duration : 0),
  };
}
