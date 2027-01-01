<script lang="ts" module>
  /** How long a send runs before the box says why it may be slow. */
  export const SLOW_MS = 5_000;

  // Kept by page, so closing the reader or losing the socket does not eat the words.
  const drafts = new Map<string, string>();
</script>

<script lang="ts">
  import { tick } from "svelte";
  import { PageStoreRefused } from "../lib/page-bridge";
  import type { ReplyReceipt } from "../lib/protocol";
  import { addQuote } from "../lib/page-quote";

  // The reply box under every hosted page. It sits outside the page's frame,
  // so nothing the page runs can type here or send as the person.
  let {
    page,
    from,
    disabled,
    kept = true,
    send,
    onlocked,
  }: {
    page: string;
    from: string;
    disabled: boolean;
    /** The machine keeps what is sent. A published page keeps nothing, so a miss keeps the draft. */
    kept?: boolean;
    send: (text: string) => Promise<ReplyReceipt>;
    onlocked: () => void;
  } = $props();

  // The caller keys this component by page, so `page` is read once.
  // svelte-ignore state_referenced_locally
  let text = $state(drafts.get(page) ?? "");
  let sending = $state(false);
  let status = $state("");
  let failed = $state("");
  const ready = $derived(!disabled && !sending && text.trim() !== "");
  let box = $state<HTMLTextAreaElement>();
  // One line until the person is in it, so the page keeps the height. While focused it grows
  // with what is quoted so the draft reads whole, and past eight rows it scrolls (COI-6450).
  let focused = $state(false);
  const rows = $derived(focused ? Math.min(Math.max(text.split("\n").length, 2), 8) : 1);

  /** Adds a quote under the draft, and puts the caret beneath it to write. */
  export async function quote(selected: string): Promise<void> {
    text = addQuote(text, selected);
    await tick();
    box?.focus();
    box?.setSelectionRange(text.length, text.length);
    if (box) box.scrollTop = box.scrollHeight;
  }

  $effect(() => {
    if (text) drafts.set(page, text);
    else drafts.delete(page);
  });

  async function submit(event?: Event): Promise<void> {
    event?.preventDefault();
    if (!ready) return;
    sending = true;
    status = "";
    failed = "";
    const sent = text;
    // A closed publisher's reply may wait for a seat to open, which must not read as stuck.
    const slow = setTimeout(() => (status = "Still sending. If no seat is up, one is being opened, which can take a few minutes."), SLOW_MS);
    try {
      const { delivered, seat, queued } = await send(sent.trim());
      if (delivered || kept) {
        if (text === sent) text = "";
        if (!delivered) status = "Kept with the page, but no seat got it now.";
        else status = queued ? `Queued for ${seat ?? from}, which has not read it yet.` : `Sent to ${seat ?? from}.`;
      } else failed = "Not sent. The seat that published it has ended and no other seat could take it, so the draft stays here.";
    } catch (error) {
      status = "";
      if (error instanceof PageStoreRefused && error.reason === "locked") onlocked();
      failed = `Not sent. ${error instanceof Error ? error.message : String(error)}`;
    } finally {
      clearTimeout(slow);
      sending = false;
    }
  }

  // Enter alone is a new line, which a phone keyboard needs.
  function keys(event: KeyboardEvent): void {
    if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) void submit(event);
  }
</script>

<form class="reply" onsubmit={submit}>
  <div class="row">
    <textarea class="th-textarea" class:collapsed={!focused} {rows} bind:this={box} bind:value={text} onkeydown={keys} onfocus={() => (focused = true)} onblur={() => (focused = false)} aria-label={`Reply to ${from}`} placeholder={`Reply to ${from}`}></textarea>
    <button type="submit" class="button primary" disabled={!ready}>{sending ? "Sending" : "Send"}</button>
  </div>
  {#if failed}
    <p class="warn" role="alert">{failed}</p>
  {:else if status}
    <p class="note" role="status">{status}</p>
  {/if}
</form>

<style>
  .reply { display: flex; flex-direction: column; gap: 6px; }
  .row { display: flex; align-items: flex-end; gap: 8px; }
  textarea { flex: 1; width: auto; min-width: 0; max-height: 30vh; }
  /* The field's own 96px floor is for the open box, and the collapsed one is a single tap target. */
  textarea.collapsed { min-height: 44px; height: 44px; resize: none; overflow: hidden; }
  button { min-width: 64px; }
  button:disabled { opacity: 0.6; }
  .note { margin: 0; font-size: 13px; color: var(--muted); }
  .warn { margin: 0; font-size: 14px; color: var(--warn-text); }
</style>
