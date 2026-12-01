// COI-4168: every message header reads `from -> to`, in Focus and Default.
import { expect, leaveSidebar, pickView, SEATS, test } from "../harness.ts";

test.use({ mockOptions: { transcript: true } });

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

for (const level of ["Focus", "Default"] as const) {
  test(`${level}: a message reads from its sender to its recipient`, async ({ bed }) => {
    bed.mock.setTranscript(imp, items);
    await bed.openSeat(SEATS.imp);
    // A desktop opens on the raw screen and a phone on Focus, so each view is picked.
    await pickView(bed.page, level);
    await leaveSidebar(bed.page);
    const feed = bed.page.locator(".transcript .feed");
    const headers = feed.locator("[data-direction]");
    // Kai's message, a send step, a stamped line, an unlisted seat, a send still
    // waiting, a long name, then a reply.
    await expect(headers).toHaveCount(7);
    await expect(headers.nth(0).locator(".name"), "Kai's message goes to this seat").toHaveText(["You", "Imp-Dragonfly"]);
    await expect(headers.nth(1).locator(".name"), "the send step names its recipient").toHaveText(["Imp-Dragonfly", "Beetle-Ox"]);
    await expect(headers.nth(2).locator(".name"), "the stamped line points at this seat").toHaveText(["Beetle-Ox", "Imp-Dragonfly"]);
    await expect(headers.nth(3).locator(".name"), "a seat the host does not list keeps its name").toHaveText(["Imp-Dragonfly", "gone-seat"]);
    await expect(headers.nth(4).locator(".name"), "a send with no receipt yet still says it goes to a seat").toHaveText(["Imp-Dragonfly", "a seat"]);
    await expect(headers.nth(5).locator(".name"), "a long name is kept whole for the page").toHaveText(["Extraordinarily-Long-Seat-Identity-Beetle-Ox", "Imp-Dragonfly"]);
    await expect(headers.nth(6).locator(".name"), "a reply goes to the person").toHaveText(["Imp-Dragonfly", "You"]);
    // A long name is cut inside its header and never widens the page.
    const fits = await headers.evaluateAll((all) => all.every((one) => one.scrollWidth <= one.clientWidth + 1 && one.getBoundingClientRect().right <= document.documentElement.clientWidth));
    expect(fits, "every header fits its width").toBe(true);
    await expect(headers.first(), "the arrow is read as a word").toContainText("to");
    await expect(feed.locator("[data-direction] img.creature"), "each seat end has a creature").toHaveCount(10);
    await expect(feed.locator("[data-direction] .human"), "each person end has the person icon").toHaveCount(2);
    await bed.step(`direction-${level.toLowerCase()}`, { compare: false });
  });
}
