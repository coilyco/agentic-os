import { chunkText } from "./page-text";
import { nativeSpeaker, speakable, type Speaker } from "./read-aloud";
import type { Device } from "./voice-read";

// The phone's engine takes the text whole and has no pause. A browser's engine drops long
// utterances, so it is fed in sentences, and it can pause.
const BROWSER_PIECE = 220;

export function androidVoice(speaker: Speaker): Device {
  let watch: ReturnType<typeof setInterval> | undefined;
  return {
    available: () => true,
    speak: (text, end, fail) => {
      speaker.speak(`read-${Date.now()}`, speakable(text)).then(
        () => {
          let heard = false;
          let idle = 0;
          watch = setInterval(async () => {
            const phase = await speaker.phase();
            if (phase === "speaking") heard = true;
            idle = phase === "speaking" ? 0 : idle + 1;
            if (idle >= (heard ? 1 : 4)) {
              clearInterval(watch);
              end();
            }
          }, 500);
        },
        (error: unknown) => fail(error instanceof Error ? error.message : String(error)),
      );
    },
    stop: () => {
      clearInterval(watch);
      void speaker.stop();
    },
  };
}

export function browserVoice(synth: SpeechSynthesis | undefined = typeof speechSynthesis === "undefined" ? undefined : speechSynthesis): Device {
  let queue: string[] = [];
  return {
    available: () => synth !== undefined && typeof SpeechSynthesisUtterance !== "undefined",
    speak: (text, end, fail) => {
      synth!.cancel();
      queue = chunkText(speakable(text), BROWSER_PIECE);
      const next = (): void => {
        const piece = queue.shift();
        if (piece === undefined) return end();
        const utterance = new SpeechSynthesisUtterance(piece);
        utterance.onend = next;
        utterance.onerror = (event) => {
          if (event.error === "canceled" || event.error === "interrupted") return;
          fail(event.error);
        };
        synth!.speak(utterance);
      };
      next();
    },
    pause: () => synth?.pause(),
    resume: () => synth?.resume(),
    stop: () => {
      queue = [];
      synth?.cancel();
    },
  };
}

export const deviceVoiceFor = (speaker: Speaker | null): Device => (speaker ? androidVoice(speaker) : browserVoice());
export { nativeSpeaker };
