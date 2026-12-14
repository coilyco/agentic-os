// COI-4168: every message header reads `from -> to`, in Focus and Default. That a long
// name is cut inside its header and never widens the page is layout, not drawn in jsdom.
import { afterEach, expect, it } from "vitest";
import { SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const SENT = "delivered m1 to eng-platform-beetle-ox";

const items = [
  { id: "p1", kind: "prompt", text: "Ask Beetle-Ox whether the frame is fixed.", at: "2026-12-01T21:00:00Z" },
  { id: "t1", kind: "tool", tool: { name: "mcp__treehouse__send_message", class: "mcp", summary: "Called treehouse.send_message", output: SENT, ok: true } },
  { id: "x1", kind: "peer", text: "[from eng-platform Beetle-Ox] Yes, the frame is fixed.", from: { role: "eng-platform", identity: "Beetle-Ox" } },
  { id: "t2", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran treehouse send gone-seat done", output: "queued m2 to gone-seat", ok: true } },
  { id: "t3", kind: "tool", tool: { name: "mcp__treehouse__send_message", class: "mcp", summary: "Called treehouse.send_message" } },
  { id: "x2", kind: "peer", text: "[from eng-platform Extraordinarily-Long-Seat-Identity-Beetle-Ox] A long name.", from: { role: "eng-platform", identity: "Extraordinarily-Long-Seat-Identity-Beetle-Ox" } },
  { id: "r1", kind: "reply", text: "Beetle-Ox says the frame is fixed.", complete: true },
];

const names = (header: Element) => [...header.querySelectorAll(".name")].map((each) => each.textContent?.trim());

it.each([
  ["Focus", "desktop"],
  ["Focus", "phone"],
  ["Default", "desktop"],
  ["Default", "phone"],
] as const)("%s on a %s: a message reads from its sender to its recipient", async (level, device) => {
  bed = await startBed({ device, transcript: true });
  bed.mock.setTranscript(imp, items);
  await bed.openSeat(SEATS.imp);
  await bed.pickView(level);
  const feed = await until(() => document.querySelector(".transcript .feed"), "the transcript");
  const headers = () => [...feed.querySelectorAll("[data-direction]")];
  // Kai's message, a send step, a stamped line, an unlisted seat, a send still waiting,
  // a long name, then a reply.
  await until(() => headers().length === 7, "seven headers");
  const [me, sent, stamped, gone, waiting, long, reply] = headers().map(names);
  expect(me, "Kai's message goes to this seat").toEqual(["You", "Imp-Dragonfly"]);
  expect(sent, "the send step names its recipient").toEqual(["Imp-Dragonfly", "Beetle-Ox"]);
  expect(stamped, "the stamped line points at this seat").toEqual(["Beetle-Ox", "Imp-Dragonfly"]);
  expect(gone, "a seat the host does not list keeps its name").toEqual(["Imp-Dragonfly", "gone-seat"]);
  expect(waiting, "a send with no receipt yet still says it goes to a seat").toEqual(["Imp-Dragonfly", "a seat"]);
  expect(long, "a long name is kept whole for the page").toEqual(["Extraordinarily-Long-Seat-Identity-Beetle-Ox", "Imp-Dragonfly"]);
  expect(reply, "a reply goes to the person").toEqual(["Imp-Dragonfly", "You"]);
  expect(headers()[0]!.textContent, "the arrow is read as a word").toContain("to");
  expect(feed.querySelectorAll("[data-direction] img.creature"), "each seat end has a creature").toHaveLength(10);
  expect(feed.querySelectorAll("[data-direction] .human"), "each person end has the person icon").toHaveLength(2);
});

it.each(["desktop", "phone"] as const)("on a %s: the daemon's own line shows the treehouse icon, not the word daemon", async (device) => {
  bed = await startBed({ device, transcript: true });
  const text = "[from aterm daemon] game-dev-fearless-whale is idle";
  bed.mock.setTranscript(imp, [{ id: "d1", kind: "peer", text, from: { role: "aterm", identity: "daemon" } }]);
  await bed.openSeat(SEATS.imp);
  await bed.pickView("Default");
  const header = await until(() => document.querySelector(".transcript [data-direction]"), "the header");
  expect(header.querySelector('img[alt="Treehouse"]')?.getAttribute("src")).toMatch(/icon\.svg$/);
  expect(header.textContent).not.toContain("daemon");
  expect(names(header), "only the recipient is named").toEqual(["Imp-Dragonfly"]);
  expect(document.querySelector(".transcript .from-seat")?.textContent).toContain("game-dev-fearless-whale is idle");
});
