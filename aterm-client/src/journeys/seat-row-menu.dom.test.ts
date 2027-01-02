// a seat row has a menu: right-click, long-press or the context-menu key opens it, and
// Pin and Unpin are in it (COI-6560). Close asks inside the menu. Touch feel is not here.
import { afterEach, expect, it } from "vitest";
import { fireEvent, pause, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const seat = (n: string, identity: string, extra: Record<string, unknown> = {}) => ({
  name: `eng-platform-${n}`,
  role: "eng-platform",
  identity,
  seat: "claude",
  ready: true,
  bracketed_paste: true,
  kai_drafting: false,
  pending: 0,
  scene: "claude-idle",
  state: "idle",
  ref: n,
  background: 0,
  ...extra,
});
const SESSIONS = ([seat("calm0001", "Calm-Ox"), seat("busy0001", "Busy-Ox", { state: "busy" })] as unknown) as never;

const find = (identity: string) => [...document.querySelectorAll<HTMLElement>("li.row")].find((each) => each.textContent?.includes(identity))?.querySelector<HTMLElement>("button.open");
const openButton = (identity: string) => find(identity)!;
const menu = () => screen.queryByRole("menu");
const pinned = () => [...document.querySelectorAll<HTMLElement>('section[data-group="pinned"] li')].map((row) => row.textContent ?? "");
async function overview(): Promise<void> {
  bed = await startBed({ sessions: SESSIONS });
  await bed.reload();
  fireEvent.click(await screen.findByRole("tab", { name: /^this Mac/ }));
  await screen.findByRole("heading", { name: "Seats", level: 1 });
  await until(() => find("Calm-Ox") ?? null, "the seats listed");
}
const rightClick = (row: HTMLElement) => fireEvent.contextMenu(row, { clientX: 40, clientY: 60 });

it("pins and unpins a seat from its overview row with one right-click", async () => {
  await overview();
  rightClick(openButton("Calm-Ox"));
  const items = within(await until(menu, "the menu")).getAllByRole("menuitem").map((each) => each.textContent?.trim());
  expect(items).toEqual(["Open", "Pin to the top", "Duplicate", "Close"]);
  fireEvent.click(screen.getByRole("menuitem", { name: "Pin to the top" }));
  await until(() => pinned().some((text) => text.includes("Calm-Ox")) || null, "Calm-Ox in Pinned");
  expect(menu()).toBeNull();
  rightClick(openButton("Calm-Ox"));
  fireEvent.click(await screen.findByRole("menuitem", { name: "Unpin" }));
  await until(() => !pinned().some((text) => text.includes("Calm-Ox")) || null, "Calm-Ox out of Pinned");
});

it("offers Close only for a seat that is fully idle, and asks before it ends it", async () => {
  await overview();
  rightClick(openButton("Busy-Ox"));
  await until(menu, "the menu");
  expect(screen.queryByRole("menuitem", { name: "Close" })).toBeNull();
  fireEvent.pointerDown(document.body);
  await until(() => !menu() || null, "a press outside to close it");
  rightClick(openButton("Calm-Ox"));
  fireEvent.click(await screen.findByRole("menuitem", { name: "Close" }));
  await screen.findByText("Close Calm-Ox?");
  fireEvent.click(screen.getByRole("button", { name: "Keep" }));
  expect(bed.mock.closes, "Keep closes nothing").toEqual([]);
  rightClick(openButton("Calm-Ox"));
  fireEvent.click(await screen.findByRole("menuitem", { name: "Close" }));
  fireEvent.click(await screen.findByRole("button", { name: "Close it" }));
  await expect.poll(() => bed.mock.closes).toEqual(["eng-platform-calm0001@calm0001"]);
});

it("opens from the context-menu key on a focused row, takes the keys, and gives focus back on Escape", async () => {
  await overview();
  const row = openButton("Calm-Ox");
  row.focus();
  fireEvent.keyDown(row, { key: "ContextMenu" });
  const items = within(await until(menu, "the menu")).getAllByRole("menuitem");
  await until(() => document.activeElement === items[0] || null, "the first item focused");
  fireEvent.keyDown(document.activeElement!, { key: "ArrowDown" });
  expect(document.activeElement).toBe(items[1]);
  fireEvent.keyDown(document.activeElement!, { key: "Escape" });
  await until(() => !menu() || null, "Escape to close it");
  expect(document.activeElement).toBe(row);
  fireEvent.keyDown(row, { key: "F10", shiftKey: true });
  await until(menu, "Shift+F10 to open it");
});

it("opens on a held touch, and the lift that follows does not open the seat", async () => {
  await overview();
  const row = openButton("Calm-Ox");
  const touch = (type: string) => {
    const event = new Event(type, { bubbles: true, cancelable: true });
    Object.defineProperties(event, { pointerType: { value: "touch" }, clientX: { value: 30 }, clientY: { value: 30 } });
    row.dispatchEvent(event);
  };
  touch("pointerdown");
  await until(menu, "the menu after the hold");
  touch("pointerup");
  fireEvent.click(row);
  expect(menu(), "the swallowed click leaves the menu up").not.toBeNull();
  expect(screen.queryByRole("heading", { name: "Calm-Ox", level: 1 })).toBeNull();
  fireEvent.click(row);
  await until(() => screen.queryByRole("heading", { name: "Calm-Ox", level: 1 }) || null, "the next click to open the seat");
});

it("does not open on a short touch", async () => {
  await overview();
  const row = openButton("Calm-Ox");
  const touch = (type: string) => {
    const event = new Event(type, { bubbles: true, cancelable: true });
    Object.defineProperties(event, { pointerType: { value: "touch" }, clientX: { value: 30 }, clientY: { value: 30 } });
    row.dispatchEvent(event);
  };
  touch("pointerdown");
  await pause(100);
  touch("pointerup");
  await pause(600);
  expect(menu()).toBeNull();
});

it("opens from a sidebar row, beside the open seat", async () => {
  bed = await startBed({});
  await bed.openSeat(SEATS.imp);
  await bed.openList();
  const tab = await until(() => bed.entry(SEATS.griffin), "Griffin-Goose's row");
  rightClick(tab);
  fireEvent.click(await screen.findByRole("menuitem", { name: "Pin to the top" }));
  await expect.poll(() => bed.listed()[0]).toBe(SEATS.griffin.id);
});
