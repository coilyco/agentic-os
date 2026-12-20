<script lang="ts">
  import UtcText from "./UtcText.svelte";
  import Icon from "./Icon.svelte";
  import When from "./When.svelte";
  import { app, dismissNote } from "../lib/app.svelte";
  import { noteWho } from "../lib/notes";
  import type { Note } from "../lib/protocol";

  // A note stays until it is put away, and shows whole: it is at most 1024 characters, so it is never cut (COI-5213).
  let { note }: { note: Note } = $props();
  const who = $derived(noteWho(note, app.roles));
</script>

<section class="card" aria-label={`Note from ${who}`}>
  <div class="head">
    <p class="who">{who}</p>
    {#if note.at}<When at={note.at} tap />{/if}
    <button type="button" class="icon-button" aria-label={`Dismiss the note from ${who}`} onclick={() => dismissNote(note.id)}><Icon name="close" /></button>
  </div>
  <p class="text"><UtcText text={note.text} at={note.at || undefined} /></p>
</section>

<style>
  .card { display: flex; flex-direction: column; gap: 2px; padding: 2px 2px 12px 14px; border-radius: 10px; border: 1px solid var(--brand); border-left-width: 4px; background: var(--surface); color: var(--text); box-shadow: 0 6px 24px var(--shade); font-family: var(--font-display); animation: edge-in 220ms var(--ease-arrive); }
  p { margin: 0; }
  .head { display: flex; align-items: center; gap: 8px; }
  .who { flex: 1; min-width: 0; font-weight: 600; font-size: 15px; overflow-wrap: anywhere; }
  /* Line breaks the seat wrote stay, and a long word wraps rather than widening the card. */
  .text { margin-right: 12px; font: 400 15px/1.5 var(--font-body); white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
