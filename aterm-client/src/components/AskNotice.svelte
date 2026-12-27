<script lang="ts">
  import UtcText from "./UtcText.svelte";
  import { app, goToAsk } from "../lib/app.svelte";
  import type { Ask } from "../lib/protocol";

  // A seat's question waiting in the notice stack. It leaves the screen alone.
  // One tap on Open shows the full card (COI-5442).
  let { ask }: { ask: Ask } = $props();
  const who = $derived(app.sessions.find((session) => session.id === ask.session)?.identity ?? "A seat");
  const first = $derived(ask.question.split("\n").find((line) => line.trim()) ?? "");
</script>

<section class="ask-notice" aria-label={`${who} is asking`}>
  <div class="said">
    <p class="who">{who} is asking{#if ask.header}<span class="chip"><UtcText text={ask.header} at={app.askAt[ask.id]} /></span>{/if}</p>
    <p class="line"><UtcText text={first} at={app.askAt[ask.id]} /></p>
  </div>
  <button type="button" class="button primary" aria-label={`Open the question from ${who}`} onclick={() => goToAsk(ask)}>Open</button>
</section>

<style>
  .ask-notice { display: flex; align-items: center; gap: 12px; padding: 16px; border-radius: 12px; border: 1px solid var(--brand); background: var(--surface); color: var(--text); }
  p { margin: 0; }
  .said { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .who { display: flex; align-items: center; gap: 8px; font: 600 18px/1.25 var(--font-display); }
  .chip { padding: 0 8px; border-radius: 999px; border: 1px solid var(--control-line); color: var(--text-soft); font: 600 12px var(--font-body); }
  .line { font-size: 14px; color: var(--text-soft); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
