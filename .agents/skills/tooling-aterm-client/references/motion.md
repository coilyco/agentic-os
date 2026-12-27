# Motion

A control that swaps the UI's shape arrives in motion, and leaves at once unless named below.

## The rule that holds everything else

**Never animate a width or a height around a terminal.** `Terminal.svelte` refits on every size change and tells the host, so each step of the animation resizes the seat and the harness redraws. Change the layout once, then move things with `translate`, `scale` and `opacity`. The standalone properties leave an element's own `transform` alone, which the swipeable toast depends on.

## Where it lives

* **Arrivals** - shared keyframes in `src/app.css` (`fade-in`, `rise-in`, `lift-in`, `drop-in`, `pop-in` and the rest), named by each component's `animation`. A keyframe declared inside a component is renamed by Svelte, so a shared one stays global.
* **The left sidebar** - `slideFrom` in `src/lib/motion.ts` slides from the old edge after the width has changed. On a seat only the column marked `data-slides` moves, so the right rail and panel stay put. Elsewhere the main area moves.
* **The view switch and "show more"** - `fadeInView` and `fadeInNew`, run by the press, so a seat switch or a first load stays still.
* **Exits** - the phone's close sheet (a Svelte `out:` transition) and the panel sheet (`display` with `allow-discrete`). Older engines shut the panel sheet at once.

## Reduced motion

The rule at the end of `app.css` switches off CSS animation and transition, pseudo-elements included. It reaches neither a Svelte transition nor `element.animate`, so both take their duration from `moveMs`.

## Left instant on purpose

The seat switch, the find bars, the phone's question fold, the Start a seat fold, a dismissed page row, the autocomplete list, text size and theme, and the message box growing.
