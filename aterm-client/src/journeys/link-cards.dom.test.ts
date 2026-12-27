// a ref in a message gets a row from the user's connector, over the daemon's
// `link_resolve` frame (references/link-resolve.md).
import { afterEach, expect, it, vi } from "vitest";
import type { MockLinks } from "../testing/mock-daemon.ts";
import { fireEvent, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const URL = "https://tracker.example/issue/ABC-1";
const BARE = { source: "tracker", pattern: "\\bABC-\\d+\\b" };
const answering: MockLinks = {
  patterns: [BARE],
  answers: {
    "ABC-1": { state: "ok", url: URL, title: "Phone sidebar is too busy", status: { name: "In Progress", type: "started" }, assignee: "Sam" },
    "ABC-2": { state: "not_found" },
    "ABC-3": { state: "no_access", url: "https://tracker.example/issue/ABC-3" },
  },
};

async function open(links: MockLinks | undefined, text: string): Promise<void> {
  bed = await startBed({ device: "phone", transcript: true, links });
  bed.mock.setTranscript(SEATS.imp.id, [{ id: "p1", kind: "prompt", text: "Go on" }]);
  await bed.openSeat(SEATS.imp);
  bed.mock.appendTranscript(SEATS.imp.id, [{ id: "r1", kind: "reply", text, complete: true }]);
  await until(() => document.querySelectorAll(".transcript .turn").length === 2, "the reply", 8000);
}

const rows = () => [...document.querySelectorAll<HTMLElement>(".transcript .links li")];

it("shows each ref's title, status and assignee, and opens it on a tap", async () => {
  const seen: string[] = [];
  vi.spyOn(window, "open").mockImplementation((url) => (seen.push(String(url)), null));
  await open(answering, "I moved ABC-1 along.");
  const row = await until(() => rows()[0]?.dataset.state === "ok" && rows()[0], "the answer");
  expect(row.textContent).toContain("Phone sidebar is too busy");
  expect(row.textContent).toContain("In Progress // Sam");
  fireEvent.click(within(row).getByRole("link"));
  expect(seen).toEqual([URL]);
});

it("says why a ref has no card, and stays tappable when it has an address", async () => {
  await open(answering, "ABC-2 and ABC-3 and ABC-4");
  await until(() => rows().length === 3 && rows().every((row) => row.dataset.state !== "loading"), "three answers");
  expect(rows().map((row) => row.dataset.state)).toEqual(["not_found", "no_access", "unavailable"]);
  expect(rows().map((row) => Boolean(row.querySelector("a")))).toEqual([false, true, false]);
});

it("turns a bare COI ref into a tappable link on a phone, even when the connector gives no answer", async () => {
  const seen: string[] = [];
  vi.spyOn(window, "open").mockImplementation((url) => (seen.push(String(url)), null));
  const ISSUE = "https://linear.app/coilyco/issue/COI-5413";
  await open({ patterns: [{ source: "linear", pattern: "\\bCOI-\\d+\\b" }], answers: { "COI-5413": { state: "unavailable", url: ISSUE } } }, "Working on COI-5413 now.");
  const row = await until(() => rows()[0]?.dataset.state === "unavailable" && rows()[0], "the row");
  const link = within(row).getByRole("link");
  expect(link.getAttribute("href")).toBe(ISSUE);
  fireEvent.click(link);
  expect(seen).toEqual([ISSUE]);
});

it("asks for an unlock on a locked device, once, and answers as soon as it is unlocked", async () => {
  await open(answering, "Go on.");
  bed.mock.lockAll();
  bed.mock.appendTranscript(SEATS.imp.id, [{ id: "r2", kind: "reply", text: "Now ABC-1.", complete: true }]);
  await until(() => rows()[0]?.dataset.state === "locked", "the locked row", 8000);
  expect(rows()[0]!.textContent).toContain("Unlock this device");
  await new Promise((done) => setTimeout(done, 50));
  expect(bed.mock.linkCalls, "a refusal is asked once, not in a loop").toHaveLength(1);
  bed.mock.unlockAll();
  await until(() => rows()[0]?.dataset.state === "ok", "the answer after the unlock");
});

it("shows three rows, and the rest behind a button", async () => {
  await open(answering, "ABC-1 ABC-2 ABC-3 ABC-4 ABC-5");
  await until(() => rows().length === 3 && rows().every((row) => row.dataset.state !== "loading"), "three answered rows");
  expect(bed.mock.linkCalls.flat(), "a hidden ref is not looked up").toEqual(["ABC-1", "ABC-2", "ABC-3"]);
  const more = within(document.querySelector<HTMLElement>(".transcript")!).getByRole("button", { name: "2 more" });
  fireEvent.click(more);
  await until(() => rows().length === 5, "all five");
  expect(more.getAttribute("aria-expanded")).toBe("true");
});

it("draws nothing on a host with no connector", async () => {
  await open(undefined, "ABC-1");
  expect(document.querySelector(".transcript .links")).toBeNull();
});

it("gives two spellings of one issue one row, and no link to an address that is not https", async () => {
  const same = { state: "ok", key: "ABC-1", title: "One issue", url: "javascript:alert(1)" };
  const patterns = [BARE, { source: "tracker", pattern: "https://tracker\\.example/issue/ABC-\\d+" }];
  await open({ patterns, answers: { [URL]: same, "ABC-1": same } }, `See ${URL} and ABC-1.`);
  await until(() => rows().length === 1 && rows()[0]!.dataset.state === "ok", "one answered row");
  expect(rows()[0]!.querySelector("a")).toBeNull();
});
