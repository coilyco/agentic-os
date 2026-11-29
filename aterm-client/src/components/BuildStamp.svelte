<script lang="ts">
  import { app } from "../lib/app.svelte";
  import { SHOW_BUILD_STAMP, stampText } from "../lib/build-stamp";

  const text = $derived(stampText(__ATERM_BUILD__, app.feedbackHost.version));
</script>

<!-- For screenshots, not for people: hidden from assistive tech, takes no taps, moves nothing. -->
{#if SHOW_BUILD_STAMP}<span class="build-stamp" aria-hidden="true">{text}</span>{/if}

<style>
  .build-stamp {
    position: fixed; z-index: 2001; top: var(--safe-top); left: calc(var(--safe-left) + 4px);
    pointer-events: none; user-select: none; max-width: calc(100vw - 8px); overflow: hidden; white-space: nowrap;
    font: 10px/14px var(--font-mono); color: var(--muted); opacity: 0.7;
  }
</style>
