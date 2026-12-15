// each machine lists its pinned seats and the one on screen, and keeps the rest
// behind a count that still says when one of them wants her (COI-5263).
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

it("keeps a seat that wants her counted and glowing on the shut fold", async () => {
  await start();
  await until(() => fold("this Mac"), "the fold");
  expect(fold("this Mac")!.getAttribute("data-glow")).toBe("false");
  bed.mock.push(ask(3));
  await until(() => fold("this Mac")?.getAttribute("aria-label") === "18 more seats on this Mac, 1 waiting", "the count of who is waiting");
  expect(fold("this Mac")!.getAttribute("data-glow")).toBe("true");
  expect(bed.listed()).not.toContain("eng-platform-seat-3");
  fireEvent.click(fold("this Mac")!);
  await until(() => bed.listed().includes("eng-platform-seat-3"), "the asking seat in the list");
  expect(fold("this Mac")!.getAttribute("data-glow"), "an open fold has the seat's own glow instead").toBe("false");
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
