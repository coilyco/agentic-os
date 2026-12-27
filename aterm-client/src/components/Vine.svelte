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
  /** How far a leaf may reach from the line, per shape, inside the spacing beside it. */
  const REACH = { edge: [12.5, 11], rule: [11, 11], sprig: [10, 10] } as const;
</script>

<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { grow } from "../lib/vine";

  // An edge vine and the loading signal, hidden from assistive tech. `growing` regrows while
  // true and sits still once false. Shapes, sides and inventory: the skill's loading-vine.md.
  let {
    seed,
    sides = "both",
    shape = "edge",
    growing,
    width = 96,
    reach,
    counted = true,
  }: { seed: number; sides?: "both" | "end" | "start"; shape?: "edge" | "rule" | "sprig"; growing?: boolean; width?: number; reach?: number; counted?: boolean } = $props();

  let host: HTMLSpanElement;
  let length = $state(0);
  let still = $state(false);
  let cycle = $state(0);
  let grown = $state(false);
  const loading = $derived(growing !== undefined);
  const across = $derived(shape !== "edge");
  const room = $derived(REACH[shape]);
  const vine = $derived(length ? grow({ seed, length, sides, reach: reach ?? room[0], reachStart: reach ?? room[1] }) : null);
  const before = $derived(vine ? vine.reachStart + 3 : 0);
  const thick = $derived(vine ? vine.reachStart + vine.reach + 6 : 0);
  // The vine is grown upright. Across swaps x and y, so it grows from the left and `end` leaves hang below.
  const turn = $derived(across ? "matrix(0 1 1 0 0 0)" : undefined);
  const total = $derived(loading ? 1400 : 1600);
  const time = (at: number) => Math.round(Math.min(1, Math.max(0, at)) * total * 0.85);
  const fill = (shade: number, young: number) =>
    `fill: color-mix(in oklab, color-mix(in oklab, var(--vine-leaf-deep) ${Math.round(shade * 70)}%, var(--vine-leaf)) ${Math.round(100 - young * 100)}%, var(--vine-leaf-new))`;

  onMount(() => {
    // Rounded, so a resize redraws the vine only when it has grown or shrunk a step.
    const read = () => {
      const box = host.getBoundingClientRect();
      // Across rounds down, since a vine past the right edge would scroll the page sideways.
      length = across ? Math.floor(box.width / 24) * 24 : Math.ceil(box.height / 48) * 48;
    };
    // In a task of its own: hundreds of leaves built inside a seat switch lengthen it. A
    // message, not a timer, so a paused clock still draws. The observer fires once on observe.
    const later = new MessageChannel();
    later.port1.onmessage = read;
    const observer = new ResizeObserver(() => later.port2.postMessage(null));
    observer.observe(host);
    const motion = matchMedia("(prefers-reduced-motion: reduce)");
    const settle = () => (still = motion.matches);
    settle();
    motion.addEventListener("change", settle);
    return () => {
      observer.disconnect();
      later.port1.close();
      motion.removeEventListener("change", settle);
    };
  });

  // A finished `forwards` animation is re-applied on every restyle, about 1000 of them
  // across the vines, so an edge vine drops its grow-in once it has played.
  const drawn = $derived(vine !== null);
  $effect(() => {
    if (loading || !drawn) return;
    const timer = setTimeout(() => (grown = true), total + 600);
    return () => clearTimeout(timer);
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
</script>

<span class="vine" class:across class:sprig={shape === "sprig"} class:loading class:grown class:growing={growing && !still} style:width={shape === "sprig" ? `${width}px` : undefined} style:--cycle={`${CYCLE_MS}ms`} bind:this={host} aria-hidden="true">
  {#if vine}
    {#key cycle}
      <svg
        width={across ? length : thick}
        height={across ? thick : length}
        viewBox={across ? `0 ${-before} ${length} ${thick}` : `${-before} 0 ${thick} ${length}`}
        style:left={across ? "0" : `${-before}px`}
        style:top={across ? `${(shape === "sprig" ? 12 : 0) - before}px` : "0"}
        focusable="false"
      >
        <g transform={turn}>
          {#each vine.back as run, index (index)}
            <path class="stem back" d={run.d} pathLength="1" style={`stroke-width: ${run.width}; --delay: ${time(run.from)}ms; --span: ${Math.max(30, time(run.to) - time(run.from))}ms`} />
          {/each}
          {#each vine.stems as run, index (index)}
            <path class="stem" d={run.d} pathLength="1" style={`stroke-width: ${run.width}; --delay: ${time(run.from)}ms; --span: ${Math.max(30, time(run.to) - time(run.from))}ms`} />
          {/each}
          {#each vine.petioles as stalk, index (index)}
            <path class="stalk" d={stalk.d} style={`stroke-width: ${stalk.width}; --delay: ${time(stalk.at)}ms`} />
          {/each}
          {#each vine.tendrils as tendril, index (index)}
            <path class="tendril" d={tendril.d} style={`--delay: ${time(tendril.at) + 80}ms`} />
          {/each}
          {#each vine.leaves as leaf, index (index)}
            <g class="leaf" transform={`translate(${leaf.x} ${leaf.y}) rotate(${leaf.angle})`} style={`--delay: ${time(leaf.at) + 60}ms`}>
              <path d={leaf.d} style={fill(leaf.shade, leaf.young)} />
              {#each leaf.marble as streak, at (at)}
                <path class="marble" d={streak.d} style={`stroke-width: ${streak.width}`} />
              {/each}
              {#if leaf.rib}<path class="rib" d={leaf.rib} style={`opacity: ${leaf.ribOpacity}`} />{/if}
            </g>
          {/each}
          {#each vine.buds as bud, index (index)}
            <ellipse class="bud" cx={bud.cx} cy={bud.cy} rx={bud.rx} ry={bud.ry} transform={`rotate(${bud.angle} ${bud.cx} ${bud.cy})`} style={`--delay: ${total * 0.85 + 120}ms`} />
          {/each}
        </g>
      </svg>
    {/key}
  {/if}
</span>

<style>
  .vine { display: block; position: relative; width: 0; flex: none; align-self: stretch; pointer-events: none; z-index: 2; }
  svg { position: absolute; overflow: visible; }
  /* A side vine is drawn up to a step past its box. Clipped, or it makes the page and the seat
     movable by that much (COI-4361). Across rounds down instead, so its leaves are not cut. */
  .vine:not(.across) { overflow-y: clip; }
  .vine.across { width: 100%; height: 0; align-self: auto; }
  .vine.sprig { height: 24px; max-width: 100%; }
  .stem { fill: none; stroke: var(--vine-stem); stroke-linecap: round; stroke-linejoin: round; }
  .stem.back { opacity: 0.5; }
  .stalk { fill: none; stroke: var(--vine-stem); stroke-linecap: round; }
  .tendril { fill: none; stroke: var(--vine-stem); stroke-width: 0.9; stroke-linecap: round; stroke-linejoin: round; }
  .marble { fill: none; stroke: var(--vine-marble); stroke-linecap: round; opacity: 0.85; }
  .rib { fill: none; stroke: var(--vine-rib); stroke-width: 0.5; stroke-linecap: round; }
  .bud { fill: var(--vine-bud); }
  @media (prefers-reduced-motion: no-preference) {
    .vine:not(.loading):not(.grown) .stem, .growing .stem { stroke-dasharray: 1; stroke-dashoffset: 1; animation: grow var(--span) linear var(--delay) forwards; }
    .vine:not(.loading):not(.grown) :is(.leaf, .stalk, .tendril, .bud), .growing :is(.leaf, .stalk, .tendril, .bud) { opacity: 0; animation: bud 420ms ease-out var(--delay, 900ms) forwards; }
    /* The end of each cycle fades the grown vine, so the next one starts from bare ground rather than a cut. */
    .growing svg { animation: cycle var(--cycle) linear forwards; }
  }
  @keyframes grow { to { stroke-dashoffset: 0; } }
  @keyframes bud { to { opacity: 1; } }
  @keyframes cycle { 0%, 82% { opacity: 1; } 100% { opacity: 0; } }
  /* An edge vine stands on a desktop or a tablet. A phone, upright or on its side, has no
     vertical edge, so its rules carry the vine instead (COI-4129, COI-4130). */
  @media (max-width: 720px), (orientation: landscape) and (max-height: 500px) and (pointer: coarse) {
    .vine:not(.loading):not(.across) { display: none; }
  }
</style>
