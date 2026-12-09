// COI-3481: a text size control for the terminal. A smaller size fits more columns in a
// phone, and the choice is the device's. jsdom has no terminal width or font, so the
// columns asked for, the 44px targets and the cards and banners the control steps aside
// for are dropped. The choice is read from the control and from storage.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const KEY = "aterm.terminal-text-size.v1";
const opener = () => screen.queryByRole("button", { name: "Text size" });
const readout = () => screen.queryByRole("group", { name: "Text size" })?.textContent ?? "";

// The terminal measures its box when its observer fires, and jsdom's box has no width, so
// it counts as narrow and shows the button.
function measureOnObserve(): void {
  // A size change refits on the next frame, and xterm has no renderer to measure here.
  vi.stubGlobal("requestAnimationFrame", () => 0);
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(private fire: () => void) {}
      observe() {
        // The terminal may not be drawn yet, and a late measure is all this needs.
        setTimeout(() => { try { this.fire(); } catch { /* not drawn yet */ } }, 50);
      }
      unobserve() {}
      disconnect() {}
    },
  );
}

async function open() {
  bed = await startBed({ device: "phone" });
  measureOnObserve();
  await bed.openSeat(SEATS.imp);
  return until(opener, "the Text size button");
}

it("the size starts at 14px, and a smaller one is stored for the device", async () => {
  const button = await open();
  expect(button.getAttribute("aria-expanded")).toBe("false");
  fireEvent.click(button);
  const group = await until(() => screen.queryByRole("group", { name: "Text size" }), "the size group");
  expect(group.textContent).toContain("14px");
  const smaller = within(group).getByRole("button", { name: "Smaller text" });
  fireEvent.click(smaller);
  fireEvent.click(smaller);
  await until(() => readout().includes("12px"), "12px");
  expect(localStorage.getItem(KEY)).toBe("12");
});

it("the choice survives a reload, and the terminal comes back at it", async () => {
  const button = await open();
  fireEvent.click(button);
  fireEvent.click(await screen.findByRole("button", { name: "Smaller text" }));
  await until(() => localStorage.getItem(KEY) === "13", "13 stored");
  await bed.reopenSeat(SEATS.imp);
  fireEvent.click(await until(opener, "the Text size button"));
  await until(() => readout().includes("13px"), "13px after the reload");
});

it("a stored size that is not a step is ignored", async () => {
  bed = await startBed({ device: "phone" });
  measureOnObserve();
  localStorage.setItem(KEY, "15");
  await bed.openSeat(SEATS.imp);
  fireEvent.click(await until(opener, "the Text size button"));
  await until(() => readout().includes("14px"), "14px");
});

it("by keyboard: open, step, and Escape closes", async () => {
  const button = await open();
  button.focus();
  fireEvent.click(button);
  await until(() => opener()?.getAttribute("aria-expanded") === "true", "the control to open");
  fireEvent.click(await screen.findByRole("button", { name: "Larger text" }));
  await until(() => readout().includes("16px"), "16px");
  fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape", code: "Escape" });
  await until(() => opener()?.getAttribute("aria-expanded") === "false", "the control to close");
  expect(screen.queryByRole("group", { name: "Text size" })).toBeNull();
});
