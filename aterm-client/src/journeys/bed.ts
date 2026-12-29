// The browser-free bed: the real app in jsdom against the mock daemon.
// What it can and cannot check: the aterm-client skill's app-tests reference.
import { createRequire } from "node:module";
import { fireEvent, screen, within } from "@testing-library/dom";
import { IDBFactory } from "fake-indexeddb";
import "fake-indexeddb/auto";
import { vi } from "vitest";
import { startMock, type Mock, type MockOptions } from "../testing/mock-daemon.ts";

export { fireEvent, screen, within };
export type { Mock };

export const SEATS = {
  imp: { id: "frontend-eng-imp-dragonfly", name: "Imp-Dragonfly" },
  beetle: { id: "eng-platform-beetle-ox", name: "Beetle-Ox" },
  griffin: { id: "prod-director-griffin-goose", name: "Griffin-Goose" },
  turtle: { id: "sysadmin-senior-turtle-ox", name: "Turtle-Ox" },
} as const;
export type Seat = (typeof SEATS)[keyof typeof SEATS];

export type Device = "desktop" | "phone";
const SIZES = { desktop: { width: 1440, height: 900, touch: false }, phone: { width: 390, height: 844, touch: true } };
const SEATS_BUTTON = /Seats, starting a seat, hosts and settings/;

declare const jsdom: { reconfigure(options: { url: string }): void };

// Every way out is shut but to this file's own mocks, stopped ones included, so an
// unmounted app's redial meets a closed port. A real daemon may be on the default one.
const allowed = new Set<string>();
const reach = (address: string): string => {
  const url = new URL(address, location.href);
  if (!allowed.has(url.host)) throw new Error(`a test tried to reach ${url.href}`);
  return url.href;
};
// The runtime's own timer, taken before it is wrapped below or a test fakes the clock.
const realTimeout = globalThis.setTimeout.bind(globalThis);
const realClear = globalThis.clearTimeout.bind(globalThis);

// A page the bed leaves still holds timeouts and sockets, which a real page dies with.
// The app redials from them, beside the next test's page (COI-4841).
interface LeftPage {
  timers: ReturnType<typeof realTimeout>[];
  sockets: { removeAllListeners(): void; on(type: string, listener: () => void): void; terminate(): void }[];
}
let page: LeftPage | undefined;
globalThis.setTimeout = ((...args: Parameters<typeof realTimeout>) => {
  const id = realTimeout(...args);
  page?.timers.push(id);
  return id;
}) as unknown as typeof setTimeout;
function endPage(left: LeftPage): void {
  for (const id of left.timers) realClear(id);
  for (const socket of left.sockets) {
    socket.removeAllListeners();
    socket.on("error", () => {});
    socket.terminate();
  }
}

// jsdom's own socket delivers no event, so Node's stands in. It throws an unheard error.
const NodeSocket = createRequire(`${import.meta.dirname}/bed`)("ws").WebSocket as new (url: string, protocols?: string | string[], options?: { origin?: string }) => WebSocket;
class MockOnlySocket extends NodeSocket {
  constructor(address: string | URL, protocols?: string | string[]) {
    // A real daemon refuses a socket with no Origin, as a browser page always sends one.
    const url = reach(String(address));
    super(url, protocols, { origin: new URL(url).origin.replace(/^ws/, "http") });
    this.addEventListener("error", () => {});
    page?.sockets.push(this as unknown as LeftPage["sockets"][number]);
  }
}
const nodeFetch = globalThis.fetch;
vi.stubGlobal("WebSocket", MockOnlySocket);
vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => nodeFetch(reach(input instanceof Request ? input.url : String(input)), init));

/** Answers the queries the app asks: width, height, orientation, pointer and hover. */
function media(device: Device) {
  const { width, height, touch } = SIZES[device];
  const holds = (part: string): boolean => {
    const size = /\((max|min)-(width|height): *(\d+)px\)/.exec(part);
    if (size) {
      const have = size[2] === "width" ? width : height;
      return size[1] === "max" ? have <= Number(size[3]) : have >= Number(size[3]);
    }
    if (part.includes("pointer: coarse")) return touch;
    if (part.includes("hover: hover")) return !touch;
    if (part.includes("orientation: landscape")) return width > height;
    return false;
  };
  return (query: string) => ({ matches: query.split(" and ").every(holds), media: query, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} });
}

