// Sizes a full-screen sheet to what a phone's keyboard leaves showing (COI-4955).

/** `use:fitsViewport` on the sheet. Off, it clears what it set. */
export function fitsViewport(node: HTMLElement, on: boolean) {
  const view = window.visualViewport;
  const fit = () => {
    if (!on || !view) {
      node.style.top = node.style.height = "";
      return;
    }
    node.style.top = `${view.offsetTop}px`;
    node.style.height = `${view.height}px`;
    // The box being typed in stays above the keys.
    const typing = document.activeElement;
    if (typing instanceof HTMLInputElement && node.contains(typing)) typing.scrollIntoView?.({ block: "nearest" });
  };
  view?.addEventListener("resize", fit);
  view?.addEventListener("scroll", fit);
  fit();
  return {
    update(next: boolean) {
      on = next;
      fit();
    },
    destroy() {
      view?.removeEventListener("resize", fit);
      view?.removeEventListener("scroll", fit);
    },
  };
}
