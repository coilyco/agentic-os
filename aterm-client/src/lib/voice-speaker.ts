import { reading, speakAloud, stopReading } from "./voice.svelte";
import type { Speaker } from "./read-aloud";

/** Voice mode's speaker: ElevenLabs where the account has it, else the phone's engine,
 * inside the session a tap on Voice mode started (COI-6398). */
export function voiceModeSpeaker(device: Speaker): Speaker {
  return {
    available: () => device.available(),
    speak: (id, text) => speakAloud(`voice:${id}`, text, "voice"),
    stop: async () => {
      stopReading();
      await device.stop();
    },
    phase: async () => {
      if (!reading.key?.startsWith("voice:")) return "idle";
      const { phase, code } = reading.view;
      if (phase === "loading" || phase === "playing" || phase === "paused") return "speaking";
      // The phone took its audio away mid-reply, which the loop reads as idle.
      if (phase === "error") return code === "interrupted" ? "idle" : "error";
      return phase === "done" ? "done" : "idle";
    },
  };
}