/** What jsdom leaves out and the app calls. None of them draws or measures. */
function stubBrowser(device: Device): void {
  vi.stubGlobal("matchMedia", media(device));
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
  HTMLCanvasElement.prototype.getContext = () => null;
  // No layout: a 0-wide box would read every line as wrapped, so wrapping is not tested.
  Object.defineProperty(HTMLTextAreaElement.prototype, "clientWidth", { get: () => 400, configurable: true });
  // jsdom has no modal dialogs: open and close are what a person sees of them.
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute("open", "");
  };
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute("open");
    this.dispatchEvent(new Event("close"));
  };
  // jsdom has no Web Animations: a transition ends as soon as it starts.
  Element.prototype.animate ??= function () {
    return { cancel() {}, finish() {}, set onfinish(done: (() => void) | null) { queueMicrotask(() => done?.()); } } as unknown as Animation;
  };
  // With no layout everything is in view, so what waits to scroll in comes at once.
  globalThis.IntersectionObserver ??= class {
    constructor(private seen: IntersectionObserverCallback) {}
    observe(target: Element) {
      queueMicrotask(() => this.seen([{ isIntersecting: true, target } as IntersectionObserverEntry], this as unknown as IntersectionObserver));
    }
    unobserve() {}
    disconnect() {}
    takeRecords() { return []; }
  } as unknown as typeof IntersectionObserver;
  URL.createObjectURL ??= () => "blob:test";
  URL.revokeObjectURL ??= () => {};
  Element.prototype.scrollIntoView ??= () => {};
  Element.prototype.scrollTo ??= () => {};
}

export interface Bed {
  mock: Mock;
  device: Device;
  /** A second daemon this page may reach, and the address to save for it. */
  another(options?: MockOptions): Promise<{ mock: Mock; address: string }>;
  /** Load the page, and nothing more. */
  load(): Promise<void>;
  /** The host's row, waited for. */
  host(): Promise<HTMLElement>;
  /** A seat as listed, if it is: its tab, or its overview row. */
  entry(seat: Seat): HTMLElement | undefined;
  /** Pick "this Mac" and open a seat, from a freshly loaded page. */
  openSeat(seat: Seat): Promise<void>;
  /** Move to another seat: the sidebar's list, behind a button on a phone. */
  switchSeat(seat: Seat): Promise<void>;
  /** Show the seat list, which a phone keeps behind a button. */
  openList(): Promise<void>;
  /** Open this Mac, unless a reload already did: its row is then inside the fold. */
  pickHost(): Promise<void>;
  /** Start a seat, unfolded by hand, where the hosts and the roles are (COI-4933). */
  unfold(): Promise<void>;
  /** The seats on screen in list order. */
  listed(): string[];
  /** The seat sidebar, opened. */
  sidebar(): Promise<HTMLElement>;
  closeSidebar(): Promise<void>;
  /** The sidebar with More open, where every seat control but Find sits (COI-4717). */
  seatMenu(): Promise<HTMLElement>;
  /** Take one of the five views from the sidebar's View picker, by its name's start. */
  pickView(name: string): Promise<void>;
  /** Reload, then open the seat again: a launch rests on the overview, not on a seat. */
  reopenSeat(seat: Seat): Promise<void>;
  /** Unmount and mount again, keeping what the device stored. */
  reload(): Promise<void>;
  stop(): Promise<void>;
}

/** The message box, as a person types: its value, then the input event that follows. */
export const composer = () => document.querySelector<HTMLTextAreaElement>("#composer-input")!;
export function typeInto(field: HTMLTextAreaElement, value: string): void {
  field.value = value;
  fireEvent.input(field);
}
/** Everything the mock heard typed into the seat. */
/** A Seats page's seat rows, without the Waiting on you card's own (COI-6385). */
export const seatRows = (root: HTMLElement): HTMLElement[] => within(root).queryAllByRole("listitem").filter((row) => !row.closest("[aria-labelledby='waiting-title']"));

export const sentTo = (bed: Bed, seat: Seat = SEATS.imp) => bed.mock.typed(seat.id).join("");

