<script lang="ts">
  import { untrack } from "svelte";
  import { app } from "../lib/app.svelte";
  import { LINK_BATCH, matchingRefs } from "../lib/link-refs";
  import { MAX_REFS, refsFrom, refsReply } from "../lib/page-refs";

  // A tracker ref in a page's frame is drawn as a link with its title and status (COI-6369).
  // The frame posts the words that look like refs. The ones this host's patterns accept go to
  // the daemon's link_resolve, which holds the sign-in, and the answers go back to that
  // frame alone. A locked device or a host with no connector answers nothing, so the page
  // keeps its plain text.
  let { frame }: { frame: HTMLIFrameElement | undefined } = $props();

  // What the frame has asked about, kept so a host that connects or unlocks late still answers.
  let asked = $state<string[]>([]);

  $effect(() => {
    void frame;
    untrack(() => (asked = []));
  });

  function ask(event: MessageEvent): void {
    if (!frame || event.source !== frame.contentWindow) return;
    const refs = refsFrom(event.data);
    if (refs) asked = [...new Set([...asked, ...refs])].slice(0, MAX_REFS);
  }

  $effect(() => {
    const channel = app.connection?.links;
    const target = frame;
    if (!channel || !target || !app.typing.allowed) return;
    const refs = matchingRefs(asked, channel.patterns);
    let live = true;
    void (async () => {
      for (let at = 0; at < refs.length && live; at += LINK_BATCH) {
        const links = await channel.resolve(refs.slice(at, at + LINK_BATCH)).catch(() => []);
        const reply = refsReply(links);
        if (live && reply.links.length) target.contentWindow?.postMessage(reply, "*");
      }
    })();
    return () => {
      live = false;
    };
  });
</script>

<svelte:window onmessage={ask} />
