<script lang="ts">
  import { openExternal } from "../lib/open-external";
  import { LINK_GAP_MS, linkFrom } from "../lib/page-links";

  // A link clicked in a page's frame opens outside it (COI-5431). The frame reports the address,
  // and only its own window counts. A refusal is said in words, with the address to copy.
  let { frame, onfail }: { frame: HTMLIFrameElement | undefined; onfail: (message: string, address: string) => void } = $props();

  let last = 0;

  async function linked(event: MessageEvent): Promise<void> {
    if (!frame || event.source !== frame.contentWindow) return;
    const url = linkFrom(event.data);
    const now = Date.now();
    if (!url || now - last < LINK_GAP_MS) return;
    last = now;
    const result = await openExternal(url);
    onfail(result.ok ? "" : result.message, result.ok ? "" : url);
  }
</script>

<svelte:window onmessage={linked} />
