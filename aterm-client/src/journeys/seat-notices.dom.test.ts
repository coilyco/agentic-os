// COI-4116: the warnings a seat's harness printed for Kai show on that seat with Dismiss,
// and its row carries a count. A dismissed one leaves on the daemon's next roster push.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed, type Seat } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const MCP = "1 MCP server needs authentication · run /mcp";
const SIZE = "3 instruction files add up to 157.7k chars, over the 150.0k-char total limit";
const WARNED = { id: "eng-platform-warned-ox", name: "Warned-Ox" } as unknown as Seat;

async function warned(device: "desktop" | "phone") {
  bed = await startBed({ device });
  const since = new Date(Date.now() - 60_000).toISOString();
  bed.mock.addSession({
    name: WARNED.id, role: "eng-platform", identity: WARNED.name, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0,
    scene: "claude-idle", notices: [{ text: MCP, since }, { text: SIZE, since }],
  });
  await bed.openSeat(SEATS.imp);
  await bed.switchSeat(WARNED);
  return until(() => screen.queryByRole("region", { name: /Warnings from Warned-Ox/ }), "the warnings on the seat");
}

it.each(["desktop", "phone"] as const)("a seat's warnings show on it, and Dismiss closes one, on a %s", async (device) => {
  const warnings = await warned(device);
  expect(within(warnings).getByText(MCP)).toBeTruthy();
  expect(within(warnings).getByText(SIZE)).toBeTruthy();

  fireEvent.click(await until(() => within(warnings).queryByRole("button", { name: `Dismiss warning: ${MCP}` }), "Dismiss on the first warning"));
  await until(() => within(warnings).queryByText(MCP) === null, "the roster push to drop the dismissed warning");
  expect(within(warnings).getByText(SIZE), "the other warning stays").toBeTruthy();
  expect(bed.mock.noticeDismissals).toEqual([{ session: WARNED.id, text: MCP }]);
});

it.each(["desktop", "phone"] as const)("the seat's row says how many warnings are open, on a %s", async (device) => {
  await warned(device);
  await bed.openList();
  const row = await until(() => screen.queryAllByRole("tab", { name: /Warned-Ox.*2 warnings from claude/ })[0], "Warned-Ox's row with its count");
  expect(row.querySelector(".notice-badge")?.textContent).toBe("2");
});

it("a seat with no warnings shows no region", async () => {
  bed = await startBed({ device: "desktop" });
  await bed.openSeat(SEATS.imp);
  expect(screen.queryByRole("region", { name: /Warnings from/ })).toBeNull();
});
