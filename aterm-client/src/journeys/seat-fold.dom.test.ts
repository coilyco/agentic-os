// each machine lists its pinned seats, the one on screen and any seat waiting on her,
// and keeps the rest behind a count (COI-5263, COI-6419).
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const KEY = "aterm.seat-folds.v1";
const seat = (name: string, role: string, identity: string) => ({ name, role, identity, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle" });
const filler = (n: number) => seat(`eng-platform-seat-${n}`, "eng-platform", `Seat-${n}`);
const here = [
  seat(SEATS.imp.id, "frontend-eng", SEATS.imp.name),
  seat(SEATS.griffin.id, "prod-director", SEATS.griffin.name),
  ...Array.from({ length: 18 }, (_, n) => filler(n)),
];
const ask = (n: number) => ({
  type: "ask" as const,
  ask: { id: `ask-${n}`, session: `eng-platform-seat-${n}`, header: "Scope", question: "Merge it?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
});
const fold = (label: string) => screen.queryByRole("button", { name: new RegExp(`seats on ${label}\\b`) });

async function start(device: "desktop" | "phone" = "desktop"): Promise<void> {
  bed = await startBed({ device, sessions: here as never, pinnedRoles: ["prod-director"] });
  // A device that never opened the fold: closed is where it rests.
  localStorage.removeItem(KEY);
  await bed.openSeat(SEATS.imp);
}

it("lists the director and the open seat, and folds the other 18 behind a count", async () => {
  await start();
  await until(() => fold("this Mac"), "the fold");
  expect(bed.listed().sort()).toEqual([SEATS.griffin.id, SEATS.imp.id].sort());
  expect(fold("this Mac")!.getAttribute("aria-label")).toBe("18 more seats on this Mac");
  expect(fold("this Mac")!.getAttribute("aria-expanded")).toBe("false");
});

it("folds the seat sheet on a phone the same way", async () => {
  await start("phone");
  await bed.openList();
  await until(() => fold("this Mac"), "the fold in the sheet");
  expect(bed.listed().sort()).toEqual([SEATS.griffin.id, SEATS.imp.id].sort());
  fireEvent.click(fold("this Mac")!);
  await until(() => bed.listed().length === 20, "every seat in the sheet");
});

it("opens the fold to every seat, and remembers it over a reload", async () => {
  await start();
  fireEvent.click((await until(() => fold("this Mac"), "the fold"))!);
  await until(() => bed.listed().length === 20, "every seat listed");
  expect(fold("this Mac")!.getAttribute("aria-expanded")).toBe("true");
  expect(JSON.parse(localStorage.getItem(KEY)!)).toHaveLength(1);
  await bed.reload();
  await bed.openSeat(SEATS.imp);
  await until(() => bed.listed().length === 20, "the fold still open");
  fireEvent.click(fold("this Mac")!);
  await until(() => bed.listed().length === 2, "the fold shut again");
});

it("lists a seat that wants her above the fold, and drops it back once she answers (COI-6419)", async () => {
  await start();
  await until(() => fold("this Mac"), "the fold");
  expect(bed.listed()).not.toContain("eng-platform-seat-3");
  bed.mock.push(ask(3));
  await until(() => bed.listed().includes("eng-platform-seat-3"), "the asking seat above the fold");
  expect(fold("this Mac")!.getAttribute("aria-label"), "a listed seat is not counted in the fold").toBe("17 more seats on this Mac");
  const order = bed.listed();
  expect(order.indexOf("eng-platform-seat-3"), "waiting is at least as high as pinned").toBeLessThan(order.indexOf(SEATS.imp.id));
  bed.mock.push({ type: "asked", ask_id: "ask-3", state: "answered", picks: [] } as never);
  await until(() => !bed.listed().includes("eng-platform-seat-3"), "the seat back in the fold");
  expect(fold("this Mac")!.getAttribute("aria-label")).toBe("18 more seats on this Mac");
});

it("lists a waiting seat in a phone's seat sheet too", async () => {
  await start("phone");
  await bed.openList();
  await until(() => fold("this Mac"), "the fold in the sheet");
  bed.mock.push(ask(5));
  await until(() => bed.listed().includes("eng-platform-seat-5"), "the asking seat in the sheet");
  expect(fold("this Mac")!.getAttribute("aria-label")).toBe("17 more seats on this Mac");
});

it("lists another machine's director and folds its other seats", async () => {
  bed = await startBed({ sessions: here as never, pinnedRoles: ["prod-director"] });
  const there = [seat("prod-director-swift-griffin", "prod-director", "Swift-Griffin"), ...Array.from({ length: 5 }, (_, n) => seat(`eng-platform-far-${n}`, "eng-platform", `Far-${n}`))];
  const server = await bed.another({ daemonId: "daemon-server", sessions: there as never });
  localStorage.setItem("aterm.hosts.v1", JSON.stringify([{ label: "server", address: server.address }]));
  localStorage.removeItem(KEY);
  await bed.load();
  await bed.openSeat(SEATS.imp);
  const remote = () => [...document.querySelectorAll('[id^="tab-remote-"]')].map((tab) => tab.querySelector(".name")?.textContent);
  await until(() => fold("server"), "the other machine's fold");
  expect(remote()).toEqual(["Swift-Griffin"]);
  expect(fold("server")!.getAttribute("aria-label")).toBe("5 more seats on server");
  fireEvent.click(fold("server")!);
  await until(() => remote().length === 6, "every seat on the other machine");
  expect(fold("this Mac")!.getAttribute("aria-expanded"), "each machine folds on its own").toBe("false");
});

it("lists another machine's seat that sits at a prompt above its fold (COI-6419)", async () => {
  bed = await startBed({ sessions: here as never, pinnedRoles: ["prod-director"] });
  const asking = { ...seat("eng-platform-far-2", "eng-platform", "Far-2"), state: "prompt" };
  const there = [seat("prod-director-swift-griffin", "prod-director", "Swift-Griffin"), seat("eng-platform-far-1", "eng-platform", "Far-1"), asking];
  const server = await bed.another({ daemonId: "daemon-server", sessions: there as never });
  localStorage.setItem("aterm.hosts.v1", JSON.stringify([{ label: "server", address: server.address }]));
  localStorage.removeItem(KEY);
  await bed.load();
  await bed.openSeat(SEATS.imp);
  const remote = () => [...document.querySelectorAll('[id^="tab-remote-"]')].map((tab) => tab.querySelector(".name")?.textContent);
  await until(() => fold("server"), "the other machine's fold");
  expect(remote()).toEqual(["Swift-Griffin", "Far-2"]);
  expect(fold("server")!.getAttribute("aria-label")).toBe("1 more seats on server");
});
