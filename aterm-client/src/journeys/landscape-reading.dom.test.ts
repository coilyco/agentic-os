// COI-3341: a phone on its side reads one seat. The chrome folds into a rail, the seat's
// terminal takes the rest, the side panel opens over it, and rotating back restores the
// portrait layout. How many rows fit and where the rail sits are measured on a screen.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, pause, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.useRealTimers();
});

/** A phone that can turn: every media query answers for the size it has now. */
function turnable() {
  let size = { width: 390, height: 844 };
  const asked: { query: string; target: EventTarget; was: boolean }[] = [];
  const holds = (part: string): boolean => {
    const dimension = /\((max|min)-(width|height): *(\d+)px\)/.exec(part);
    if (dimension) {
      const have = dimension[2] === "width" ? size.width : size.height;
      return dimension[1] === "max" ? have <= Number(dimension[3]) : have >= Number(dimension[3]);
    }
    if (part.includes("pointer: coarse")) return true;
    if (part.includes("orientation: landscape")) return size.width > size.height;
    if (part.includes("orientation: portrait")) return size.width <= size.height;
    return false;
  };
  // A comma is "or", as in the toast's "(max-width: 720px), (pointer: coarse)".
  const matches = (query: string) => query.split(",").some((one) => one.split(" and ").every(holds));
  // A real event target, since the app listens through code that wants a real event.
  const media = (query: string) => {
    const target = new EventTarget();
    Object.defineProperty(target, "matches", { get: () => matches(query) });
    Object.defineProperty(target, "media", { value: query });
    // xterm still uses the old listener names.
    Object.assign(target, {
      addListener: (listener: EventListener) => target.addEventListener("change", listener),
      removeListener: (listener: EventListener) => target.removeEventListener("change", listener),
    });
    asked.push({ query, target, was: matches(query) });
    return target;
  };
  return {
    media,
    turn(width: number, height: number) {
      size = { width, height };
      for (const each of asked) {
        const now = matches(each.query);
        if (now === each.was) continue;
        each.was = now;
        const event = new Event("change");
        Object.defineProperty(event, "matches", { value: now });
        each.target.dispatchEvent(event);
      }
    },
  };
}

const rail = () => document.querySelector<HTMLElement>(".sidebar");
const mode = () => rail()?.getAttribute("data-mode");
// The panel stays mounted when put away, and says so; a stylesheet hides it.
const panel = () => document.querySelector<HTMLElement>('aside.panel[data-open="true"]');
const toggle = () => document.querySelector<HTMLElement>("#side-toggle")!;
let phone = turnable();

async function seatOnItsSide(): Promise<void> {
  bed = await startBed({ device: "phone" });
  phone = turnable();
  vi.stubGlobal("matchMedia", phone.media);
  phone.turn(844, 390);
  await bed.openSeat(SEATS.imp);
  await until(() => document.querySelector("#side-toggle"), "the side panel button");
}

it("a seat on its side folds the chrome into a rail and keeps the composer", async () => {
  await seatOnItsSide();
  expect(mode()).toBe("reading");
  // The rail holds two buttons and nothing else: the seat list and the side panel.
  expect(within(rail()!).getAllByRole("button").map((each) => each.id || each.getAttribute("aria-label"))).toHaveLength(2);
  expect(screen.queryByRole("heading", { name: SEATS.imp.name, level: 1 })?.className ?? "", "the name is not shown as a header").toMatch(/visually-hidden|^$/);
  // The seat list and the side panel buttons are all the rail holds.
  expect(document.querySelector("aside.panel")?.getAttribute("data-open")).toBe("false");
  expect(screen.queryByRole("radiogroup", { name: "View" })).toBeNull();
  expect(document.querySelector("#composer-input"), "the composer stays").not.toBeNull();
  expect(document.querySelector<HTMLElement>(".composer")?.getAttribute("data-reading")).toBe("true");
  expect(document.querySelector(".xterm"), "the terminal is there").not.toBeNull();
});

it("the side panel opens over the seat from one button and closes by Escape", async () => {
  await seatOnItsSide();
  expect(panel(), "closed until asked").toBeNull();
  fireEvent.click(toggle());
  const open = await until(panel, "the side panel");
  expect(open.getAttribute("data-reading"), "as an overlay on its side").toBe("true");
  within(open).getByRole("button", { name: /Switch the side panel's view/ });
  fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
  await until(() => !panel(), "the side panel to close");
});

it("an open side panel survives a rotation there and back", async () => {
  await seatOnItsSide();
  fireEvent.click(toggle());
  await until(panel, "the side panel");
  phone.turn(390, 844);
  await until(() => mode() !== "reading", "the portrait layout");
  expect(panel(), "still open in portrait").not.toBeNull();
  phone.turn(844, 390);
  await until(() => mode() === "reading", "the reading layout");
  expect(panel(), "still open on its side again").not.toBeNull();
  expect(panel()!.getAttribute("data-reading")).toBe("true");
});

it("rotating back to portrait restores the seat bar, with the same seat", async () => {
  await seatOnItsSide();
  phone.turn(390, 844);
  await until(() => mode() === "narrow", "the portrait bar");
  const bar = await screen.findByRole("button", { name: /Seats, starting a seat, hosts and settings/ });
  expect(bar.getAttribute("aria-label")).toContain(SEATS.imp.name);
  expect(document.querySelector(".xterm"), "the same seat's terminal").not.toBeNull();
  expect(document.querySelector<HTMLElement>(".composer")?.getAttribute("data-reading")).not.toBe("true");
});

it("the rail's seat button opens the list, and picking a seat puts it away", async () => {
  await seatOnItsSide();
  const seats = within(rail()!).getByRole("button", { name: /Seats, starting a seat, hosts and settings/ });
  fireEvent.click(seats);
  await until(() => seats.getAttribute("aria-expanded") === "true", "the list to open");
  fireEvent.click((await screen.findAllByRole("tab", { name: new RegExp(SEATS.beetle.name) }))[0]!);
  await until(() => seats.getAttribute("aria-expanded") !== "true", "the list to go");
  expect(mode()).toBe("reading");
  expect(seats.getAttribute("aria-label")).toContain(SEATS.beetle.name);
});

it("a seat asking elsewhere is a corner pill, not a full-width row, and goes back in portrait", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] });
  await seatOnItsSide();
  // A seat that asks in the first moments after attach is not announced.
  for (let spent = 0; spent < 2500; spent += 500) {
    await vi.advanceTimersByTimeAsync(500);
    await pause(10);
  }
  bed.mock.push({
    type: "ask",
    ask: { id: "land-1", session: SEATS.beetle.id, header: "Scope", question: "Which scope?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
  });
  const toast = await until(() => document.querySelector<HTMLElement>(".toast"), "the toast", 6000);
  expect(toast.closest(".region")?.getAttribute("data-reading")).toBe("true");
  // One tap still gets to the seat, and one more puts the note away.
  within(toast).getByRole("button", { name: /^Open: / });
  within(toast).getByRole("button", { name: "Dismiss" });
  phone.turn(390, 844);
  await until(() => document.querySelector(".toast")?.closest(".region")?.getAttribute("data-reading") === "false", "the full-width row");
});
