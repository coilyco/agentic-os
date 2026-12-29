<script lang="ts">
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import { backCloses } from "../lib/back.svelte";
  import { tick, untrack } from "svelte";
  import PageMenu from "./PageMenu.svelte";
  import PageFormNotice from "./PageFormNotice.svelte";
  import PageLinks from "./PageLinks.svelte";
  import PageRefs from "./PageRefs.svelte";
  import HostedPageShare from "./HostedPageShare.svelte";
  import PageReply from "./PageReply.svelte";
  import Unlock from "./Unlock.svelte";
  import QuoteButton from "./QuoteButton.svelte";
  import ReadAloudButton from "./ReadAloudButton.svelte";
  import { app, attachForReply, hostedPageText, closeHostedPage, connectForReply, openSeatOn, publishedPageAddress, replyMachineNear, sendPublishedReply } from "../lib/app.svelte";
  import { publisherOf } from "../lib/page-seat";
  import { IN_APP } from "../lib/build";
  import { reloadHere } from "../lib/reload";
  import { focusComposer } from "../lib/page-ref.svelte";
  import { PAGE_REMOVED, PAGE_SANDBOX } from "../lib/treehouse-pages";

  // A page from the Treehouse pages host, framed from its signed URL. Scripts run on an
  // opaque origin and nothing else, and no referrer carries the signed URL out of it.
  const open = $derived(app.hostedPages.open);
  const reloading = $derived(open !== null && app.hostedPages.opening === open.page);
  // Published over while it was open, as the page list now says.
  const stale = $derived(open?.updated !== undefined && app.hostedPages.list.some((each) => each.page === open.page && each.updated !== open.updated));
  const address = $derived(open ? publishedPageAddress(open.page) : null);
  // The page list names the publishing seat and machine, which a page opened by link may lack.
  const publisher = $derived(publisherOf(open ? app.hostedPages.list.find((each) => each.page === open.page) : undefined, app.hosts));
  function openPublisher(): void {
    const target = publisher;
    if (!target) return;
    closeHostedPage();
    openSeatOn(target.host, target.seat);
  }
  let failed = $state({ message: "", address: "" });
  // The public link panel, opened from the menu. It is the owner's, since the share token is.
  let sharing = $state(false);
  // The seat that published a page is on a machine, which may not be this one. The reply box
  // shows where this machine can type to a seat, and says so when it cannot.
  const reply = $derived.by(() => {
    // The connection lists what it can do only once its welcome arrives.
    void app.welcomes;
    return app.connection?.publishedReply;
  });
  const offline = $derived(app.link.state !== "live");
  // No machine to type through, and the person has none to pick: this one is taken for them.
  $effect(() => {
    if (open === null || open.removed) return;
    void app.connection;
    void app.selectedHostId;
    for (const host of app.hosts) void host.status.kind;
    untrack(() => attachForReply());
  });
  // The Connect button under a reply that has no machine to go through (COI-6366).
  let connecting = $state(false);
  let unanswered = $state(false);
  async function connect(): Promise<void> {
    connecting = true;
    unanswered = false;
    try {
      unanswered = !(await connectForReply());
    } finally {
      connecting = false;
    }
  }
  let refusedLocked = $state(false);
  const locked = $derived(refusedLocked || !app.typing.allowed);
  // The page's words, asked for when it opens. No button shows for a page that has none.
  let words = $state<{ page: string; text: string; truncated: boolean } | null>(null);
  $effect(() => {
    const page = shown;
    words = null;
    if (page === null || app.hostedPages.open?.removed) return;
    void hostedPageText(page).then((got) => {
      if (got && app.hostedPages.open?.page === page) words = { page, ...got };
    });
  });
  let frame = $state<HTMLIFrameElement>();
  let replyBox = $state<{ quote(text: string): Promise<void> }>();
  function reload(): void {
    reloadHere();
    back?.focus();
  }
  let dialog = $state<HTMLDivElement>();
  let back = $state<HTMLButtonElement>();
  let returnTo: Element | null = null;

  // Focus moves in on open. On close it goes to the message box, else the row that opened the page, else where it was.
  const shown = $derived(open?.page ?? null);
  $effect(() => {
    const page = shown;
    if (page === null) return;
    failed = { message: "", address: "" };
    sharing = false;
    refusedLocked = false;
    returnTo = document.activeElement;
    void tick().then(() => back?.focus());
    // After a tick, since the shell behind is inert until the reader is gone.
    return () =>
      void tick().then(() => {
        if (app.hostedPages.open === null && focusComposer()) return;
        const row = document.querySelector<HTMLElement>(`[data-page="${page}"]`);
        if (row) row.focus();
        else if (returnTo instanceof HTMLElement && returnTo.isConnected) returnTo.focus();
      });
  });

  function escape(event: KeyboardEvent): void {
    if (event.key !== "Escape" || open === null) return;
    event.preventDefault();
    closeHostedPage();
  }

  function keys(event: KeyboardEvent): void {
    if (event.key !== "Tab" || !dialog) return;
    const items = [...dialog.querySelectorAll<HTMLElement>("button, iframe, textarea")].filter((item) => !item.hasAttribute("disabled"));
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

<svelte:window onkeydown={escape} />

{#if open}
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div class="reader" use:backCloses={closeHostedPage} role="dialog" aria-modal="true" aria-labelledby="hosted-title" tabindex="-1" bind:this={dialog} onkeydown={keys}>
    <header>
      <button type="button" class="button square" bind:this={back} aria-label="Back" use:tip={"Back"} onclick={closeHostedPage}><Icon name="back" /></button>
      <h2 id="hosted-title" class="th-heading th-heading--sm">{open.title}</h2>
      {#if publisher}<button type="button" class="button" aria-label="Open the seat that published this page" onclick={openPublisher}>Open seat</button>{/if}
      <span role="status">
        {#if stale}<button type="button" class="updated" onclick={reload} disabled={reloading}>{reloading ? "Reloading" : "Updated, reload"}</button>{/if}
      </span>
      <PageMenu {address} title={open.title} reload={IN_APP ? reload : undefined} onshare={app.hostedPages.share.available && !open.removed ? () => (sharing = !sharing) : undefined} onfail={(message, address) => (failed = { message, address })} />
    </header>
    {#if open.removed}
      <p class="note" role="status">{PAGE_REMOVED} Go Back to the list.</p>
    {:else}
      {#if sharing}<HostedPageShare />{/if}
      {#if words && open}
        <ReadAloudButton id={`hosted:${words.page}`} text={() => `${open.title}.\n\n${words?.text ?? ""}`} source="page" />
        {#if words.truncated}<p class="note">This page is longer than the part that is read aloud.</p>{/if}
      {/if}
      <PageLinks {frame} onfail={(message, address) => (failed = { message, address })} />
      <PageRefs {frame} />
      <PageFormNotice {frame} replyBelow={!!reply} />
      {#if app.hostedPages.openError}
        <p class="failure" role="alert">{app.hostedPages.openError}</p>
      {/if}
      {#if failed.message}
        <p class="failure" role="alert">{failed.message} <code>{failed.address}</code></p>
      {/if}
      {#key open.load}
        <iframe bind:this={frame} title={open.title} src={open.url} sandbox={PAGE_SANDBOX} referrerpolicy="no-referrer"></iframe>
      {/key}
      <QuoteButton {frame} within={dialog} active={!!reply} onquote={(text) => void replyBox?.quote(text)} />
      {#snippet connectButton(label: string)}
        <div class="connect">
          <button type="button" class="button primary" disabled={connecting} onclick={() => void connect()}>{connecting ? "Connecting" : label}</button>
          {#if unanswered && !connecting}<p class="note" role="alert">No machine answered. Check that one is on, then try again.</p>{/if}
        </div>
      {/snippet}
      {#if !reply}
        <p class="note" role="status">{app.connection ? "This machine cannot pass a reply to the seat that published this page. Update it, or answer in that seat's chat. Your draft stays here." : replyMachineNear() ? "Connecting to a machine so the reply can go. Your draft stays here." : "No machine is answering, so a reply cannot be sent. Your draft stays here until one does."}</p>
        {@render connectButton(app.connection ? "Try another machine" : "Connect to a machine")}
      {:else if offline}
        <p class="note" role="status">The machine is offline. Your draft stays here, and sending is back once it reconnects.</p>
        {@render connectButton("Reconnect")}
      {:else if locked}
        <p class="note" role="status">This device is locked, so a reply cannot be sent. Unlock it here, and your draft stays.</p>
        <Unlock />
      {:else}
        <p class="note">This page cannot send answers itself. Reply here.</p>
      {/if}
      {#key open.page}
        <PageReply bind:this={replyBox} page={open.page} from="the seat that published it" kept={false} disabled={!reply || offline || locked} send={(text) => sendPublishedReply(open.page, text)} onlocked={() => (refusedLocked = true)} />
      {/key}
    {/if}
  </div>
{/if}

<style>
  .reader {
    position: fixed; inset: 0; z-index: 70; display: flex; flex-direction: column; gap: 10px; background: var(--ground); color: var(--text);
    padding: max(var(--top-clear), calc(var(--safe-top) + var(--stamp-row) + 8px)) calc(var(--safe-right) + 12px) calc(var(--bottom-clear) + 8px) calc(var(--safe-left) + 12px);
  }
  .connect { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
  .connect .note { margin: 0; }
  header { display: flex; align-items: center; gap: 10px; }
  h2 { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .note { margin: 0; font-size: 13px; color: var(--muted); }
  .failure { margin: 0; padding: 10px 12px; border-radius: 8px; color: var(--danger-text); background: var(--danger-fill); }
  /* No fill of our own: a page on the dark scheme draws light text, and the engine paints
     white behind a light page itself (COI-4859). */
  iframe { flex: 1; min-height: 0; width: 100%; border: 0; border-radius: 8px; background: transparent; }
  iframe:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  button:disabled { opacity: 0.6; cursor: progress; }
  /* The chip would squeeze the title to a few letters, so on a narrow screen it drops a row. */
  @media (max-width: 480px) {
    header { flex-wrap: wrap; }
    header [role="status"]:has(button) { order: 1; flex-basis: 100%; display: flex; justify-content: flex-end; }
  }
  .updated { min-height: 36px; padding: 0 12px; border-radius: 999px; border: 1px solid var(--control-line); background: transparent; color: var(--text-soft); font: 13px var(--font-body); white-space: nowrap; }
  .updated:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  code { font-family: var(--font-mono); font-size: 13px; overflow-wrap: anywhere; user-select: all; }
  .reader { animation: swell-in 200ms var(--ease-arrive); }
</style>
