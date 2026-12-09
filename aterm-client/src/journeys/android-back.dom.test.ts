// COI-3736: Android's Back goes up one level, and only the top level closes the app.
// The fake shell acts as Tauri's AppPlugin: a listener, else exit. Popping the page's own
// history is covered by back-to-seats.
import { afterEach, expect, it } from "vitest";
import { card, fireEvent, openSideTab, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
const scope = globalThis as unknown as { __TAURI__?: unknown };
afterEach(async () => {
  delete scope.__TAURI__;
  await bed.stop();
});

const ANDROID = "Mozilla/5.0 (Linux; Android 15; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Mobile Safari/537.36";
const SEATS_BUTTON = /Seats, starting a seat, hosts and settings/;

interface Shell {
  exits: number;
  removed: number[];
  listener: (() => void) | null;
  /** The Back button: the app's listener if it holds one, else Android closes the app. */
  press(): void;
}
let shell: Shell;

function androidApp(): void {
  Object.defineProperty(navigator, "userAgent", { value: ANDROID, configurable: true });
  let next = 0;
  shell = {
    exits: 0,
    removed: [],
    listener: null,
    press() {
      if (shell.listener) shell.listener();
      else shell.exits += 1;
    },
  };
  scope.__TAURI__ = {
    core: {
      invoke: async (command: string, args?: { channelId?: number }) => {
        if (command === "plugin:app|remove_listener") shell.removed.push(args!.channelId!);
        return null;
      },
      addPluginListener: async (plugin: string, event: string, callback: () => void) => {
        if (plugin !== "app" || event !== "back-button") return { unregister: async () => {} };
        shell.listener = callback;
        return { channelId: (next += 7), unregister: async () => void (shell.listener = null) };
      },
    },
  };
}

async function start(options: Parameters<typeof startBed>[0] = {}) {
  bed = await startBed({ device: "phone", ...options });
  androidApp();
  await bed.openSeat(SEATS.imp);
}

// The listener moves on the next turn, as the native call does.
async function back(): Promise<void> {
  await until(() => shell.listener, "the app to hold Back");
  shell.press();
}
const gone = (find: () => unknown, what: string) => until(() => !find(), what);
const seatShows = () => until(() => document.querySelector(".xterm"), "the seat's terminal");
const menu = () => screen.queryByRole("menu", { name: "Side panel views" });

async function atTheTop(): Promise<void> {
  await screen.findByRole("region", { name: "Seats" });
  await until(() => shell.listener === null, "the top level to be Android's");
  expect(shell.exits).toBe(0);
  shell.press();
  expect(shell.exits, "Back at the top closes the app").toBe(1);
}

it("three levels deep, each Back goes up one: the sheet's menu, the sheet, then the seat", async () => {
  await start();
  await openSideTab(bed, "Messages");
  const sheet = document.querySelector<HTMLElement>("aside.panel")!;
  fireEvent.click(sheet.querySelector("#side-switch")!);
  await until(menu, "the views menu");

  await back();
  await gone(menu, "the menu to close");
  expect(sheet.getAttribute("data-open")).toBe("true");
  await back();
  await until(() => sheet.getAttribute("data-open") === "false", "the sheet to go down");
  await seatShows();
  await back();
  await atTheTop();
});

it("Back closes the seat menu, then Settings returns to the seat under it", async () => {
  await start();
  const switcher = () => screen.getByRole("button", { name: SEATS_BUTTON });
  fireEvent.click(switcher());
  await back();
  await until(() => switcher().getAttribute("aria-expanded") === "false", "the menu to close");

  fireEvent.click(switcher());
  const sidebarMenu = await until(() => document.querySelector<HTMLElement>("#sidebar-menu"), "the menu");
  fireEvent.click(within(sidebarMenu).getByRole("button", { name: "Settings" }));
  await screen.findByRole("heading", { name: "Settings", level: 1 });
  await back();
  await seatShows();
  await back();
  await atTheTop();
});

it("Back closes the composer's suggestion list, mention or emoji, and keeps the draft", async () => {
  await start();
  const field = () => document.querySelector<HTMLTextAreaElement>("#composer-input")!;
  for (const [draft, name] of [["ask @", "Live sessions"], ["done :spark", "Emoji"]] as const) {
    fireEvent.input(field(), { target: { value: draft } });
    field().setSelectionRange(draft.length, draft.length);
    const list = () => screen.queryByRole("listbox", { name });
    await until(list, `the ${name} list`);
    await back();
    await gone(list, `the ${name} list to close`);
    expect(field().value).toBe(draft);
    await seatShows();
  }
  await back();
  await atTheTop();
});

it("an approval over a seat is put off by Back, and nothing is answered", async () => {
  await start({ approvals: true });
  // A broadcast before the client has asked for approvals is dropped on a slow runner.
  await until(() => bed.mock.heard.includes("approvals"), "the client to ask for approvals");
  bed.mock.openApproval({ id: "ap1" });
  const prompt = () => screen.queryByRole("alertdialog");
  await until(prompt, "the approval prompt");
  await back();
  await gone(prompt, "the prompt to go");
  await seatShows();
  expect(bed.mock.approvalAnswers).toEqual([]);
  expect(card(), "no card was put up by it").toBeNull();
});

it("a reload clears the listener the old page left, so the top level still closes the app", async () => {
  await start();
  await until(() => shell.listener, "the app to hold Back");
  await bed.reload();
  await until(() => shell.removed.length > 0, "the old listener to be removed");
  expect(shell.removed).toEqual([7]);
});
