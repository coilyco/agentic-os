// COI-5139: a pinned machine is open on the overview, the rest fold, and it persists.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const seat = (name: string, identity: string) => ({ name, role: "eng-platform", identity, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle" });
const KEY = "aterm.pinned-machines.v1";

const overview = () => screen.queryByRole("region", { name: "Seats" });
// The sidebar lists these seats too, so a seat is looked for on the overview only.
const seatOn = () => within(overview()!).queryAllByRole("tab", { name: /Solo-Ox/ })[0];
const fold = (label: string) => screen.queryByRole("button", { name: new RegExp(`^${label}\\b`) });
const pin = (label: string) => screen.queryByRole("button", { name: `Pin ${label} to the top` });
/** The machine headings in page order. */
const machines = () => [...document.querySelectorAll<HTMLElement>(".machine h2 .name")].map((each) => each.textContent);

async function toOverview(): Promise<void> {
  bed = await startBed({ daemonId: "daemon-mac" });
  const server = await bed.another({ daemonId: "daemon-server", sessions: [seat("eng-platform-solo-ox", "Solo-Ox")] });
  localStorage.setItem("aterm.hosts.v1", JSON.stringify([{ label: "server", address: server.address }]));
  await bed.load();
  fireEvent.click(await bed.host());
  await until(overview, "the overview");
  await until(() => pin("server"), "the other machine's heading");
}

it("folds an unpinned machine, and shows its seats when opened", async () => {
  await toOverview();
  expect(machines()).toEqual(["this Mac", "server"]);
  expect(fold("this Mac"), "the attached machine is the page while nothing is pinned").toBeNull();
  const server = fold("server")!;
  expect(server.getAttribute("aria-expanded")).toBe("false");
  expect(seatOn()).toBeUndefined();
  fireEvent.click(server);
  await until(seatOn, "the server's seat");
  expect(fold("server")!.getAttribute("aria-expanded")).toBe("true");
});

it("pins a machine open at the top, folds the one it displaced, and keeps the pin over a reload", async () => {
  await toOverview();
  fireEvent.click(pin("server")!);
  await until(() => machines()[0] === "server", "the pinned machine first");
  expect(pin("server")!.getAttribute("aria-pressed")).toBe("true");
  expect(fold("server"), "a pinned machine is open, with nothing to fold").toBeNull();
  await until(seatOn, "the pinned machine's seat, open");
  expect(fold("this Mac")!.getAttribute("aria-expanded")).toBe("false");
  expect(JSON.parse(localStorage.getItem(KEY)!)).toContain("daemon-server");

  // A reload lands on the overview by itself, on the host the page last held.
  await bed.reload();
  await until(() => pin("server"), "the heading again");
  expect(machines()[0]).toBe("server");
  expect(pin("server")!.getAttribute("aria-pressed")).toBe("true");

  fireEvent.click(pin("server")!);
  await until(() => machines()[0] === "this Mac", "the attached machine open again");
  expect(localStorage.getItem(KEY)).toBeNull();
});

it("pins the machine this device is on only when a person does", async () => {
  await toOverview();
  expect(pin("this Mac")!.getAttribute("aria-pressed")).toBe("false");
  expect(localStorage.getItem(KEY)).toBeNull();
  fireEvent.click(pin("this Mac")!);
  await until(() => pin("this Mac")!.getAttribute("aria-pressed") === "true", "the pin");
  expect(machines()).toEqual(["this Mac", "server"]);
  expect(fold("server")!.getAttribute("aria-expanded")).toBe("false");
});
