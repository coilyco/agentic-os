// COI-4790: a page can be dismissed, an ended seat's page leaves by itself, and published
// pages share the list. Keeping that across devices is the daemon's half (COI-4804).
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const page = (id: string, title: string, extra: Record<string, unknown> = {}) => ({ id, title, url: `https://claude.ai/artifact/${id}`, html: "<p>hi</p>", standing: true, ...extra });
const list = () => screen.queryByRole("region", { name: /Pages for you/ });
const rowOf = (title: string) => (list() ? within(list()!).queryByRole("button", { name: new RegExp(`^${title}, `) }) : null);
const button = (name: string | RegExp) => within(list()!).getByRole("button", { name });

async function toOverview(): Promise<void> {
  fireEvent.click(await screen.findByRole("tab", { name: /this Mac/ }));
  await screen.findByRole("heading", { name: "Seats", level: 1 });
}
async function onOverview(): Promise<void> {
  bed = await startBed({ artifacts: true });
  await bed.reload();
  await toOverview();
}
const add = async (id: string, title: string, extra: Record<string, unknown> = {}) => {
  bed.mock.addArtifact(SEATS.beetle.id, page(id, title, extra));
};

it("Dismiss takes a row off, keeps it under Dismissed, and it stays off after a reload", async () => {
  await onOverview();
  await add("desk", "Desk");
  await add("board", "Board");
  await until(() => rowOf("Desk") && rowOf("Board"), "both rows");

  fireEvent.click(button("Dismiss Desk"));
  await until(() => !rowOf("Desk"), "Desk to leave");
  expect(rowOf("Board")).not.toBeNull();
  expect(within(list()!).getByRole("status").textContent).toContain("Dismissed Desk");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Dismiss Board", "focus on the next row");

  await bed.reload();
  await toOverview();
  await until(() => rowOf("Board"), "Board after the reload");
  expect(rowOf("Desk")).toBeNull();

  fireEvent.click(button("Dismissed (1)"));
  await until(() => rowOf("Desk"), "Desk under Dismissed");
  fireEvent.click(button("Restore Desk"));
  await until(() => !rowOf("Desk"), "Desk to leave Dismissed");
  fireEvent.click(button("Dismissed (0)"));
  await until(() => rowOf("Desk") && rowOf("Board"), "both rows back");
});

it("Clear all ended dismisses every ended seat's page and no live one", async () => {
  await onOverview();
  await add("live", "Live");
  await add("one", "One", { seat_ended: true });
  await add("two", "Two", { seat_ended: true });
  await until(() => rowOf("Two"), "the rows");

  fireEvent.click(button("Clear all ended (2)"));
  await until(() => !rowOf("One") && !rowOf("Two"), "the ended rows to leave");
  expect(rowOf("Live")).not.toBeNull();
  expect(button("Dismissed (2)")).not.toBeNull();
});

it("an ended seat's page drops after a day, unless it is still waiting", async () => {
  await onOverview();
  const { noteSeatEnded } = await import("../lib/page-dismissals.svelte");
  const longAgo = Date.now() - 25 * 3_600_000;
  noteSeatEnded("old", true, longAgo);
  noteSeatEnded("asks", true, longAgo);
  await add("old", "Old", { seat_ended: true });
  await add("asks", "Asks", { seat_ended: true, waiting: true });
  await add("fresh", "Fresh", { seat_ended: true });

  await until(() => rowOf("Fresh") && rowOf("Asks"), "the rows that stay");
  expect(rowOf("Old")).toBeNull();
  expect(button("Dismissed (1)")).not.toBeNull();
});

it("a published page is in Pages for you with its age, and can be dismissed", async () => {
  await onOverview();
  const { app } = await import("../lib/app.svelte");
  const updated = new Date(Date.now() - 12.5 * 60_000).toISOString();
  app.accounts.status = "signed-in";
  Object.assign(app.hostedPages, { configured: true, listed: true, list: [{ page: "pg_1", title: "Balance sweep", files: 1, bytes: 1, created: updated, updated }] });

  const row = await until(() => rowOf("Balance sweep"), "the published row");
  expect(row!.getAttribute("aria-label")).toBe("Balance sweep, published page, 12m ago");
  expect(screen.queryByRole("region", { name: "Your pages" }), "one list, not two").toBeNull();
  fireEvent.click(button("Dismiss Balance sweep"));
  await until(() => !rowOf("Balance sweep"), "it to leave");
  expect(screen.queryByRole("region", { name: "New pages for you" }), "no card for a dismissed page").toBeNull();
});
