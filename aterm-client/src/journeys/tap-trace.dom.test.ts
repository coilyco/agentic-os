// COI-3334 and COI-3243 bug 3: the ?taptrace record Kai hands back from her phone. The
// touch events a finger makes are fired by hand here, in the order a phone sends them.
// Dropped: the three-question submit, the Settings switch's reload, and the app's own
// "answer" mark, which the bed's reloaded modules do not hand to a trace started here.
import { afterEach, expect, it } from "vitest";
import type { TraceEvent } from "../lib/tap-trace.ts";
import { card, fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
let stopTrace: (() => void) | null = null;
afterEach(async () => {
  stopTrace?.();
  stopTrace = null;
  await bed.stop();
});

const scope = globalThis as unknown as { jsdom: { reconfigure(options: { url: string }): void }; __tapTrace?: () => TraceEvent[] };
const ask = {
  type: "ask",
  ask: {
    id: "trace-1",
    session: SEATS.imp.id,
    header: "Scope",
    question: "Should the seat list keep its alerts pinned, or put them behind one button?",
    options: [
      { label: "Pinned", description: "Always visible, takes space." },
      { label: "Behind a button", description: "One tap away." },
    ],
    allow_other: true,
    multi: false,
  },
};

// Like bed.openSeat, with the flag in the address. main.ts starts the record, which the
// bed does not run, so it is started here from the module the app just loaded.
async function openTraced(flag: string, saved = false): Promise<void> {
  bed = await startBed({ device: "phone" });
  if (saved) localStorage.setItem("aterm.taptrace.v1", "1");
  scope.jsdom.reconfigure({ url: `${location.origin}/${flag}` });
  const { startTrace } = await import("../lib/tap-trace");
  const off = startTrace(window);
  if (off) {
    const { mount, unmount } = await import("svelte");
    const { default: TapTraceBar } = await import("../components/TapTraceBar.svelte");
    const bar = mount(TapTraceBar, { target: document.body });
    stopTrace = () => {
      void unmount(bar);
      off();
    };
  }
  await bed.openSeat(SEATS.imp);
}
const trace = () => scope.__tapTrace?.() ?? null;
const kinds = (events: TraceEvent[]) => events.map((event) => event.type);

// What a finger sends on a button, in a phone's order.
function tap(element: Element): void {
  for (const type of ["touchstart", "pointerdown", "touchend", "pointerup"]) fireEvent(element, new Event(type, { bubbles: true, cancelable: true }));
  for (const type of ["mousedown", "mouseup"]) fireEvent(element, new MouseEvent(type, { bubbles: true, cancelable: true }));
  fireEvent.click(element);
}

it("with no flag nothing is recorded and no bar shows", async () => {
  await openTraced("");
  bed.mock.push(ask);
  const shown = await until(card, "the card");
  fireEvent.click(within(shown).getByRole("button", { name: /Behind a button/ }));
  await until(() => bed.mock.answers.length === 1, "the answer");
  expect(trace(), "the page offers a record with no flag").toBeNull();
  expect(document.querySelector("[data-taptrace]")).toBeNull();
});

it("one tap on a daemon card's option leaves an ordered record", async () => {
  await openTraced("?taptrace=1");
  bed.mock.push(ask);
  const shown = await until(card, "the card");
  tap(within(shown).getByRole("button", { name: /Behind a button/ }));
  await until(() => bed.mock.answers.length === 1, "the answer");
  await until(() => kinds(trace() ?? []).includes("card-gone"), "the card to leave");
  const events = trace()!;
  // Everything before the card is the walk to the seat. The tap is what follows it.
  const order = kinds(events.slice(events.findIndex((event) => event.type === "card-shown")));
  for (const wanted of ["touchstart", "pointerdown", "touchend", "mousedown", "mouseup", "click", "card-gone"]) {
    expect(order, `no ${wanted} in ${order.join(" ")}`).toContain(wanted);
  }
  expect(order.indexOf("touchstart")).toBeLessThan(order.indexOf("touchend"));
  expect(order.indexOf("mousedown")).toBeLessThan(order.indexOf("click"));
  expect(order.indexOf("click")).toBeLessThan(order.indexOf("card-gone"));
  expect(events.map((event) => event.t), "times go backwards").toEqual([...events.map((event) => event.t)].sort((a, b) => a - b));
  const click = events.find((event) => event.type === "click" && /button\.option/.test(event.target))!;
  expect(click.target).toMatch(/button\.option\[1\]$/);
  expect(click.renderer).toBe("daemon-card");
});

it("the record holds no seat words, address or token, and one tap copies it", async () => {
  let copied = "";
  await openTraced("?taptrace=1");
  Object.defineProperty(navigator, "clipboard", { value: { writeText: async (text: string) => (copied = text) }, configurable: true });
  bed.mock.push(ask);
  tap(within(await until(card, "the card")).getByRole("button", { name: /Behind a button/ }));
  await until(() => bed.mock.answers.length === 1, "the answer");
  fireEvent.click(await screen.findByRole("button", { name: /Copy trace/ }));
  await screen.findByRole("button", { name: "Trace copied" });
  expect(copied).toContain("taptrace v1");
  expect(copied).toMatch(/click \S*button\.option\[1\] @/);
  const host = new URL(bed.mock.url).host;
  for (const banned of ["Behind a button", "Pinned", "alerts pinned", "trace-1", host, "127.0.0.1", "token", "Bearer", SEATS.imp.name, SEATS.imp.id]) {
    expect(copied, `the record holds ${banned}`).not.toContain(banned);
  }
  expect(copied.length).toBeLessThanOrEqual(7000);
});

it("a saved switch records on a phone with no flag in the address", async () => {
  await openTraced("", true);
  bed.mock.push(ask);
  tap(within(await until(card, "the card")).getByRole("button", { name: /Behind a button/ }));
  await until(() => bed.mock.answers.length === 1, "the answer");
  expect(trace()).not.toBeNull();
  await screen.findByRole("button", { name: /Copy trace/ });
});
