<script lang="ts">
  import { onMount } from "svelte";
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import { nativeCore } from "../lib/native-notify";
  import { inAndroidApp } from "../lib/open-external";
  import { nativeListener } from "../lib/listen";
  import { nativeSpeaker } from "../lib/read-aloud";
  import { VoiceLoop } from "../lib/voice-loop";
  import { deliver } from "../lib/share-send";
  import { newSendId } from "../lib/compose";
  import { pinnedLine, replyKey } from "../lib/last-reply";
  import { app } from "../lib/app.svelte";
  import { reading, unlockVoice } from "../lib/voice.svelte";
  import { voiceModeSpeaker } from "../lib/voice-speaker";
  import type { HostConnection, Session } from "../lib/protocol";

  // Hands-free talk with the open seat on the Android app (COI-6045): the phone hears a
  // phrase, sends it, speaks the finished reply and listens again. It starts only from a
  // tap on this button, never from a stored setting, so the microphone is never on unasked.
  let { session, connection, blocked = false, on = $bindable(false) }: { session: Session; connection: HostConnection; blocked?: boolean; on?: boolean } = $props();

  const core = inAndroidApp() ? nativeCore() : null;
  const listener = core ? nativeListener(core) : null;
  const speaker = core ? nativeSpeaker(core) : null;

  let supported = $state(false);
  let phase = $state("stopped");
  let running = $state(false);
  let note = $state("");
  let beat: ReturnType<typeof setInterval> | undefined;

  const loop = listener && speaker
    ? new VoiceLoop(
        {
          listener,
          speaker: voiceModeSpeaker(speaker),
          replyKey: () => replyKey(session.id, session.lastReplyAt, pinnedLine(session.lastReply)),
          replyText: async () => {
            try {
              const whole = await connection.lastReplies?.fetch(session.id);
              if (whole?.text) return whole.text;
            } catch {
              // The first line still says something, so it is read.
            }
            return session.lastReply ?? "";
          },
          blocked: () => blocked,
          send: (words) => {
            if (connection.canCompose && connection.compose) connection.compose(session.id, words, [], newSendId());
            else deliver({ input: (id, data, inputId) => connection.input(id, data, inputId), later: (run, ms) => void setTimeout(run, ms) }, session, words, [], () => !blocked);
          },
          now: () => Date.now(),
        },
        () => {
          phase = loop!.state;
          note = loop!.note;
          running = loop!.running;
          on = running;
          if (!loop!.running) clearInterval(beat);
        },
      )
    : null;

  onMount(() => {
    on = false;
    void listener?.available().then((ok) => (supported = ok));
    return () => {
      clearInterval(beat);
      const was = loop?.running;
      void loop?.stop("Stopped.");
      // The panel goes with a closed seat, so its words go where a closed seat's do.
      // Read after the list settles, since the panel can unmount a beat before it.
      // The prop reads undefined once the panel is gone, so the seat is named now.
      const { id, identity } = session;
      if (was) setTimeout(() => !app.sessions.some((seat) => seat.id === id) && !app.closeNote && (app.closeNote = `Voice mode stopped. ${identity} closed.`), 50);
    };
  });

  async function toggle(): Promise<void> {
    if (!loop) return;
    if (loop.running) return void (await loop.stop("Stopped."));
    unlockVoice();
    clearInterval(beat);
    beat = setInterval(() => void loop.step(), 500);
    await loop.start();
  }
</script>

{#if supported}
  <div class="voice">
    <button type="button" class="button quiet" aria-pressed={running} aria-label="Talk hands-free" use:tip={running ? "Stop talking hands-free" : "Talk hands-free"} onclick={toggle}>
      <Icon name={running ? "stop" : "mic"} filled={running} /><span>{running ? "Stop voice" : "Voice mode"}</span>
    </button>
    {#if running && reading.key?.startsWith("voice:") && (reading.view.note || reading.view.used > 0)}
      <span class="cost" role="status">{reading.view.used > 0 ? `${reading.view.used} characters used by ElevenLabs. ` : ""}{reading.view.note}</span>
    {/if}
    {#if note && phase !== "starting"}<span class="note" class:stopped={phase === "stopped"} role="status">{note}</span>{/if}
  </div>
{/if}

<style>
  .voice { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 2px 12px 0; }
  .button { gap: 6px; }
  .note { font-size: 13px; color: var(--muted-text, inherit); }
  .cost { font-size: 13px; color: var(--muted-text, inherit); }
  .note.stopped { color: var(--danger-text); }
</style>
