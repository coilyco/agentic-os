<script lang="ts">
  import Icon from "./Icon.svelte";
  import { tick, type Snippet } from "svelte";
  import { backCloses } from "../lib/back.svelte";
  import type { PanelTab, SideTab } from "../lib/side-tab";
  import { tip } from "../lib/tip";
  import Vine from "./Vine.svelte";
  import { spotSeed } from "../lib/vine";

  // The right edge's column of buttons. The panel and the names list come out to its
  // left, so no button here ever moves.
  let {
    identity,
    tabs,
    current,
    open,
    onpick,
    onfind,
    onmore,
    actions,
  }: {
    identity: string;
    tabs: PanelTab[];
    current: SideTab;
    /** The panel is on screen, showing `current`. */
    open: boolean;
    /** A view's button or name. The one already showing closes the panel. */
    onpick: (tab: SideTab) => void;
    onfind: () => void;
    onmore: () => void;
    /** Find and More, at the rail's foot. */
    actions: Snippet;
  } = $props();

  let names = $state(false);
  let expander = $state<HTMLButtonElement>();
  let list = $state<HTMLDivElement>();

  function toggleNames(): void {
    names = !names;
    if (names) void tick().then(() => list?.querySelector<HTMLElement>("button")?.focus());
  }

  function choose(run: () => void): void {
    names = false;
    run();
  }

  // Escape puts away the nearest thing: the names, then the panel. Unanswered, it would leave the seat.
  function escape(event: KeyboardEvent): void {
    if (event.key !== "Escape" || event.defaultPrevented || (!names && !open)) return;
    event.preventDefault();
    if (!names) return onpick(current);
    names = false;
    expander?.focus();
  }

  // A tap anywhere else puts the names away.
  $effect(() => {
    if (!names) return;
    const away = (event: PointerEvent) => {
      if (!(event.target as HTMLElement).closest?.(".rail")) names = false;
    };
    document.addEventListener("pointerdown", away);
    return () => document.removeEventListener("pointerdown", away);
  });
</script>

{#snippet badge(tab: PanelTab)}
  {#if tab.badge}<span class="badge" data-live={tab.badge === "live"} aria-hidden="true">{tab.badge === "live" ? "" : tab.badge}</span>{/if}
{/snippet}

<!-- Escape is heard here only because the keys it answers come from controls inside the rail. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<nav class="rail bark" aria-label={`${identity}'s panels`} onkeydown={escape}>
  <!-- The same edge vine the left sidebar stands beside, on the seam with the transcript (COI-5263). With the panel open, its drag handle carries the seam's vine. -->
  {#if !open}<span class="edge" aria-hidden="true"><Vine seed={spotSeed(6)} /></span>{/if}
  <button type="button" class="icon-button expand" bind:this={expander} aria-expanded={names} aria-controls={names ? "rail-names" : undefined} aria-label={names ? "Hide panel names" : "Show panel names"} use:tip={names ? "" : "Panel names"} onclick={toggleNames}>
    <Icon name={names ? "next" : "prev"} />
  </button>
  {#each tabs as each (each.id)}
    <button type="button" class="icon-button view" aria-pressed={open && current === each.id} aria-controls="side-panel" data-rail-current={current === each.id ? "" : undefined} aria-label={each.badge ? `${each.label}, ${each.badge}` : each.label} use:tip={names ? "" : each.label} onclick={() => choose(() => onpick(each.id))}>
      <Icon name={each.id} />{@render badge(each)}
    </button>
  {/each}
  <span class="foot"></span>
  {@render actions()}
  {#if names}
    <div id="rail-names" class="names bark" bind:this={list} role="group" aria-label="Panel names" use:backCloses={() => (names = false)}>
      <p class="heading" aria-hidden="true">Panels</p>
      {#each tabs as each (each.id)}
        <button type="button" aria-current={open && current === each.id ? "true" : undefined} onclick={() => choose(() => onpick(each.id))}>
          <span>{each.label}</span>{#if each.badge}<span class="said">{each.badge}</span>{/if}
        </button>
      {/each}
      <span class="foot"></span>
      <button type="button" onclick={() => choose(onfind)}>Find in output</button>
      <button type="button" onclick={() => choose(onmore)}>More for {identity}</button>
    </div>
  {/if}
</nav>

<style>
  .rail { --ground: var(--frame); position: relative; z-index: 6; flex: none; width: 68px; display: flex; flex-direction: column; align-items: center; gap: 4px; padding: calc(8px + var(--top-clear)) 0 calc(8px + var(--bottom-clear)); background-color: var(--ground); border-left: 1px solid var(--line); }
  .rail > button { flex: none; width: 44px; height: 44px; }
  .edge { position: absolute; left: 0; top: 0; bottom: 0; width: 0; display: flex; pointer-events: none; }
  .view { position: relative; }
  .view[aria-pressed="true"] { color: var(--text); background: var(--selected); box-shadow: inset 0 -3px 0 var(--brand); }
  .foot { margin-top: auto; }
  .badge { position: absolute; top: 2px; right: 2px; min-width: 16px; padding: 0 4px; border-radius: 8px; background: var(--line); color: var(--text); font: 600 11px/16px var(--font-body); }
  .badge[data-live="true"] { min-width: 8px; width: 8px; height: 8px; top: 6px; right: 6px; padding: 0; background: var(--ok); }
  /* Row for row beside the buttons: the same top, the same height and the same gap. */
  .names { position: absolute; top: 0; bottom: 0; right: 100%; box-sizing: border-box; width: 200px; display: flex; flex-direction: column; gap: 4px; padding: calc(8px + var(--top-clear)) 8px calc(8px + var(--bottom-clear)); overflow-y: auto; background-color: var(--frame); border-left: 1px solid var(--line); box-shadow: -8px 0 24px rgb(0 0 0 / 0.4); }
  .heading { flex: none; height: 44px; margin: 0; padding: 0 10px; display: flex; align-items: center; font: 600 13px var(--font-display); letter-spacing: 0.12em; text-transform: uppercase; color: var(--muted); }
  .names button { flex: none; height: 44px; display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 0 10px; border: none; border-radius: 8px; background: transparent; color: var(--text); font: 600 14px var(--font-body); text-align: left; white-space: nowrap; overflow: hidden; }
  .names button:hover { background: var(--hover); }
  .names button[aria-current] { background: var(--selected); box-shadow: inset 3px 0 0 var(--brand); }
  .names button:focus-visible { outline: 2px solid var(--brand); outline-offset: -2px; }
  .said { font-size: 12px; color: var(--text-soft); }
  @media (prefers-reduced-motion: no-preference) {
    .names { animation: names-out 160ms ease-out; }
  }
  @keyframes names-out { from { transform: translateX(16px); opacity: 0; } }
</style>
