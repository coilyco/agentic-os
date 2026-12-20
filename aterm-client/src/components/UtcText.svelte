<script lang="ts">
  import { splitUtc } from "../lib/utc-times.js";

  // A seat's plain words, with each UTC time shown in this device's zone (COI-5514).
  // `at` is when they were written, which a bare `17:00Z` takes its date from. Unset is now.
  let { text, at }: { text: string | null | undefined; at?: number } = $props();
  const parts = $derived(splitUtc(text ?? "", at ?? Date.now()));
</script>

{#each parts as part, index (index)}{#if part.local}<span class="utc" data-local={part.local} title={part.raw}><span class="utc-raw">{part.raw}</span></span>{:else}{part.raw}{/if}{/each}
