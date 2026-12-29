<script lang="ts">
  import Icon from "./Icon.svelte";
  import PageReply from "./PageReply.svelte";
  import PageMenu from "./PageMenu.svelte";
  import { tip } from "../lib/tip";
  import { backCloses } from "../lib/back.svelte";
  import { tick } from "svelte";
  import { app, closePage, keptPageAddress, openByPerson, showHost, unlockAgain } from "../lib/app.svelte";
  import { fromText, PAGE_SANDBOX, pageDocument, pageRows } from "../lib/artifact-pages";
  import { bridgedDocument, PageBridge, PageStoreRefused } from "../lib/page-bridge";
  import { openExternal } from "../lib/open-external";
  import { focusComposer } from "../lib/page-ref.svelte";
  import PageFormNotice from "./PageFormNotice.svelte";
  import PageLinks from "./PageLinks.svelte";
  import PageRefs from "./PageRefs.svelte";
  import QuoteButton from "./QuoteButton.svelte";
  import { PAGE_REMOVED } from "../lib/treehouse-pages";
  import ReadAloudButton from "./ReadAloudButton.svelte";
  import { pageText } from "../lib/page-text";
  import { noteScroll, takeScroll } from "../lib/spot.svelte";

  // A page this host keeps opens live, answering through window.treehouse. A
  // claude.ai page shows the source it was published from, with a link out to the real one.
  const page = $derived(app.pageOpen ? app.artifacts[app.pageOpen] : undefined);
  const row = $derived(page ? pageRows([page], app.sessions)[0] : undefined);
  const doc = $derived(!page?.html ? "" : row?.hosted ? bridgedDocument(page.html, { id: page.id, title: row.title }) : pageDocument(page.html));
  const offline = $derived(app.link.state !== "live");
  let frame = $state<HTMLIFrameElement>();
  let refusedLocked = $state(false);
  const locked = $derived(refusedLocked || !app.typing.allowed);
  // Kept while offline, so the box and its draft do not vanish with the socket.
  const reply = $derived.by(() => {
    void app.welcomes;
    return row?.hosted ? app.connection?.pageReply : undefined;
  });

  let replyBox = $state<{ quote(text: string): Promise<void> }>();

  // One bridge per hosted page, so a store read for one page never answers another.
  const bridge = $derived(page && row?.hosted ? bridgeFor(page.id) : null);

  function bridgeFor(id: string): PageBridge {
    const store = () => {
      const channel = app.connection?.pageStore;
      if (offline) throw new PageStoreRefused("offline", "The machine is offline, so the page cannot reach its answers.");
      if (!channel) throw new PageStoreRefused("not_durable", "This machine keeps no answers for pages.");
      return {
        read: (since?: number) => channel.read(id, since),
        write: async (key: string, value: unknown) => {
          try {
            const written = await channel.write(id, key, value);
            refusedLocked = false;
            return written;
          } catch (error) {
            if (error instanceof PageStoreRefused && error.reason === "locked") refusedLocked = true;
            throw error;
          }
        },
      };
    };
    return new PageBridge(() => frame?.contentWindow, store);
  }

  $effect(() => {
    const live = bridge;
    const id = page?.id;
    if (!live || !id) return;
    window.addEventListener("message", live.handle);
    const stop = app.connection?.subscribe((event) => {
      if (event.type === "page_store_changed" && event.id === id) live.changed(event.rev, event.entries);
    });
    return () => {
      window.removeEventListener("message", live.handle);
      stop?.();
    };
  });
  let dialog = $state<HTMLDivElement>();
  let back = $state<HTMLButtonElement>();
  let failed = $state("");
  let menuFailed = $state({ message: "", address: "" });
  const address = $derived(!page || !row ? null : row.hosted ? keptPageAddress(page.id) : row.openable ? page.url : null);
  let returnTo: Element | null = null;

  // Focus moves in when it opens. On close it goes to the message box, else back where it came from.
  $effect(() => {
    if (app.pageOpen === null) return;
    failed = "";
    menuFailed = { message: "", address: "" };
    refusedLocked = false;
    returnTo = document.activeElement;
    void tick().then(() => back?.focus());
    // After a tick, since the shell behind is inert until the reader is gone.
    return () =>
      void tick().then(() => {
        if (app.pageOpen === null && focusComposer()) return;
        if (returnTo instanceof HTMLElement && returnTo.isConnected) returnTo.focus();
      });
  });

  async function openOutside(): Promise<void> {
    if (!page) return;
    const result = await openExternal(page.url);
    failed = result.ok ? "" : result.message;
  }

  // Escape closes from anywhere while it is open, since focus can be out in the browser's own controls.
  function escape(event: KeyboardEvent): void {
    if (event.key !== "Escape" || app.pageOpen === null) return;
    event.preventDefault();
    closePage();
  }

  // The frame says how far it is scrolled, and is told once where to return to.
  function heard(event: MessageEvent): void {
    const data = event.data as { treehouse?: unknown; y?: unknown } | null;
    if (!page || !frame || event.source !== frame.contentWindow || data?.treehouse !== "scroll" || typeof data.y !== "number") return;
    noteScroll(page.id, data.y);
  }

  function framed(): void {
    const y = page ? takeScroll(page.id) : 0;
    if (y > 0) frame?.contentWindow?.postMessage({ treehouse: "scroll-to", y }, "*");
  }

  // The page is gone from `page` once closed, so the seat is read first.
  function openPublisher(session: string): void {
    closePage();
    openByPerson(session);
  }

  function keys(event: KeyboardEvent): void {
    if (event.key !== "Tab" || !dialog) return;
    // The page behind stays out of the tab order while this is open.
    const items = [...dialog.querySelectorAll<HTMLElement>("button, iframe, textarea, [href]")].filter((item) => !item.hasAttribute("disabled"));
    const first = items[0];
    const last = items[items.length - 1];
    if (!first || !last) return;
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  }
</script>