/** Typing, then waiting for the device to hold the words, as a person's pause would. */
export async function typeAndKeep(field: HTMLTextAreaElement, value: string): Promise<void> {
  typeInto(field, value);
  await until(() => (localStorage.getItem("aterm.drafts.v1") ?? "").includes(value) === Boolean(value) || (!value && !(localStorage.getItem("aterm.drafts.v1") ?? "").includes('"text"')), "the device to keep the words");
}

/** One picture, 1x1, enough for the picker to make a chip from. */
export const PIXEL = Uint8Array.from(atob("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="), (c) => c.charCodeAt(0));
/** Puts files in the composer's picker, as a person's choice would. */
export async function attachImage(name: string, bytes: Uint8Array = PIXEL): Promise<void> {
  const input = await until(() => document.querySelector<HTMLInputElement>('form.composer input[type="file"]'), "the file input");
  Object.defineProperty(input, "files", { value: [new File([bytes as BlobPart], name, { type: "image/png" })], configurable: true });
  fireEvent.change(input);
}
/** Puts a file in any file input, as a person's choice would. */
export async function attachFile(input: HTMLInputElement, name: string, bytes: Uint8Array = PIXEL): Promise<void> {
  Object.defineProperty(input, "files", { value: [new File([bytes as BlobPart], name, { type: "image/png" })], configurable: true });
  fireEvent.change(input);
}
/** The Send button, once it takes a tap, pressed. */
export async function pressSend(): Promise<void> {
  fireEvent.click(await until(() => document.querySelector<HTMLButtonElement>("form.composer button.primary:enabled"), "Send"));
}

/** The dialog card a native choice or an ask puts over the terminal. */
/** What the seat's terminal shows, as text. */
export const screenText = () => document.querySelector(".xterm-rows")?.textContent ?? "";
export const card = () => document.querySelector<HTMLElement>("section.card");

/** Taps a waiting question's Open button (COI-5442) and returns its card. A screen dialog
 * has no button, so its card is the one up. */
export async function openCard(): Promise<HTMLElement> {
  const ready = await until(() => screen.queryAllByRole<HTMLButtonElement>("button", { name: /^Open the question from/ })[0] ?? card(), "the Open button or the card");
  if (!(ready instanceof HTMLButtonElement)) return ready;
  fireEvent.click(ready);
  return until(() => document.querySelector<HTMLElement>("[data-card='daemon'] section.card, aside.panel section.card"), "the opened card");
}

// How long a wait lasts unless it says. A bad link lane lengthens it (COI-5890).
let patience = 5000;

/** Waits real time, so the socket can speak, whatever the clock is doing. */
export const pause = (ms: number) => new Promise<void>((resolve) => realTimeout(resolve, ms));

/** Waits until `find` returns something, and returns it. */
export async function until<T>(find: () => T | null | undefined | false, what: string, timeout = patience): Promise<T> {
  for (let spent = 0; ; spent += 20) {
    const found = find();
    if (found) return found;
    if (spent >= timeout) throw new Error(`still waiting for ${what}`);
    await pause(20);
  }
}

const click = (element: Element) => fireEvent.click(element);

// Takes back the app's listeners and intervals, which outlive an unmount.
// .agents/skills/tooling-aterm-client/references/app-tests.md says why.
function recordLeftovers(): () => void {
  const added: [EventTarget, string, EventListenerOrEventListenerObject, boolean | AddEventListenerOptions | undefined][] = [];
  const patched = [window, document].map((target) => {
    const own = Object.hasOwn(target, "addEventListener");
    const add: EventTarget["addEventListener"] = target.addEventListener;
    target.addEventListener = function (this: EventTarget, type: string, listener: EventListenerOrEventListenerObject | null, options?: boolean | AddEventListenerOptions) {
      if (listener) added.push([target, type, listener, options]);
      return add.call(this, type, listener, options);
    };
    return { target, own, add };
  });
  const every = globalThis.setInterval;
  const ticking: ReturnType<typeof setInterval>[] = [];
  globalThis.setInterval = ((...args: Parameters<typeof setInterval>) => {
    const id = every(...args);
    ticking.push(id);
    return id;
  }) as typeof setInterval;
  return () => {
    globalThis.setInterval = every;
    for (const id of ticking) clearInterval(id);
    for (const { target, own, add } of patched) {
      if (own) target.addEventListener = add;
      else delete (target as { addEventListener?: unknown }).addEventListener;
    }
    for (const [target, type, listener, options] of added) target.removeEventListener(type, listener, options);
  };
}

