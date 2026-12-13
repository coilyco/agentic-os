<script lang="ts">
  import { canopy, coil } from "../lib/theme.svelte";

  // foot: a menu's last line. hero: the top of the seat overview. screen: the logo screen.
  // paired: coilyco's mark beside Treehouse's, which only Settings shows (COI-4717).
  let { size = "foot", inline = false, paired = false }: { size?: "foot" | "hero" | "screen"; inline?: boolean; paired?: boolean } = $props();
</script>

<!-- The mark then the words, and on a home screen the largest thing there (COI-3740). -->
<svelte:element this={inline ? "span" : "p"} class="by" data-size={size}>
  <span class="marks">{#if paired}<img class="coil" src={coil()} alt="" />{/if}<img class="canopy" src={canopy()} alt="" /></span>
  <span class="words">{paired ? "Treehouse by coilyco" : "Treehouse"}</span>
</svelte:element>

<style>
  .by { display: flex; align-items: center; flex-wrap: wrap; margin: 0; }
  .marks { display: flex; align-items: center; flex: none; }
  img { display: block; flex: none; }
  .words { font-family: var(--font-display); font-weight: 600; line-height: 1.05; color: var(--text); }

  .by[data-size="foot"] { gap: 8px; margin: 14px 2px 0; }
  .by[data-size="foot"] .marks { gap: 4px; }
  .by[data-size="foot"] img { width: 18px; height: 18px; }
  .by[data-size="foot"] .words { font-family: var(--font-body); font-weight: 400; font-size: 12px; color: var(--muted); }

  /* Wraps under the marks at a phone's width, one line beside them on a desktop. */
  .by[data-size="hero"] { gap: 10px 16px; }
  /* The export pads each mark by 21.7% of its box, pulled back so the glyph starts where the words do. */
  .by[data-size="hero"] .marks { gap: 8px; margin-left: calc(-0.217 * clamp(48px, 13vw, 64px)); }
  .by[data-size="hero"] img { width: clamp(48px, 13vw, 64px); height: auto; }
  .by[data-size="hero"] .words { font-size: clamp(26px, 8.4vw, 46px); }

  .by[data-size="screen"] { flex-direction: column; gap: 20px; text-align: center; }
  .by[data-size="screen"] .marks { gap: clamp(12px, 4vw, 24px); }
  .by[data-size="screen"] img { width: clamp(96px, 26vw, 168px); height: auto; }
  .by[data-size="screen"] .words { font-size: clamp(26px, 7.6vw, 60px); }
</style>
