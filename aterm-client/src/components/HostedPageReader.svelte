<script lang="ts">
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import { backCloses } from "../lib/back.svelte";
  import { tick } from "svelte";
  import { app, closeHostedPage, openHostedPage } from "../lib/app.svelte";
  import { PAGE_SANDBOX } from "../lib/treehouse-pages";

  // A page from the Treehouse pages host (COI-3773), framed from its signed URL. Scripts run on an
  // opaque origin and nothing else, and no referrer carries the signed URL out of it.
  const open = $derived(app.hostedPages.open);
  const reloading = $derived(open !== null && app.hostedPages.opening === open.page);
  let dialog = $state<HTMLDivElement>();
  let back = $state<HTMLButtonElement>();
  let returnTo: Element | null = null;

  // Focus moves in on open. On close it returns to the row that opened the page, or to where it was.
  const shown = $derived(open?.page ?? null);
  $effect(() => {
    const page = shown;
    if (page === null) return;
    returnTo = document.activeElement;
    void tick().then(() => back?.focus());
    // After a tick, since the shell behind is inert until the reader is gone.
    return () =>
      void tick().then(() => {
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
      <button type="button" class="button primary" onclick={() => openHostedPage(open.page, { fresh: true })} disabled={reloading}>{reloading ? "Reloading" : "Reload"}</button>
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
  /* The page draws its own ground. White is what an unstyled page expects. */
  iframe { flex: 1; min-height: 0; width: 100%; border: 0; border-radius: 8px; background: #fff; }
  iframe:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  button:disabled { opacity: 0.6; cursor: progress; }
</style>
