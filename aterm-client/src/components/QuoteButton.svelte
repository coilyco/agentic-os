<script lang="ts">
  import { buttonPlace, selectionFrom, type Selected } from "../lib/page-quote";

  // The Quote button over a page's frame (COI-5270, COI-5274). The page reports its own
  // selection, since this side cannot read inside the frame, and only its own window counts.
  let { frame, within, active, onquote }: { frame: HTMLIFrameElement | undefined; within: HTMLElement | undefined; active: boolean; onquote: (text: string) => void } = $props();

  let picked = $state<Selected | null>(null);
  let button = $state<HTMLButtonElement>();
  let place = $state({ left: 0, top: 0 });

  function selecting(event: MessageEvent): void {
    if (!frame || event.source !== frame.contentWindow) return;
    picked = active ? selectionFrom(event.data) : null;
  }

  $effect(() => {
    if (!active) picked = null;
  });

  $effect(() => {
    if (!picked || !frame || !within) return;
    const size = button?.getBoundingClientRect();
    place = buttonPlace(picked.box, frame.getBoundingClientRect(), { width: size?.width || 72, height: size?.height || 40 }, { width: within.clientWidth, height: within.clientHeight });
  });

  function quote(): void {
    if (!picked) return;
    onquote(picked.text);
    picked = null;
    frame?.contentWindow?.postMessage({ treehouse: "clear-selection" }, "*");
  }
</script>

<svelte:window onmessage={selecting} />

{#if picked}
  <!-- Pressing it must not drop the selection or take focus before the quote is read. -->
  <button type="button" class="quote button primary" bind:this={button} style:left="{place.left}px" style:top="{place.top}px" onmousedown={(event) => event.preventDefault()} onclick={quote}>Quote</button>
{/if}

<style>
  .quote { position: absolute; z-index: 2; min-height: 40px; min-width: 64px; justify-content: center; box-shadow: 0 6px 24px var(--shade); }
</style>
