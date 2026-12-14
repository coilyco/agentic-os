<script lang="ts">
  import { fadeInView } from "../lib/motion";
  import { backCloses } from "../lib/back.svelte";
  import { tick } from "svelte";
  import { CHOICES, choiceLabel, choiceShort, type ViewPick } from "../lib/seat-view";
  import { viewChoice } from "../lib/view-choice.svelte";

  // `labelled` is the seat sidebar's row: the glyph, the word View and the pick (COI-4088).
  // `onpicked` takes the focus after a pick, as a phone's sheet goes away to show the new view.
  let { labelled = false, onpicked }: { labelled?: boolean; onpicked?: () => void } = $props();
  const id = $props.id();
  let open = $state(false);
  let button = $state<HTMLButtonElement>();
  let menu = $state<HTMLDivElement>();
  const current = $derived(viewChoice.current);

  // One line, three lines, every line, a line folding back, and a line running past the edge.
  const GLYPHS: Record<ViewPick, string> = {
    focus: "M3 8h10",
    default: "M3 4h10M3 8h10M3 12h6",
    verbose: "M3 3h10M3 5.5h10M3 8h10M3 10.5h10M3 13h7",
    "raw-wrapped": "M2 4h9a2.5 2.5 0 0 1 0 5H6M8 7l-2 2 2 2M2 13h5",
    "raw-unwrapped": "M2 6h12M11 3l3 3-3 3M2 11h6",
  };

  // The dropdown hangs from the button, below it or above when there is more room there,
  // and never past the screen: a phone gets the same menu, narrower (COI-4151).
  const GAP = 4;
  const EDGE = 12;
  const WIDE = 360;
  const NEEDS = 320;
  let place = $state<{ left: number; width: number; top?: number; bottom?: number; room: number }>({ left: EDGE, width: WIDE, top: 0, room: NEEDS });

  function reposition(): void {
    if (!button) return;
    const at = button.getBoundingClientRect();
    const across = document.documentElement.clientWidth;
    const down = window.innerHeight;
    const width = Math.min(WIDE, across - 2 * EDGE);
    const left = Math.max(EDGE, Math.min(at.left, across - EDGE - width));
    const below = down - at.bottom - GAP - EDGE;
    const above = at.top - GAP - EDGE;
    place = below >= NEEDS || below >= above ? { left, width, top: at.bottom + GAP, room: below } : { left, width, bottom: down - at.top + GAP, room: above };
  }

  async function show(): Promise<void> {
    reposition();
    open = true;
    await tick();
    menu?.querySelector<HTMLElement>('[aria-checked="true"]')?.focus();
  }

  function hide(refocus = true): void {
    open = false;
    if (refocus) void tick().then(() => button?.focus());
  }

  function choose(choice: ViewPick): void {
    // The transcript mounts for Focus. The screen is always there, so it is named outright.
    if (choice !== current) fadeInView(choice);
    viewChoice.pick?.(choice);
    if (!onpicked) return hide();
    open = false;
    onpicked();
  }

  // Arrows move between the five, Home and End go to the ends, Escape closes with the
  // view unchanged, and Tab leaves as it would a native select.
  function key(event: KeyboardEvent): void {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      return hide();
    }
    if (event.key === "Tab") return hide(false);
    const items = [...(menu?.querySelectorAll<HTMLElement>('[role="menuitemradio"]:not(:disabled)') ?? [])];
    const at = items.indexOf(document.activeElement as HTMLElement);
    const to = event.key === "ArrowDown" ? (at + 1) % items.length : event.key === "ArrowUp" ? (at - 1 + items.length) % items.length : event.key === "Home" ? 0 : event.key === "End" ? items.length - 1 : -1;
    if (to < 0) return;
    event.preventDefault();
    items[to]?.focus();
  }

  // A tap elsewhere puts it away without a change. A resize or a scroll under it moves it
  // with the button, since focusing an item can itself scroll the sidebar.
  $effect(() => {
    if (!open) return;
    const away = (event: PointerEvent) => {
      const target = event.target as Node;
      if (!menu?.contains(target) && !button?.contains(target)) hide(false);
    };
    const scrolled = (event: Event) => {
      if (!menu?.contains(event.target as Node)) reposition();
    };
    document.addEventListener("pointerdown", away);
    document.addEventListener("scroll", scrolled, true);
    window.addEventListener("resize", reposition);
    return () => {
      document.removeEventListener("pointerdown", away);
      document.removeEventListener("scroll", scrolled, true);
      window.removeEventListener("resize", reposition);
    };
  });