/** Turns opt-in features on as Settings does, then reloads the app (COI-6268). */
export async function enableFeatures(bed: Pick<Bed, "reload">, ...ids: string[]): Promise<void> {
  localStorage.setItem("aterm.features.v1", JSON.stringify(Object.fromEntries(ids.map((id) => [id, true]))));
  await bed.reload();
}

export async function startBed(options: MockOptions & { device?: Device } = {}): Promise<Bed> {
  const { device = "desktop", ...mockOptions } = options;
  const mock = await startMock(mockOptions);
  return buildBed(mock.url, mock, device);
}

/** The same app against a daemon already listening at `url`, with no mock (COI-5890). */
export async function startBedAt(url: string, device: Device = "desktop", waitMs = patience): Promise<Omit<Bed, "mock" | "another">> {
  patience = waitMs;
  return buildBed(url, undefined, device);
}

async function buildBed(url: string, mock: Mock | undefined, device: Device): Promise<Bed> {
  const { host } = new URL(url);
  allowed.add(host);
  jsdom.reconfigure({ url: `${url}/` });
  vi.stubEnv("VITE_ATERM_DAEMON_WS", `ws://${host}/`);
  stubBrowser(device);
  // A device of its own: drafts and sent pictures live here, and outlast a reload.
  vi.stubGlobal("indexedDB", new IDBFactory());
  localStorage.clear();
  sessionStorage.clear();
  // This Mac's seat fold starts open, so other journeys find every seat (COI-5263).
  localStorage.setItem("aterm.seat-folds.v1", JSON.stringify(["local"]));
  // Seats lists pinned seats until a person asks for all, so journeys ask (COI-6385).
  localStorage.setItem("aterm.overview-all.v1", "1");
  let leave: (() => Promise<void>) | undefined;
  const others: Mock[] = [];

  async function load(): Promise<void> {
    await leave?.();
    const release = recordLeftovers();
    const mine: LeftPage = (page = { timers: [], sockets: [] });
    vi.resetModules();
    const { mount, unmount } = await import("svelte");
    const { default: App } = await import("../App.svelte");
    const target = document.body.appendChild(document.createElement("div"));
    const app = mount(App, { target });
    leave = async () => {
      await unmount(app);
      release();
      target.remove();
      endPage(mine);
      if (page === mine) page = undefined;
    };
  }

  const seatEntry = (name: string) =>
    // Another machine's rows carry names too, and `openSeat` means the attached one's.
    screen.queryAllByRole("tab", { name: new RegExp(name) }).filter((tab) => !tab.id.startsWith("tab-remote-"))[0] ??
    [...document.querySelectorAll<HTMLElement>("[data-seat] button, button[data-seat]")].find((row) => row.textContent?.includes(name));
  const toggle = () => document.querySelector<HTMLElement>("#side-toggle")!;

  const bed: Bed = {
    mock: mock as Mock,
    device,
    async another(more) {
      const second = await startMock({ ...more });
      others.push(second);
      const { host: there } = new URL(second.url);
      allowed.add(there);
      const address = `ws://${there}/`;
      // Its machine's accordion is open too, as this Mac's is (COI-5263).
      localStorage.setItem("aterm.seat-folds.v1", JSON.stringify([...JSON.parse(localStorage.getItem("aterm.seat-folds.v1") ?? "[]"), `saved:${address}`]));
      return { mock: second, address };
    },
    async pickHost() {
      const at = await until(() => screen.queryByRole("tab", { name: /^this Mac/ }) ?? document.querySelector<HTMLElement>('[data-seat], [id^="tab-session-"]'), "the host, or its seats");
      if (at.id === "tab-host-local") click(at);
    },
    async openSeat(seat) {
      await load();
      await bed.pickHost();
      click(await until(() => seatEntry(seat.name), `${seat.name} in the list`));
      await until(() => document.querySelector(".xterm"), "the seat's terminal");
    },
    async openList() {
      if (device !== "phone") return;
      const button = await screen.findByRole("button", { name: SEATS_BUTTON });
      if (button.getAttribute("aria-expanded") !== "true") click(button);
    },
    async unfold() {
      // A phone with no seat on screen has the lists as its page, with no button to open.
      if (!screen.queryByRole("button", { name: "Start a seat" })) await bed.openList();
      const fold = await until(() => screen.queryByRole("button", { name: "Start a seat" }), "Start a seat");
      // Open by default is shut first, so the open that holds is the person's own.
      if (fold.getAttribute("aria-expanded") === "true") {
        click(fold);
        await until(() => fold.getAttribute("aria-expanded") === "false", "the fold to shut");
      }
      click(fold);
      await until(() => document.querySelector("#start-body"), "hosts and roles");
    },
    async switchSeat(seat) {
      await bed.openList();
      click((await screen.findAllByRole("tab", { name: new RegExp(seat.name) }))[0]!);
    },
    listed() {
      const tabs = [...document.querySelectorAll('[id^="tab-session-"]')].map((tab) => tab.id.replace("tab-session-", ""));
      return tabs.length ? tabs : [...document.querySelectorAll("[data-seat]")].map((row) => row.getAttribute("data-seat")!);
    },
    async sidebar() {
      // A desktop opens it from the right rail, a phone from its bar.
      const current = document.querySelector<HTMLElement>("[data-rail-current]");
      if (current) {
        if (current.getAttribute("aria-pressed") !== "true") click(current);
      } else if (toggle().getAttribute("aria-expanded") !== "true") click(toggle());
      return until(() => document.querySelector<HTMLElement>("aside.panel"), "the seat sidebar");
    },
    async seatMenu() {
      const panel = document.querySelector<HTMLElement>("nav.rail") ?? (await bed.sidebar());
      const rail = within(panel).queryByRole("button", { name: /^More for / });
      // A desktop has a More button, a phone the rows flat in the view menu.
      const rows = () => (rail ? within(panel).queryByRole("group", { name: /^More for / }) : within(panel).queryByRole("group", { name: / actions$/ }));
      const shown = () => rows()?.querySelector("button") ? rows() : null;
      if (!shown()) click(rail ?? panel.querySelector<HTMLElement>("#side-switch")!);
      return until(shown, "the seat's menu");
    },
    async closeSidebar() {
      if (device === "phone" && toggle().getAttribute("aria-expanded") === "true") click(toggle());
    },
    async pickView(name) {
      const own = await bed.seatMenu();
      click(await until(() => within(own).queryByRole("button", { name: /^View: / }), "the View button"));
      const menu = await until(() => screen.queryByRole("menu", { name: "View" }), "the view menu");
      click(within(menu).getByRole("menuitemradio", { name: new RegExp(`^${name}\\b`) }));
      await bed.closeSidebar();
    },
    async reopenSeat(seat) {
      await load();
      click(await until(() => seatEntry(seat.name), `${seat.name} in the list`));
      await until(() => document.querySelector("#composer-input"), "the composer");
    },
    load,
    reload: load,
    host: () => until(() => screen.queryByRole("tab", { name: /^this Mac/ }), "the host"),
    entry: (seat) => seatEntry(seat.name),
    async stop() {
      // A mirror write still queued would open the next test's fresh database.
      await (await import("../lib/draft-words")).mirrorIdle();
      await leave?.();
      leave = undefined;
      patience = 5000;
      await Promise.all([mock, ...others.splice(0)].flatMap((each) => (each ? [each.stop()] : [])));
    },
  };
  return bed;
}

/** Opens a sidebar tab by the start of its name, through the switch where tabs fold. */
export async function openSideTab(bed: Bed, name: string): Promise<void> {
  const start = new RegExp(`^${name}`);
  const rail = document.querySelector<HTMLElement>("nav.rail");
  if (rail) {
    const button = await until(() => within(rail).queryByRole("button", { name: start }), `${name} on the rail`);
    // A second press on the view that is showing closes the panel.
    if (button.getAttribute("aria-pressed") !== "true") click(button);
    await until(() => document.querySelector("#side-title")?.textContent?.startsWith(name), `the ${name} panel`);
    return;
  }
  const panel = await bed.sidebar();
  const tab = within(panel).queryAllByRole("tab", { name: start })[0];
  if (tab) return void click(tab);
  click(panel.querySelector("#side-switch")!);
  click(await until(() => screen.queryByRole("menuitemradio", { name: start }), `${name} in the side panel's views`));
}
