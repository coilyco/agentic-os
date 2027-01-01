<script lang="ts">
  import Icon from "./Icon.svelte";
  import { backCloses } from "../lib/back.svelte";
  import { onDestroy, tick } from "svelte";
  import { openExternal } from "../lib/open-external";
  import { canShare, isLocalAddress, sharePage } from "../lib/page-open";
  import { app } from "../lib/app.svelte";
  import { SHOW_BUILD_STAMP, stampText } from "../lib/build-stamp";

  // The page reader's More menu. The header holds a back button, a one-line title and a
  // status pill, so the full title, who published it, Open seat and the build stamp live here (COI-6450).
  let { address, title, from, onseat, reload, onshare, onfail }: {
    address: string | null;
    title: string;
    /** Who published it, as the row under the title used to say. */
    from?: string;
    /** Opens the seat that published it. Given only while that seat can be opened. */
    onseat?: () => void;
    reload?: () => void;
    /** Opens the public link panel. Given only where the server offers public links. */
    onshare?: () => void;
    /** Why it did not open, with the address to copy. Empty words clear it. */
    onfail: (message: string, address: string) => void;
  } = $props();

  const build = $derived(SHOW_BUILD_STAMP ? stampText(__ATERM_BUILD__, app.feedbackHost.version, __ATERM_BUILD_TIME__) : "");
  const shareable = canShare();
  const share = $derived(shareable && address !== null && !isLocalAddress(address));
  let open = $state(false);
  let more = $state<HTMLButtonElement>();
  let wrap = $state<HTMLDivElement>();
  let copied = $state(false);
  let confirming: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => clearTimeout(confirming));

  function close(back: boolean): void {
    open = false;
    if (back) more?.focus();
  }

  async function openOutside(): Promise<void> {
    const url = address!;
    close(true);
    const result = await openExternal(url);
    onfail(result.ok ? "" : "The browser did not open. The address is below to copy.", url);
  }

  async function copyLink(): Promise<void> {
    const url = address!;
    close(true);
    try {
      await navigator.clipboard.writeText(url);
      onfail("", url);
      copied = true;
      clearTimeout(confirming);
      confirming = setTimeout(() => (copied = false), 2000);
    } catch {
      // Only a secure page may write the clipboard, so the address is shown to copy by hand.
      onfail("The address was not copied. It is below to copy by hand.", url);
    }
  }

  async function shareOut(): Promise<void> {
    const url = address!;
    close(true);
    const result = await sharePage(url, title);
    onfail(result.ok ? "" : result.message, url);
  }

  async function toggle(): Promise<void> {
    open = !open;
    await tick();
    wrap?.querySelector<HTMLElement>('[role="menuitem"]')?.focus();
  }

  function keys(event: KeyboardEvent): void {
    if (!open) return;
    const items = [...(wrap?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])];
    const at = items.indexOf(document.activeElement as HTMLElement);
    const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: -1 }[event.key];
    if (event.key === "Escape") close(true);
    else if (event.key === "Tab") return close(false);
    else if (to !== undefined) items.at(to % items.length)?.focus();
    else return;
    event.preventDefault();
    // The reader closes on Escape too, and this press was the menu's.
    event.stopPropagation();
  }

  // Not focusout: WebKit does not focus a tapped button, so the menu would close under the tap.
  function outside(event: Event): void {
    if (open && !wrap?.contains(event.target as Node)) open = false;
  }
</script>

<!-- A tap in the page's own frame reaches this window only as a blur. -->
<svelte:window onpointerdown={outside} onblur={() => (open = false)} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="more" bind:this={wrap} onkeydown={keys}>
  <button type="button" class="icon-button" bind:this={more} aria-label="More" aria-haspopup="menu" aria-expanded={open} onclick={toggle}><Icon name="more" /></button>
  {#if open}
    <div class="menu" role="menu" aria-label="Page" use:backCloses={() => (open = false)}>
      <p class="info" role="none"><strong>{title}</strong>{#if from}<span>{from}</span>{/if}</p>
      {#if onseat}<button type="button" role="menuitem" onclick={() => { close(true); onseat(); }}>Open seat</button>{/if}
      {#if address !== null}<button type="button" role="menuitem" onclick={openOutside}>Open in browser</button>{/if}
      {#if address !== null}<button type="button" role="menuitem" onclick={copyLink}>Copy link</button>{/if}
      {#if share}<button type="button" role="menuitem" onclick={shareOut}>Share</button>{/if}
      {#if onshare}<button type="button" role="menuitem" onclick={() => { close(true); onshare(); }}>Public link</button>{/if}
      {#if reload}<button type="button" role="menuitem" onclick={() => { close(true); reload(); }}>Reload</button>{/if}
      {#if build}<p class="info stamp" role="none">{build}</p>{/if}
    </div>
  {/if}
  <span class="copied" role="status">{#if copied}Link copied{/if}</span>
</div>

<style>
  .more { position: relative; flex: none; }
  .copied { position: absolute; right: 0; top: calc(100% + 4px); padding: 8px 12px; border-radius: 8px; border: 1px solid var(--control-line); background: var(--surface); color: var(--text); font: 14px var(--font-body); white-space: nowrap; pointer-events: none; }
  .copied:empty { display: none; }
  .menu { position: absolute; right: 0; top: calc(100% + 4px); z-index: 1; min-width: 180px; max-width: min(320px, calc(100vw - 24px)); padding: 4px; border-radius: 10px; border: 1px solid var(--control-line); background: var(--surface); transform-origin: top right; animation: pop-in 150ms var(--ease-arrive); }
  .menu button { width: 100%; min-height: 44px; padding: 0 12px; border: 0; border-radius: 8px; background: transparent; color: var(--text); font: 14px var(--font-body); text-align: left; white-space: nowrap; }
  .info { display: flex; flex-direction: column; gap: 2px; margin: 0; padding: 8px 12px; font: 13px var(--font-body); color: var(--muted); overflow-wrap: anywhere; }
  .info strong { font-size: 14px; color: var(--text); }
  .stamp { font: 10px var(--font-mono); }
  .menu button:hover { background: var(--terminal); }
  .menu button:focus-visible { outline: 2px solid var(--brand); outline-offset: -2px; }
</style>