</script>

{#if current}
  <button type="button" class="view" class:labelled bind:this={button} aria-haspopup="menu" aria-expanded={open} aria-controls={open ? `${id}-menu` : undefined} aria-label={`View: ${choiceLabel(current)}. Change the view`} title={`View: ${choiceLabel(current)}`} onclick={() => (open ? hide() : void show())} onkeydown={(event) => { if (open && event.key === "Escape") key(event); }}>
    <svg viewBox="0 0 16 16" width="18" height="18" aria-hidden="true" focusable="false"><path d={GLYPHS[current]} fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>
    {#if labelled}<span class="words">View <span class="pick">{choiceLabel(current)}</span></span>{:else}<span class="short">{choiceShort(current)}</span>{/if}
  </button>
{/if}

{#if open && current}
  <!-- svelte-ignore a11y_interactive_supports_focus -->
  <div id={`${id}-menu`} class="menu" role="menu" aria-label="View" aria-describedby={viewChoice.levels ? undefined : `${id}-why`} use:backCloses={() => hide()} bind:this={menu} onkeydown={key} style:left={`${place.left}px`} style:width={`${place.width}px`} style:top={place.top === undefined ? undefined : `${place.top}px`} style:bottom={place.bottom === undefined ? undefined : `${place.bottom}px`} style:max-height={`${place.room}px`}>
    <!-- Said once above the five, not under each level it rules out (COI-4039). -->
    {#if !viewChoice.levels}<p class="why" id={`${id}-why`}>This host sends no transcript, so only its screen shows.</p>{/if}
    {#each CHOICES as each (each.choice)}
      {@const off = !viewChoice.levels && !each.choice.startsWith("raw")}
      <button type="button" role="menuitemradio" aria-checked={current === each.choice} disabled={off} tabindex={current === each.choice ? 0 : -1} onclick={() => choose(each.choice)}>
        <span class="name">{each.label}</span>
        <span class="detail">{each.detail}</span>
      </button>
    {/each}
  </div>
{/if}

<style>
  /* The size of the phone bar's Send feedback square, everywhere, so a desktop header never wraps for a long name (COI-3757). */
  .view { flex: none; width: 44px; height: 44px; padding: 0; display: inline-flex; flex-direction: column; align-items: center; justify-content: center; gap: 1px; border: 1px solid var(--control-line); border-radius: 8px; background: transparent; color: var(--text-soft); white-space: nowrap; }
  .view:hover { border-color: var(--brand); }
  .view.labelled { width: auto; padding: 0 14px 0 10px; flex-direction: row; gap: 8px; color: var(--text); }
  .words { font: 600 13px var(--font-body); }
  .pick { font-weight: 400; color: var(--text-soft); }
  .short { font: 600 9.5px/1 var(--font-body); letter-spacing: -0.01em; }
  .view:focus-visible, [role="menuitemradio"]:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  /* Fixed to the window and placed from the button's own box, so no scrolling sidebar clips it. */
  .menu { position: fixed; z-index: 50; box-sizing: border-box; overflow-y: auto; overscroll-behavior: contain; display: flex; flex-direction: column; gap: 2px; padding: 4px; border-radius: 10px; border: 1px solid var(--control-line); background: var(--raised); box-shadow: 0 8px 24px rgb(0 0 0 / 0.4); color: var(--text); }
  [role="menuitemradio"] { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; flex: none; min-height: 52px; padding: 8px 12px; border: none; border-radius: 8px; background: transparent; color: var(--text); text-align: left; }
  [role="menuitemradio"]:hover:not(:disabled) { background: color-mix(in srgb, var(--brand) 10%, transparent); }
  [role="menuitemradio"][aria-checked="true"] { background: color-mix(in srgb, var(--brand) 22%, var(--surface)); box-shadow: inset 3px 0 0 var(--brand); }
  .name { font: 600 15px var(--font-body); }
  .detail { font-size: 13px; line-height: 1.35; color: var(--muted); }
  .why { margin: 4px 8px 6px; font-size: 14px; color: var(--text-soft); }
  [role="menuitemradio"]:disabled { opacity: 0.55; cursor: not-allowed; }
  .menu { transform-origin: top; animation: pop-in 150ms var(--ease-arrive); }
</style>
