<script lang="ts">
  import { app } from "../lib/app.svelte";
  import { SHOW_BUILD_STAMP, stampText } from "../lib/build-stamp";

  // A page reader has no room for a row above its header, and its menu carries this text (COI-6450).
  const reading = $derived(app.pageOpen !== null || app.hostedPages.open !== null);
  const text = $derived(stampText(__ATERM_BUILD__, app.feedbackHost.version, __ATERM_BUILD_TIME__));
</script>

<!-- For screenshots, not for people: hidden from assistive tech, takes no taps, and sits in the row main.ts reserves. -->
{#if SHOW_BUILD_STAMP && !reading}<span class="build-stamp" aria-hidden="true">{text}</span>{/if}

<style>
  .build-stamp {
    position: fixed; z-index: 2001; top: var(--safe-top); left: calc(var(--safe-left) + 4px);
    pointer-events: none; user-select: none; max-width: calc(100vw - 8px); overflow: hidden; white-space: nowrap;
    font: 10px/var(--stamp-row) var(--font-mono); color: var(--muted); opacity: 0.7;
  }
</style>
