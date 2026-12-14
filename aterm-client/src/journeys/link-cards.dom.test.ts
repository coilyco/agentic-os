// COI-4509: a ref in a message gets a row from the user's connector. No daemon answers
// yet (COI-4760), so the test puts its own resolver on the connection.
import { afterEach, expect, it, vi } from "vitest";
import type { LinkChannel, LinkResult } from "../lib/link-refs";
import { fireEvent, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const URL = "https://tracker.example/issue/ABC-1";
const ANSWERS: Record<string, Omit<LinkResult, "ref" | "source">> = {
  "ABC-1": { state: "ok", url: URL, title: "Phone sidebar is too busy", status: { name: "In Progress", type: "started" }, assignee: "Sam" },
  "ABC-2": { state: "not_found" },
  "ABC-3": { state: "no_access", url: "https://tracker.example/issue/ABC-3" },
};

function channel(resolve: LinkChannel["resolve"]): LinkChannel {
  return { patterns: [{ source: "tracker", pattern: "\\bABC-\\d+\\b" }], resolve };
}

const answering = channel(async (refs) => refs.map((ref) => ({ ref, source: "tracker", ...(ANSWERS[ref] ?? { state: "unavailable" as const }) })));

async function open(links: LinkChannel | undefined, text: string): Promise<void> {
  bed = await startBed({ device: "phone", transcript: true });
  bed.mock.setTranscript(SEATS.imp.id, [{ id: "p1", kind: "prompt", text: "Go on" }]);
  await bed.openSeat(SEATS.imp);
  // `openSeat` loads the app's modules afresh, so the class is imported after it, and the
  // reply arrives after that: a row already drawn does not look for a new channel.
  const { DaemonHost } = await import("../lib/daemon-host");
  if (links) Object.defineProperty(DaemonHost.prototype, "links", { value: links, configurable: true });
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

it("asks for an unlock on a locked device", async () => {
  const resolve = vi.fn(async (): Promise<LinkResult[]> => Promise.reject(Object.assign(new Error("locked"), { reason: "passkey_required" })));
  await open(channel(resolve), "ABC-1");
  await until(() => rows()[0]?.dataset.state === "locked", "the locked row");
  expect(rows()[0]!.textContent).toContain("Unlock this device");
  await new Promise((done) => setTimeout(done, 50));
  expect(resolve, "a refusal is asked once, not in a loop").toHaveBeenCalledTimes(1);
});

it("shows three rows, and the rest behind a button", async () => {
  const asked: string[] = [];
  await open(channel(async (refs) => (asked.push(...refs), answering.resolve(refs))), "ABC-1 ABC-2 ABC-3 ABC-4 ABC-5");
  await until(() => rows().length === 3, "three rows");
  expect(asked, "a hidden ref is not looked up").toEqual(["ABC-1", "ABC-2", "ABC-3"]);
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
  const both: LinkChannel = {
    patterns: [{ source: "tracker", pattern: "\\bABC-\\d+\\b" }, { source: "tracker", pattern: "https://tracker\\.example/issue/ABC-\\d+" }],
    resolve: async (refs) => refs.map((ref) => ({ ref, source: "tracker", state: "ok" as const, key: /ABC-\d+/.exec(ref)![0], title: "One issue", url: "javascript:alert(1)" })),
  };
  await open(both, `See ${URL} and ABC-1.`);
  await until(() => rows().length === 1 && rows()[0]!.dataset.state === "ok", "one answered row");
  expect(rows()[0]!.querySelector("a")).toBeNull();
});
