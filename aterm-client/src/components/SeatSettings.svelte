<script lang="ts">
  import { tick } from "svelte";
  import CloseSeat from "./CloseSeat.svelte";
  import DuplicateSeat from "./DuplicateSeat.svelte";
  import FeedbackEntry from "./FeedbackEntry.svelte";
  import Icon from "./Icon.svelte";
  import PinSeat from "./PinSeat.svelte";
  import PlainTerminal from "./PlainTerminal.svelte";
  import ReloadSeat from "./ReloadSeat.svelte";
  import ResumeSeat from "./ResumeSeat.svelte";
  import SeatInfo from "./SeatInfo.svelte";
  import SeatTimers from "./SeatTimers.svelte";
  import ViewChoice from "./ViewChoice.svelte";
  import { app, closable, needsKaiIds } from "../lib/app.svelte";
  import { backCloses } from "../lib/back.svelte";
  import type { Session } from "../lib/protocol";
  import { focusSidebarButton } from "../lib/seat-sidebar.svelte";
  import { tip } from "../lib/tip";

  // Find and More, in the sidebar's one top row. Everything else about the seat is inside More.
  // A phone closes through the bottom sheet, with Keep under the thumb.
  // `sheet` is the sidebar over the seat, below the split, which a view pick puts away to show the view.
  // There the row has no buttons: the view menu calls `find` and `more`.
  // In the rail the two buttons stack at its foot and More opens to their left, over the panel.
  // `inline` is a phone's view menu: the same rows laid in it, with no second layer.
  let { session, phone, sheet, rail = false, inline = false, findChord = "", onfind, onleave, ondone }: { session: Session; phone: boolean; sheet: boolean; rail?: boolean; inline?: boolean; findChord?: string; onfind?: () => void; onleave: () => void; ondone?: () => void } = $props();
  const needsKai = $derived(needsKaiIds().has(session.id));
  const id = $props.id();
  let open = $state(false);
  let root = $state<HTMLDivElement>();
  let button = $state<HTMLButtonElement>();

  // Another seat starts with its own menu put away.
  const seat = $derived(session.id);
  $effect(() => {
    void seat;
    open = false;
  });

  function hide(refocus = true): void {
    open = false;
    ondone?.();
    if (app.closing === `view:${session.id}`) app.closing = null;
    if (refocus) (button ?? document.getElementById("side-switch"))?.focus();
  }

  export function find(): void {
    hide(false);
    onleave();
    onfind?.();
  }

  export function more(): void {
    open = true;
    void tick().then(() => root?.querySelector<HTMLElement>(".seat-menu button:not(:disabled)")?.focus());
  }

  function picked(): void {
    hide(!sheet);
    if (!sheet) return;
    onleave();
    void tick().then(focusSidebarButton);
  }

  // A question inside the menu answers its own Escape first.
  function key(event: KeyboardEvent): void {
    if (!open || event.key !== "Escape" || event.defaultPrevented) return;
    event.preventDefault();
    hide();
  }

  // Tabbing out puts it away. A button that replaces itself takes focus nowhere, so that stays.
  function left(event: FocusEvent): void {
    const to = event.relatedTarget as Node | null;
    if (open && to && !root?.contains(to)) hide(false);
  }

  $effect(() => {
    if (!open) return;
    const away = (event: PointerEvent) => {
      if (!root?.contains(event.target as Node)) hide(false);
    };
    document.addEventListener("pointerdown", away);
    return () => document.removeEventListener("pointerdown", away);
  });
</script>

