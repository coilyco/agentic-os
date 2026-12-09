// The browser-free bed: the real app in jsdom against the mock daemon (COI-4054).
// What it can and cannot check: the aterm-client skill's app-tests reference.
import { createRequire } from "node:module";
import { fireEvent, screen, waitFor, within } from "@testing-library/dom";
import { vi } from "vitest";
import { startMock, type Mock, type MockOptions } from "../../testbed/mock-daemon.ts";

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
// jsdom's own socket delivers no event, so Node's stands in. It throws an unheard error.
const NodeSocket = createRequire(`${import.meta.dirname}/bed`)("ws").WebSocket as typeof WebSocket;
class MockOnlySocket extends NodeSocket {
  constructor(address: string | URL, protocols?: string | string[]) {
    super(reach(String(address)), protocols);
    this.addEventListener("error", () => {});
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
  Element.prototype.scrollIntoView ??= () => {};
  Element.prototype.scrollTo ??= () => {};
}

export interface Bed {
  mock: Mock;
  device: Device;
  /** Pick "this Mac" and open a seat, from a freshly loaded page. */
  openSeat(seat: Seat): Promise<void>;
  /** Move to another seat: the sidebar's list, behind a button on a phone. */
  switchSeat(seat: Seat): Promise<void>;
  /** Show the seat list, which a phone keeps behind a button. */
  openList(): Promise<void>;
  /** The seats on screen in list order. */
  listed(): string[];
  /** The seat sidebar, opened. */
  sidebar(): Promise<HTMLElement>;
  closeSidebar(): Promise<void>;
  /** Unmount and mount again, keeping what the device stored. */
  reload(): Promise<void>;
  stop(): Promise<void>;
}

/** The dialog card a native choice or an ask puts over the terminal. */
export const card = () => document.querySelector<HTMLElement>("section.card");

/** Waits until `find` returns something, and returns it. */
export async function until<T>(find: () => T | null | undefined | false, what: string, timeout = 5000): Promise<T> {
  return waitFor(
    () => {
      const found = find();
      if (!found) throw new Error(`still waiting for ${what}`);
      return found;
    },
    { timeout },
  );
}

const click = (element: Element) => fireEvent.click(element);

export async function startBed(options: MockOptions & { device?: Device } = {}): Promise<Bed> {
  const { device = "desktop", ...mockOptions } = options;
  const mock = await startMock({ ...mockOptions, page: false });
  const { host } = new URL(mock.url);
  allowed.add(host);
  jsdom.reconfigure({ url: `${mock.url}/` });
  vi.stubEnv("VITE_ATERM_DAEMON_WS", `ws://${host}/`);
  stubBrowser(device);
  localStorage.clear();
  sessionStorage.clear();
  let leave: (() => Promise<void>) | undefined;

  async function load(): Promise<void> {
    await leave?.();
    vi.resetModules();
    const { mount, unmount } = await import("svelte");
    const { default: App } = await import("../App.svelte");
    const target = document.body.appendChild(document.createElement("div"));
    const app = mount(App, { target });
    leave = async () => {
      await unmount(app);
      target.remove();
    };
  }

  const seatEntry = (name: string) =>
    screen.queryAllByRole("tab", { name: new RegExp(name) })[0] ??
    [...document.querySelectorAll<HTMLElement>("[data-seat] button, button[data-seat]")].find((row) => row.textContent?.includes(name));
  const toggle = () => document.querySelector<HTMLElement>("#side-toggle")!;

  const bed: Bed = {
    mock,
    device,
    async openSeat(seat) {
      await load();
      click(await screen.findByRole("tab", { name: /this Mac/ }));
      click(await until(() => seatEntry(seat.name), `${seat.name} in the list`));
      await until(() => document.querySelector(".xterm"), "the seat's terminal");
    },
    async openList() {
      if (device === "phone") click(await screen.findByRole("button", { name: SEATS_BUTTON }));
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
      if (toggle().getAttribute("aria-expanded") !== "true") click(toggle());
      return until(() => document.querySelector<HTMLElement>("aside.panel"), "the seat sidebar");
    },
    async closeSidebar() {
      if (device === "phone" && toggle().getAttribute("aria-expanded") === "true") click(toggle());
    },
    reload: load,
    async stop() {
      await leave?.();
      leave = undefined;
      await mock.stop();
    },
  };
  return bed;
}

/** Opens a sidebar tab by the start of its name, through the switch where tabs fold. */
export async function openSideTab(bed: Bed, name: string): Promise<void> {
  const panel = await bed.sidebar();
  const start = new RegExp(`^${name}`);
  const tab = within(panel).queryAllByRole("tab", { name: start })[0];
  if (tab) return void click(tab);
  click(panel.querySelector("#side-switch")!);
  click(await until(() => screen.queryByRole("menuitemradio", { name: start }), `${name} in the side panel's views`));
}
