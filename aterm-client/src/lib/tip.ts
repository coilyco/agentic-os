// An icon button's words, on mouse hover and keyboard focus, never on touch (COI-4135).
// The bubble is for the eye only: the button's own accessible name is what is announced.

// A dialog focuses its own button on open, so focus alone does not prove a keyboard.
let typing = false;
if (typeof window !== "undefined") {
  window.addEventListener("keydown", () => (typing = true), true);
  window.addEventListener("pointerdown", () => (typing = false), true);
}

export function tip(node: HTMLElement, words: string) {
  let current = words;
  let bubble: HTMLElement | null = null;

  const hide = () => {
    if (!bubble) return;
    bubble.remove();
    bubble = null;
    window.removeEventListener("scroll", hide, true);
  };
  const show = () => {
    hide();
    if (!current) return;
    bubble = document.createElement("div");
    bubble.className = "tip";
    bubble.setAttribute("aria-hidden", "true");
    bubble.textContent = current;
    document.body.append(bubble);
    const at = node.getBoundingClientRect();
    const own = bubble.getBoundingClientRect();
    const left = at.left + at.width / 2 - own.width / 2;
    const below = at.bottom + 6;
    // A list row asks for its side, so the bubble never covers the next row's name.
    const beside = node.dataset.tipSide === "right" && at.right + 8 + own.width <= window.innerWidth;
    bubble.style.left = `${beside ? at.right + 8 : Math.max(8, Math.min(left, window.innerWidth - own.width - 8))}px`;
    bubble.style.top = beside ? `${at.top}px` : `${below + own.height > window.innerHeight ? at.top - own.height - 6 : below}px`;
    window.addEventListener("scroll", hide, true);
  };

  const events: [string, (event: Event) => void][] = [
    ["pointerenter", (event) => (event as PointerEvent).pointerType !== "touch" && show()],
    ["pointerleave", hide],
    ["pointerdown", hide],
    ["focus", () => typing && show()],
    ["blur", hide],
    ["click", hide],
    ["keydown", (event) => (event as KeyboardEvent).key === "Escape" && hide()],
  ];
  for (const [name, run] of events) node.addEventListener(name, run);

  return {
    update(next: string) {
      current = next;
      if (bubble) show();
    },
    destroy() {
      hide();
      for (const [name, run] of events) node.removeEventListener(name, run);
    },
  };
}
