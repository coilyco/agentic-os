<script module lang="ts">
  import { getContext, setContext } from "svelte";

  const WAITS = Symbol("vine-waits");
  interface Waits {
    count: number;
  }

  /** Counts the loading vines growing below the caller, so one vine can echo every wait in a view (COI-4104). */
  export function vineWaits(): Waits {
    const waits = $state<Waits>({ count: 0 });
    setContext(WAITS, waits);
    return waits;
  }

  /** One grow, a hold, then a fresh vine, for as long as the wait lasts. */
  const CYCLE_MS = 2600;
</script>

<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { vinePath } from "../lib/vine";

  // An edge vine (COI-3898) and the client's loading signal (COI-4104). Hidden from assistive
  // tech, so the words beside it carry the state. With `growing` it regrows while true and sits
  // still once false. Shapes, sides and the inventory: the aterm-client skill's loading-vine.md.
  let {
    seed,
    sides = "both",
    shape = "edge",
    growing,
    width = 96,
    counted = true,
  }: { seed: number; sides?: "both" | "end" | "start"; shape?: "edge" | "rule" | "sprig"; growing?: boolean; width?: number; counted?: boolean } = $props();

  let host: HTMLSpanElement;
  let length = $state(0);
  let still = $state(false);
  let cycle = $state(0);
  const loading = $derived(growing !== undefined);
  const across = $derived(shape !== "edge");
  const vine = $derived(length ? vinePath(seed, length, sides === "both" ? "both" : "end") : null);
  // Across swaps x and y, so the vine grows from the left and an `end` leaf hangs below the line.
  // `start` turns it the other way, for leaves above a rule or left of an edge.
  const turn = $derived(across ? (sides === "start" ? "matrix(0 -1 1 0 0 24)" : "matrix(0 1 1 0 0 0)") : sides === "start" ? "matrix(-1 0 0 1 24 0)" : undefined);

  onMount(() => {
    // Rounded, so a resize redraws the vine only when it has grown or shrunk a step.
    const read = () => {
      const box = host.getBoundingClientRect();
      // Across rounds down, since a vine past the right edge would scroll the page sideways.
      length = across ? Math.floor(box.width / 24) * 24 : Math.ceil(box.height / 48) * 48;
    };
    read();
    const observer = new ResizeObserver(read);
    observer.observe(host);
    const motion = matchMedia("(prefers-reduced-motion: reduce)");
    const settle = () => (still = motion.matches);
    settle();
    motion.addEventListener("change", settle);
    return () => {
      observer.disconnect();
      motion.removeEventListener("change", settle);
    };
  });

  $effect(() => {
    if (!growing || still) return;
    const timer = setInterval(() => cycle++, CYCLE_MS);
    return () => clearInterval(timer);
  });

  const waits = getContext<Waits | undefined>(WAITS);
  $effect(() => {
    if (!growing || !counted || !waits) return;
    untrack(() => waits.count++);
    return () => untrack(() => waits.count--);
  });

  const delay = (index: number, at: number) => (loading ? Math.round((at / length) * 1400) : Math.min(index * 30, 1200));
</script>

<span class="vine" class:across class:sprig={shape === "sprig"} class:loading class:growing={growing && !still} style:width={shape === "sprig" ? `${width}px` : undefined} style:--cycle={`${CYCLE_MS}ms`} bind:this={host} aria-hidden="true">
  {#if vine}
    {#key cycle}
      <svg width={across ? length : 24} height={across ? 24 : length} viewBox={across ? `0 0 ${length} 24` : `0 0 24 ${length}`} focusable="false">
        <g transform={turn}>
          <path class="stem" d={vine.stem} pathLength="1" />
          {#each vine.tendrils as tendril, index (index)}
            <path class="tendril" d={tendril} />
          {/each}
          {#each vine.leaves as leaf, index (index)}
            <path class="leaf" d={leaf.d} transform={leaf.transform} style={`--delay: ${delay(index, leaf.at)}ms`} />
          {/each}
        </g>
      </svg>
    {/key}
  {/if}
</span>

<style>
  .vine { display: block; position: relative; width: 0; flex: none; align-self: stretch; pointer-events: none; z-index: 2; }
  svg { position: absolute; top: 0; left: -12px; overflow: visible; }
  /* A side vine is drawn up to a step past its box. Clipped, or it makes the page and the seat
     movable by that much (COI-4361). Across rounds down instead, so its leaves are not cut. */
  .vine:not(.across) { overflow-y: clip; }
  .vine.across { width: 100%; height: 0; align-self: auto; }
  .across svg { top: -12px; left: 0; }
  .vine.sprig { height: 24px; max-width: 100%; }
  .sprig svg { top: 0; }
  .stem { fill: none; stroke: var(--vine-stem); stroke-width: 2.4; stroke-linecap: round; }
  .tendril { fill: none; stroke: var(--vine-stem); stroke-width: 1.3; stroke-linecap: round; }
  .leaf { fill: var(--vine-leaf); opacity: 0.9; }
  @media (prefers-reduced-motion: no-preference) {
    .vine:not(.loading) .stem, .growing .stem { stroke-dasharray: 1; stroke-dashoffset: 1; animation: grow 1.6s ease-out forwards; }
    .vine:not(.loading) :is(.leaf, .tendril), .growing :is(.leaf, .tendril) { opacity: 0; animation: bud 600ms ease-out var(--delay, 900ms) forwards; }
    /* The end of each cycle fades the grown vine, so the next one starts from bare ground rather than a cut. */
    .growing svg { animation: cycle var(--cycle) linear forwards; }
  }
  @keyframes grow { to { stroke-dashoffset: 0; } }
  @keyframes bud { to { opacity: 0.9; } }
  @keyframes cycle { 0%, 82% { opacity: 1; } 100% { opacity: 0; } }
  /* The edge vines are desktop only until a phone sample is approved (COI-3898). Width alone
     let a phone held on its side through, so a touch screen shows none at any width. A loading
     vine is a signal rather than an edge, so it shows everywhere (COI-4104). */
  @media (max-width: 720px), (pointer: coarse) {
    .vine:not(.loading) { display: none; }
  }
</style>
