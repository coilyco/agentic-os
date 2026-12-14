import { tick } from "svelte";

// Motion CSS cannot express. app.css's reduced-motion rule reaches neither Svelte
// transitions nor `element.animate`, so both ask here.

const EASE_ARRIVE = "cubic-bezier(0.2, 0, 0, 1)";

/** `ms`, or 0 where motion is unwanted or the engine cannot animate. */
export function moveMs(ms: number): number {
  if (typeof Element.prototype.animate !== "function" || typeof matchMedia !== "function") return 0;
  return matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : ms;
}

/** Slides `element` from its old left edge to its new one, its right edge held still. */
export function slideFrom(element: HTMLElement, from: number): void {
  const dx = from - element.getBoundingClientRect().left;
  const duration = moveMs(220);
  if (!duration || !dx) return;
  element.dataset.sliding = "";
  const frame = (px: number) => ({ translate: `${px}px 0`, clipPath: `inset(0 ${px}px 0 0)` });
  const run = element.animate([frame(dx), frame(0)], { duration, easing: EASE_ARRIVE });
  run.onfinish = run.oncancel = () => delete element.dataset.sliding;
}

/** Fades in the seat view a press has just picked: the transcript, or else the screen. */
export function fadeInView(choice: string): void {
  const duration = moveMs(150);
  if (!duration) return;
  void tick().then(() => {
    const incoming = document.querySelector<HTMLElement>(choice === "focus" ? ".transcript-slot .transcript" : ".rawscreen");
    incoming?.animate([{ opacity: 0 }, { opacity: 1 }], { duration, easing: EASE_ARRIVE });
  });
}

/** Fades in what a press adds under `root`, leaving what was already there still. */
export function fadeInNew(root: ParentNode | null | undefined, selector: string): void {
  const duration = moveMs(150);
  if (!root || !duration) return;
  const before = new Set(root.querySelectorAll(selector));
  void tick().then(() => {
    for (const element of root.querySelectorAll<HTMLElement>(selector))
      if (!before.has(element)) element.animate([{ opacity: 0 }, { opacity: 1 }], { duration, easing: EASE_ARRIVE });
  });
}