{#snippet rows()}
  <ViewChoice labelled onpicked={picked} />
  <PlainTerminal onpicked={picked} />
  <PinSeat {session} />
  <DuplicateSeat {session} />
  <ReloadSeat {session} />
  <ResumeSeat {session} />
  <FeedbackEntry onopen={() => { hide(); onleave(); }} />
  <SeatInfo {session} />
  <SeatTimers {session} />
  {#if phone}
    {#if closable(session, needsKai)}
      <button type="button" class="seat-row close" aria-haspopup="dialog" onclick={() => { hide(false); onleave(); app.closing = `sheet:${session.id}`; }}><Icon name="close" />Close {session.identity}</button>
    {/if}
  {:else}
    <CloseSeat {session} {needsKai} where="view" />
  {/if}
{/snippet}

{#if inline}
  <div class="seat-menu flat" role="group" aria-label={`${session.identity} actions`}>{@render rows()}</div>
{:else}
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div class="settings" class:rail role="group" aria-label={`${session.identity} settings`} bind:this={root} onkeydown={key} onfocusout={left}>
    {#if rail || !sheet}
      <button type="button" class="icon-button" aria-label="Find in output" use:tip={`Find in output (${findChord})`} onclick={find}><Icon name="find" /></button>
      <button type="button" class="icon-button" bind:this={button} aria-label={`More for ${session.identity}`} aria-expanded={open} aria-controls={open ? `${id}-more` : undefined} use:tip={open ? "" : "More"} onclick={() => (open ? hide() : (open = true))}><Icon name="more" filled /></button>
    {/if}
    {#if open}
      <div id={`${id}-more`} class="seat-menu" role="group" aria-label={`More for ${session.identity}`} use:backCloses={() => hide()}>{@render rows()}</div>
    {/if}
  </div>
{/if}

<style>
  .settings { flex: none; align-self: center; display: flex; align-items: center; }
  /* Hangs from the row, inside the sidebar, and scrolls when a short screen cannot hold it. */
  .seat-menu { position: absolute; z-index: 8; top: calc(100% + 4px); right: 8px; box-sizing: border-box; width: min(260px, calc(100% - 16px)); max-height: min(70dvh, 460px); overflow-y: auto; overscroll-behavior: contain; display: flex; flex-direction: column; gap: 2px; padding: 4px; border-radius: 10px; border: 1px solid var(--control-line); background: var(--raised); box-shadow: 0 8px 24px rgb(0 0 0 / 0.4); }
  .seat-menu > :global(*) { flex: none; }
  .settings.rail { position: relative; flex-direction: column; align-items: center; gap: 4px; }
  .rail .seat-menu { top: auto; bottom: 0; right: calc(100% + 16px); width: 260px; max-height: min(80dvh, 520px); }
  /* One shape for every row, whichever component drew it. */
  .seat-menu :global(.seat-row), .seat-menu :global(.view.labelled), .seat-menu :global(.entry) { box-sizing: border-box; width: 100%; height: auto; min-height: 44px; display: flex; flex-direction: row; align-items: center; justify-content: flex-start; gap: 10px; padding: 4px 10px; border: none; border-radius: 8px; background: transparent; color: var(--text); font: 600 13px var(--font-body); text-align: left; white-space: normal; }
  .seat-menu :global(.seat-row:hover:not(:disabled)), .seat-menu :global(.view.labelled:hover), .seat-menu :global(.entry:hover:not([aria-disabled="true"])) { background: color-mix(in srgb, var(--brand) 10%, transparent); }
  .seat-menu :global(.seat-row:focus-visible), .seat-menu :global(.view.labelled:focus-visible), .seat-menu :global(.entry:focus-visible) { outline: 2px solid var(--brand); outline-offset: -2px; }
  .seat-menu :global(.seat-row:disabled) { opacity: 0.45; }
  .seat-menu :global(.seat-row.close) { color: var(--danger-text); }
  .seat-menu :global(.entry .label) { font-size: 13px; }
  .seat-menu :global(.entry svg) { width: 18px; height: 18px; flex: none; }
  .seat-menu :global(.info) { padding: 4px 10px; border: none; border-top: 1px solid var(--line); }
  .seat-menu :global(.info:not(:last-child)) { border-bottom: 1px solid var(--line); }
  .seat-menu :global(.ask) { padding: 6px 10px; }
  .seat-menu :global(.note) { flex: none; padding: 0 10px 6px; }
  .seat-menu { transform-origin: top right; animation: pop-in 150ms var(--ease-arrive); }
  /* Flat in the view menu, which is already the box, so these rows take its type. */
  .seat-menu.flat { position: static; width: auto; max-height: none; overflow: visible; padding: 0; border: none; border-radius: 0; background: transparent; box-shadow: none; animation: none; }
  .seat-menu.flat :global(.seat-row), .seat-menu.flat :global(.view.labelled), .seat-menu.flat :global(.entry) { padding: 4px 12px; font: 600 15px var(--font-display); }
  .seat-menu.flat :global(.entry .label) { font-size: 15px; }
</style>
