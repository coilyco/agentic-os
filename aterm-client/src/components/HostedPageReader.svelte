<script lang="ts">
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import { backCloses } from "../lib/back.svelte";
  import { tick } from "svelte";
  import { app, closeHostedPage } from "../lib/app.svelte";
  import { IN_APP } from "../lib/build";
  import { reloadHere } from "../lib/reload";
  import { focusComposer } from "../lib/page-ref.svelte";
  import { PAGE_SANDBOX } from "../lib/treehouse-pages";

  // A page from the Treehouse pages host (COI-3773), framed from its signed URL. Scripts run on an
  // opaque origin and nothing else, and no referrer carries the signed URL out of it.
  const open = $derived(app.hostedPages.open);
  const reloading = $derived(open !== null && app.hostedPages.opening === open.page);
  // Published over while it was open, as the page list now says (COI-4800).
  const stale = $derived(open?.updated !== undefined && app.hostedPages.list.some((each) => each.page === open.page && each.updated !== open.updated));
  let menu = $state(false);
  let more = $state<HTMLButtonElement>();
  function reload(): void {
    menu = false;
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
    if (menu) {
      menu = false;
      more?.focus();
    } else closeHostedPage();
  }

  function keys(event: KeyboardEvent): void {
    if (event.key !== "Tab" || !dialog) return;
    const items = [...dialog.querySelectorAll<HTMLElement>("button, iframe")].filter((item) => !item.hasAttribute("disabled"));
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
      <button type="button" class="button primary square" bind:this={back} aria-label="Back" use:tip={"Back"} onclick={closeHostedPage}><Icon name="back" /></button>
      <h2 id="hosted-title">{open.title}</h2>
      <span role="status">
        {#if stale}<button type="button" class="updated" onclick={reload} disabled={reloading}>{reloading ? "Reloading" : "Updated, reload"}</button>{/if}
      </span>
      {#if IN_APP}
        <div class="more">
          <button type="button" class="icon-button" bind:this={more} aria-label="More" aria-haspopup="menu" aria-expanded={menu} onclick={() => (menu = !menu)}><Icon name="more" /></button>
          {#if menu}
            <div class="menu" role="menu" aria-label="Page" use:backCloses={() => (menu = false)}>
              <!-- svelte-ignore a11y_autofocus -->
              <button type="button" role="menuitem" autofocus onclick={reload}>Reload</button>
            </div>
          {/if}
        </div>
      {/if}
    </header>
    {#if app.hostedPages.openError}
      <p class="failure" role="alert">{app.hostedPages.openError}</p>
    {/if}
    {#key open.load}
      <iframe title={open.title} src={open.url} sandbox={PAGE_SANDBOX} referrerpolicy="no-referrer"></iframe>
    {/key}
  </div>
{/if}

<style>
  .reader {
    position: fixed; inset: 0; z-index: 70; display: flex; flex-direction: column; gap: 10px; background: var(--ground); color: var(--text);
    padding: max(var(--top-clear), calc(var(--safe-top) + var(--stamp-row) + 8px)) calc(var(--safe-right) + 12px) calc(var(--bottom-clear) + 8px) calc(var(--safe-left) + 12px);
  }
  header { display: flex; align-items: center; gap: 10px; }
  h2 { flex: 1; min-width: 0; margin: 0; font-family: var(--font-display); font-weight: 600; font-size: 18px; line-height: 1.2; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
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
  .updated:focus-visible, .menu button:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .more { position: relative; }
  .menu { position: absolute; right: 0; top: calc(100% + 4px); z-index: 1; min-width: 160px; padding: 4px; border-radius: 10px; border: 1px solid var(--control-line); background: var(--surface); }
  .menu button { width: 100%; min-height: 44px; padding: 0 12px; border: 0; border-radius: 8px; background: transparent; color: var(--text); font: 14px var(--font-body); text-align: left; }
  .reader { animation: swell-in 200ms var(--ease-arrive); }
  .menu { transform-origin: top right; animation: pop-in 150ms var(--ease-arrive); }
</style>
