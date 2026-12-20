<script lang="ts">
  import { formBlocked } from "../lib/page-forms";

  // Only the frame's own window counts, as for a link it asks to open.
  let { frame, replyBelow = false }: { frame: HTMLIFrameElement | undefined; replyBelow?: boolean } = $props();

  // Held by frame, so another page or a reload starts clean.
  let blocked = $state<HTMLIFrameElement>();

  function reported(event: MessageEvent): void {
    if (frame && event.source === frame.contentWindow && formBlocked(event.data)) blocked = frame;
  }
</script>

<svelte:window onmessage={reported} />

{#if frame && blocked === frame}
  <p role="alert">This page's form cannot send, so nothing was sent.{replyBelow ? " Reply below." : ""}</p>
{/if}

<style>
  p { margin: 0; padding: 10px 12px; border-radius: 8px; color: var(--danger-text); background: var(--danger-fill); }
</style>
