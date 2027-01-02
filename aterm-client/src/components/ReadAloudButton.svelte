<script lang="ts">
  import { onDestroy } from "svelte";
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import { pauseReading, readAloud, reading, resumeReading, stopReading } from "../lib/voice.svelte";
  import type { TtsRequest } from "../lib/broker";

  // A click reads this aloud, in the ElevenLabs voice where the account has it and in the
  // device's own voice otherwise. No read starts from anywhere else (COI-6398).
  let { id, text, source, subject = "page" }: { id: string; text: () => string; source: TtsRequest["source"]; subject?: "page" | "reply" } = $props();

  // Closing what is being read ends the read, so no voice runs on with nothing to stop it.
  onDestroy(() => {
    if (reading.key === id) stopReading();
  });

  const active = $derived(reading.key === id);
  const view = $derived(reading.view);
  const going = $derived(active && (view.phase === "loading" || view.phase === "playing" || view.phase === "paused"));
  const percent = $derived(view.total > 0 ? Math.min(100, Math.round((view.done / view.total) * 100)) : 0);
  const used = $derived(view.used === 1 ? "1 character" : `${view.used} characters`);
  const showUsed = $derived(active && view.phase !== "idle" && (view.voice === "elevenlabs" || view.used > 0));
</script>

<div class="read" data-phase={active ? view.phase : "idle"}>
  {#if going}
    {#if view.phase === "loading"}
      <span class="state" role="status">Getting the voice ready</span>
    {:else if view.canPause}
      <button type="button" class="button quiet" onclick={view.phase === "paused" ? resumeReading : pauseReading}>{view.phase === "paused" ? "Resume" : "Pause"}</button>
    {/if}
    <button type="button" class="button quiet" aria-label="Stop reading" use:tip={"Stop reading"} onclick={stopReading}><Icon name="stop" filled /><span>Stop</span></button>
    <progress max="100" value={percent} aria-label="Read aloud progress">{percent}%</progress>
    <span class="percent">{percent}%</span>
  {:else}
    <button type="button" class="button quiet" aria-label={`Read this ${subject} aloud`} use:tip={`Read this ${subject} aloud`} onclick={() => void readAloud(id, text(), source)}>
      <Icon name="speaker" /><span>{active && view.phase === "done" ? "Read again" : "Read aloud"}</span>
    </button>
  {/if}
  {#if active && (showUsed || view.note)}
    <p class="line" role="status">
      {#if showUsed}<span>{used} used by ElevenLabs.</span>{/if}
      {#if view.note}<span class="note">{view.note}</span>{/if}
    </p>
  {/if}
</div>

<style>
  .read { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 6px 12px; }
  .button { gap: 6px; }
  progress { flex: 1 1 120px; min-width: 80px; height: 8px; accent-color: var(--brand); }
  .percent { font: 600 12px var(--font-mono); color: var(--ink-soft); }
  .state { font-size: 13px; color: var(--ink-soft); }
  .line { flex-basis: 100%; margin: 0; display: flex; flex-wrap: wrap; gap: 4px 10px; font-size: 13px; color: var(--ink-soft); }
  .note { color: var(--warn-ink, var(--ink-soft)); }
</style>