<svelte:window onkeydown={escape} onmessage={heard} />

{#if app.pageOpen !== null}
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div class="reader" use:backCloses={closePage} role="dialog" aria-modal="true" aria-labelledby="reader-title" tabindex="-1" bind:this={dialog} onkeydown={keys}>
    <header>
      <button type="button" class="button square" bind:this={back} aria-label="Back" use:tip={"Back"} onclick={closePage}><Icon name="back" /></button>
      <div class="who">
        <h2 id="reader-title" class="th-heading th-heading--sm">{row?.title ?? "This page is gone"}</h2>
        {#if row}<p class="from">{fromText(row)}</p>{/if}
      </div>
      {#if row?.waiting}<span class="chip">Waiting</span>{/if}
      <!-- The seat that published it, one tap away, on the machine that keeps the page (COI-6385). -->
      {#if page && row && !row.seatEnded}<button type="button" class="button" aria-label={`Open ${row.from}'s seat`} onclick={() => openPublisher(page.session)}>Open seat</button>{/if}
      {#if row}<PageMenu {address} title={row.title} onfail={(message, address) => (menuFailed = { message, address })} />{/if}
    </header>
    {#if page?.html && row}<ReadAloudButton id={`page:${page.id}`} text={() => `${row.title}.\n\n${pageText(page.html ?? "")}`} source="page" />{/if}
    <PageLinks {frame} onfail={(message, address) => (menuFailed = { message, address })} />
    <PageRefs {frame} />
    <PageFormNotice {frame} replyBelow={!!reply} />
    {#if menuFailed.message}
      <p class="warn" role="alert">{menuFailed.message}</p>
      <p class="address"><code>{menuFailed.address}</code></p>
    {/if}

    {#if !page || !row}
      <p class="note" role="status">{PAGE_REMOVED} Go Back to the list.</p>
    {:else if row.hosted}
      {#if offline}
        <p class="warn" role="status">The machine that keeps this page is offline. The page shows, and its answers are back once the machine reconnects.</p>
      {:else if locked}
        <div class="locked" role="status">
          {#if app.brokered}
            <p class="warn">This device is locked, so answers on this page are not saved. Unlock it to answer.</p>
            <button type="button" class="button primary leave" onclick={() => unlockAgain()}>Unlock</button>
          {:else}
            <p class="warn">This device is locked, so answers on this page are not saved. Unlock it on the host page, then answer again.</p>
            <button type="button" class="button primary leave" onclick={() => { closePage(); showHost(); }}>Go to the host page</button>
          {/if}
        </div>
      {:else}
        <p class="note" role="status">Answers on this page are kept on its machine, and {row.from} reads them.{#if row.seatEnded} That seat has ended, and the answers stay with the page.{/if}</p>
      {/if}
      {#if doc}
        <iframe bind:this={frame} title={row.title} sandbox={PAGE_SANDBOX} srcdoc={doc} referrerpolicy="no-referrer" onload={framed}></iframe>
      {:else}
        <p class="warn" role="status">This page came with no source to show.</p>
      {/if}
      <QuoteButton {frame} within={dialog} active={!!reply} onquote={(text) => void replyBox?.quote(text)} />
      {#if reply}
        {#key page.id}
          <PageReply bind:this={replyBox} page={page.id} from={row.from} disabled={offline || locked} send={(text) => reply(page.id, text)} onlocked={() => (refusedLocked = true)} />
        {/key}
      {/if}
    {:else}
      <p class="note" role="status">
        {#if row.answerOnPage}
          This page saves answers on claude.ai, and a copy here cannot. <strong>Answer on the page.</strong> Below is the source {row.from} published it from.
        {:else}
          This is the source {row.from} published this page from.
        {/if}
        {#if row.seatEnded} That seat has ended, so nothing here can reach it.{/if}
        {#if row.openable}
          <a class="out" href={page.url} onclick={(event) => { event.preventDefault(); void openOutside(); }}>Open on claude.ai</a>
        {:else}
          That address is not a claude.ai artifact, so it is not offered here.
        {/if}
      </p>
      {#if failed}
        <p class="warn" role="alert">{failed}</p>
        <p class="address">Copy this address instead: <code>{page.url}</code></p>
      {/if}
      {#if doc}
        <iframe bind:this={frame} title={`${row.title}, a copy of its source`} sandbox={PAGE_SANDBOX} srcdoc={doc} referrerpolicy="no-referrer"></iframe>
      {:else}
        <p class="warn" role="status">This page came with no source to show.</p>
      {/if}
    {/if}
  </div>
{/if}

<style>
  .reader {
    position: fixed; inset: 0; z-index: 70; display: flex; flex-direction: column; gap: 10px; background: var(--ground); color: var(--text);
    padding: max(var(--top-clear), calc(var(--safe-top) + var(--stamp-row) + 8px)) calc(var(--safe-right) + 12px) calc(var(--bottom-clear) + 8px) calc(var(--safe-left) + 12px);
  }
  header { display: flex; align-items: center; gap: 10px; }
  .who { flex: 1; min-width: 0; }
  h2 { overflow-wrap: anywhere; }
  .from { margin: 2px 0 0; font-size: 12px; color: var(--muted); overflow-wrap: anywhere; }
  .leave { min-width: 44px; font-size: 14px; }
  iframe:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .chip { flex: none; padding: 2px 8px; border-radius: 999px; font: 600 11px var(--font-mono); letter-spacing: 0.04em; text-transform: uppercase; color: var(--brand-ink); background: var(--brand); }
  .locked { display: flex; flex-direction: column; align-items: flex-start; gap: 8px; }
  .out { color: var(--brand); text-underline-offset: 3px; white-space: nowrap; }
  .out:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .note { margin: 0; font-size: 13px; color: var(--muted); }
  .warn { margin: 0; font-size: 14px; color: var(--warn-text); }
  .address { margin: 0; font-size: 13px; color: var(--muted); overflow-wrap: anywhere; }
  code { font-family: var(--font-mono); user-select: all; }
  iframe { flex: 1; min-height: 0; width: 100%; border: 1px solid var(--line); border-radius: 10px; background: transparent; }
  .reader { animation: swell-in 200ms var(--ease-arrive); }
</style>
