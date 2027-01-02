<script lang="ts">
  import { onMount } from "svelte";
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import { nativeCore } from "../lib/native-notify";
  import { inAndroidApp } from "../lib/open-external";
  import { nativeSpeaker, speakable, type Speaker } from "../lib/read-aloud";
  import { pinnedLine, replyKey } from "../lib/last-reply";
  import type { HostConnection, Session } from "../lib/protocol";

  // Reads each new finished reply of the open seat aloud, on the Android app (COI-6042).
  // The toggle is absent anywhere the phone has no speech engine. Voice mode speaks the replies itself, so this one holds still while it runs.
  let { session, connection, paused = false }: { session: Session; connection: HostConnection; paused?: boolean } = $props();

  const STORE = "treehouse.read-aloud";
  const core = inAndroidApp() ? nativeCore() : null;
  const speaker: Speaker | null = core ? nativeSpeaker(core) : null;

  let supported = $state(false);
  let on = $state(localStorage.getItem(STORE) === "on");
  let speaking = $state(false);
  let note = $state("");
  let watch: ReturnType<typeof setInterval> | undefined;
  // The reply already handled, so turning the toggle on never reads the one on screen.
  let seen = "";

  const key = $derived(replyKey(session.id, session.lastReplyAt, pinnedLine(session.lastReply)));

  onMount(() => {
    void speaker?.available().then((ok) => (supported = ok));
    return () => {
      clearInterval(watch);
      void speaker?.stop();
    };
  });

  $effect(() => {
    const now = key;
    if (!supported || !on || paused || !session.lastReply || now === seen) {
      if (!on || !supported || paused) seen = now;
      return;
    }
    seen = now;
    void hear(now);
  });

  async function hear(asked: string): Promise<void> {
    if (!speaker) return;
    note = "";
    let text = session.lastReply ?? "";
    try {
      const whole = await connection.lastReplies?.fetch(session.id);
      if (whole?.text) text = whole.text;
    } catch {
      // The first line still says something, so it is read.
    }
    if (!on || seen !== asked) return;
    const words = speakable(text);
    if (!words) return;
    try {
      await speaker.speak(asked, words);
    } catch (error) {
      note = `Not read aloud. ${error instanceof Error ? error.message : String(error)}`;
      return;
    }
    follow();
  }

  // A new reply flushes the old one inside the plugin, so one watch serves both.
  function follow(): void {
    speaking = true;
    clearInterval(watch);
    let heard = false;
    let idle = 0;
    watch = setInterval(async () => {
      const phase = await speaker!.phase();
      if (phase === "speaking") heard = true;
      idle = phase === "speaking" ? 0 : idle + 1;
      if (idle >= (heard ? 1 : 4)) end();
    }, 500);
  }

  function end(): void {
    clearInterval(watch);
    speaking = false;
  }

  async function stop(): Promise<void> {
    end();
    await speaker?.stop();
  }

  async function toggle(): Promise<void> {
    on = !on;
    localStorage.setItem(STORE, on ? "on" : "off");
    if (!on) await stop();
  }
</script>

{#if supported}
  <div class="read-aloud">
    <button type="button" class="button quiet" aria-pressed={on} aria-label="Read replies aloud" use:tip={on ? "Reading replies aloud" : "Read replies aloud"} onclick={toggle}>
      <Icon name="speaker" filled={on} /><span>{on ? "Reading aloud" : "Read aloud"}</span>
    </button>
    {#if speaking}
      <button type="button" class="button quiet" aria-label="Stop reading" use:tip={"Stop reading"} onclick={stop}><Icon name="stop" filled /><span>Stop</span></button>
    {/if}
    {#if note}<span class="note" role="status">{note}</span>{/if}
  </div>
{/if}

<style>
  .read-aloud { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 2px 12px 0; }
  .button { gap: 6px; }
  .note { font-size: 13px; color: var(--danger-text); }
</style>
