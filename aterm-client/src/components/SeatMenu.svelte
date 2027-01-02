<script lang="ts">
  import Icon from "./Icon.svelte";
  import { backCloses } from "../lib/back.svelte";
  import { tick } from "svelte";
  import { app, closable, closeSeatNow, duplicable, duplicateHeld, duplicateSeatNow, needsKaiIds, pinnedNow, togglePinned } from "../lib/app.svelte";
  import { closeSeatMenu, seatMenu } from "../lib/seat-menu.svelte";
  import type { Session } from "../lib/protocol";

  // One menu for every seat row (COI-6560). It acts on the seat by id, so a seat that ended
  // while it was open closes it. Close asks inside the menu, with Keep under the thumb.
  const at = $derived(seatMenu.at);
  const session = $derived(at ? app.sessions.find((each) => each.id === at.id) : undefined);
  let asking = $state(false);
  let wrap = $state<HTMLDivElement>();
  let pos = $state({ left: 0, top: 0 });

  const pinned = $derived(session ? pinnedNow(session) : false);
  const held = $derived(session ? duplicateHeld(session) : null);
  const canDuplicate = $derived(session ? duplicable(session) : false);
  const canClose = $derived(session ? closable(session, needsKaiIds().has(session.id)) : false);

  $effect(() => {
    if (at && !session) closeSeatMenu(false);
  });

  // Placed at the pointer, then pulled back inside the window once its size is known.
  $effect(() => {
    const place = at;
    if (!place) return;
    asking = false;
    pos = { left: place.x, top: place.y };
    void tick().then(() => {
      const box = wrap?.getBoundingClientRect();
      if (!box) return;
      pos = { left: Math.max(8, Math.min(place.x, window.innerWidth - box.width - 8)), top: Math.max(8, Math.min(place.y, window.innerHeight - box.height - 8)) };
      focusFirst();
    });
  });

  const items = (): HTMLElement[] => [...(wrap?.querySelectorAll<HTMLElement>('[role="menuitem"]:not(:disabled)') ?? [])];
  const focusFirst = (): void => (asking ? wrap?.querySelector<HTMLElement>("[data-keep]") : items()[0])?.focus();

  function keys(event: KeyboardEvent): void {
    const list = asking ? [...(wrap?.querySelectorAll<HTMLElement>("button") ?? [])] : items();
    const now = list.indexOf(document.activeElement as HTMLElement);
    const to = { ArrowDown: now + 1, ArrowUp: now - 1, Home: 0, End: -1 }[event.key];
    if (event.key === "Escape") closeSeatMenu(true);
    else if (event.key === "Tab") return closeSeatMenu(false);
    else if (to !== undefined && list.length) list.at(to % list.length)?.focus();
    else return;
    event.preventDefault();
    event.stopPropagation();
  }

  // A tap outside ends it. WebKit does not focus a tapped button, so this is not focusout.
  function outside(event: Event): void {
    if (at && !wrap?.contains(event.target as Node)) closeSeatMenu(false);
  }

  // The seat and the open callback are taken before the menu closes, which clears both.
  function run(action: (seat: Session) => void): void {
    const seat = session;
    closeSeatMenu(false);
    if (seat) action(seat);
  }

  async function ask(): Promise<void> {
    asking = true;
    await tick();
    focusFirst();
  }
</script>

<svelte:window onpointerdown={outside} onblur={() => closeSeatMenu(false)} onresize={() => closeSeatMenu(false)} />

{#if at && session}
  <div class="menu" role="menu" tabindex="-1" aria-label={`${session.identity} actions`} bind:this={wrap} style:left={`${pos.left}px`} style:top={`${pos.top}px`} use:backCloses={() => closeSeatMenu(false)} onkeydown={keys} oncontextmenu={(event) => event.preventDefault()}>
    {#if asking}
      <p class="ask" role="none">Close {session.identity}?</p>
      <button type="button" class="danger" onclick={() => run(closeSeatNow)}><Icon name="close" />Close it</button>
      <button type="button" data-keep onclick={() => closeSeatMenu(true)}>Keep</button>
    {:else}
      <button type="button" role="menuitem" onclick={() => { const open = at.open; run(() => open()); }}>Open</button>
      <button type="button" role="menuitem" onclick={() => run(togglePinned)}><Icon name="pin" filled={pinned} />{pinned ? "Unpin" : "Pin to the top"}</button>
      {#if canDuplicate}
        <button type="button" role="menuitem" disabled={held !== null} title={held ?? undefined} onclick={() => run(duplicateSeatNow)}><Icon name="duplicate" />Duplicate</button>
      {/if}
      {#if canClose}
        <button type="button" role="menuitem" class="close" onclick={ask}><Icon name="close" />Close</button>
      {/if}
    {/if}
  </div>
{/if}

<style>
  .menu { position: fixed; z-index: 3000; box-sizing: border-box; min-width: 180px; max-width: calc(100vw - 16px); display: flex; flex-direction: column; gap: 2px; padding: 4px; border-radius: 10px; border: 1px solid var(--control-line); background: var(--raised); box-shadow: 0 8px 24px rgb(0 0 0 / 0.4); animation: pop-in 150ms var(--ease-arrive); }
  .menu button { display: flex; align-items: center; gap: 8px; width: 100%; min-height: 44px; padding: 0 12px; border: 0; border-radius: 8px; background: transparent; color: var(--text); font: 14px var(--font-body); text-align: left; white-space: nowrap; }
  .menu button:hover:not(:disabled) { background: var(--terminal); }
  .menu button:focus-visible { outline: 2px solid var(--brand); outline-offset: -2px; }
  .menu button:disabled { opacity: 0.5; cursor: default; }
  .menu .close:hover:not(:disabled), .menu .danger { color: var(--danger-text); }
  .ask { margin: 0; padding: 8px 12px; font-size: 13px; color: var(--muted); overflow-wrap: anywhere; }
</style>
