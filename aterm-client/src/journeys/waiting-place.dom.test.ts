// COI-6385: the Seats page lists pinned seats until a person asks for all, and keeps one
// place, Waiting on you, for what waits on her, a seat's ping included.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const ping = (id: string, extra: Record<string, unknown> = {}) => ({
  type: "notify",
  notify: { id, session: SEATS.griffin.id, role: "prod-director", identity: "Griffin-Goose", title: "Decision needed", body: "Pick the order", at: new Date().toISOString(), ...extra },
});
const ask = (id: string, session: string, question: string) => ({
  type: "ask",
  ask: { id, session, header: "Merge", question, options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
});

/** The Seats page on the preference a new device has: pinned seats only. */
async function toOverview(device: "desktop" | "phone", pinned: string[]): Promise<HTMLElement> {
  bed = await startBed({ device });
  localStorage.removeItem("aterm.overview-all.v1");
  localStorage.setItem("aterm.pins.v1", JSON.stringify({ pinned, unpinned: [] }));
  await bed.reload();
  await bed.pickHost();
  return screen.findByRole("region", { name: "Seats" });
}
const listed = (overview: HTMLElement) => [...overview.querySelectorAll<HTMLElement>("section.group li.row")].map((each) => each.textContent ?? "");
const card = (overview: HTMLElement) => within(overview).getByRole("region", { name: /^Waiting on you/ });
const count = (overview: HTMLElement) => card(overview).getAttribute("data-count");

it.each(["desktop", "phone"] as const)("lists only the pinned seat, All lists the rest, and the choice stays across a reload, on a %s", async (device) => {
  const overview = await toOverview(device, [SEATS.beetle.id]);
  await until(() => listed(overview).length > 0, "the pinned seat");
  expect(listed(overview)).toHaveLength(1);
  expect(listed(overview)[0]).toContain("Beetle-Ox");
  const pinned = within(overview).getByRole("button", { name: /^Pinned/ });
  const all = within(overview).getByRole("button", { name: /^All/ });
  expect(pinned.getAttribute("aria-pressed")).toBe("true");
  expect(all.getAttribute("aria-pressed")).toBe("false");

  fireEvent.click(all);
  await until(() => listed(overview).length >= 4, "every seat");
  expect(listed(overview).join(" ")).toContain("Turtle-Ox");
  expect(localStorage.getItem("aterm.overview-all.v1")).toBe("1");

  await bed.reload();
  await bed.pickHost();
  const again = await screen.findByRole("region", { name: "Seats" });
  await until(() => within(again).getByRole("button", { name: /^All/ }).getAttribute("aria-pressed") === "true", "All to stay chosen");

  fireEvent.click(within(again).getByRole("button", { name: /^Pinned/ }));
  await until(() => listed(again).length === 1, "pinned again");
  expect(localStorage.getItem("aterm.overview-all.v1")).toBeNull();
}, 30_000);

it("says nothing waits, then holds a seat's ping, an unpinned seat's question and both counts", async () => {
  const overview = await toOverview("desktop", [SEATS.beetle.id]);
  await until(() => listed(overview).length > 0, "the pinned seat");
  expect(count(overview)).toBe("0");
  expect(card(overview).textContent).toContain("Nothing is waiting on you.");

  bed.mock.push(ping("n1"));
  await until(() => count(overview) === "1", "the ping to be held");
  expect(card(overview).textContent).toContain("Decision needed: Pick the order");
  expect(listed(overview).join(" "), "the pinned list stays pinned").not.toContain("Griffin-Goose");

  bed.mock.push(ask("ask-1", SEATS.turtle.id, "Restart the daemon now?"));
  await until(() => count(overview) === "2", "the question to count");
  expect(card(overview).textContent).toContain("Restart the daemon now?");
  expect(listed(overview).join(" "), "an unpinned waiting seat is in the card, not the list").not.toContain("Turtle-Ox");
}, 30_000);

it("keeps a ping after a reload until it is cleared, and a row opens its seat and goes", async () => {
  const overview = await toOverview("desktop", [SEATS.beetle.id]);
  // A ping before the welcome names the notify feature is not read, as in a real attach.
  await until(() => listed(overview).length > 0, "the pinned seat");
  bed.mock.push(ping("n1"));
  bed.mock.push(ping("n2", { session: SEATS.turtle.id, role: "sysadmin-senior", identity: "Turtle-Ox", title: "Deploy held", body: "Needs a yes" }));
  await until(() => count(overview) === "2", "both pings");
  const stored = JSON.parse(localStorage.getItem("aterm.notices.v1") ?? "[]") as { host?: string }[];
  expect(stored).toHaveLength(2);
  expect(stored.every((each) => !!each.host), "each ping names the machine it came from").toBe(true);

  await bed.reload();
  await bed.pickHost();
  const again = await screen.findByRole("region", { name: "Seats" });
  await until(() => count(again) === "2", "the pings to survive a reload");

  fireEvent.click(within(card(again)).getByRole("button", { name: /^Clear the note from Turtle-Ox/ }));
  await until(() => count(again) === "1", "one note cleared");
  fireEvent.click(within(card(again)).getByRole("button", { name: /^Griffin-Goose/ }));
  await until(() => localStorage.getItem("aterm.notices.v1") === null, "the opened note to go");
}, 30_000);

it("shows the count on the pill inside a seat, from the same list", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  bed.mock.push(ping("n1"));
  await until(() => document.querySelector("button.needs .count")?.textContent === "1", "the pill to say 1");
  bed.mock.push(ask("ask-1", SEATS.turtle.id, "Restart the daemon now?"));
  await until(() => document.querySelector("button.needs .count")?.textContent === "2", "the pill to say 2");
}, 30_000);

it("gives every row an Open seat button that goes to the seat, a page ping's too (COI-6385)", async () => {
  const overview = await toOverview("phone", [SEATS.beetle.id]);
  await until(() => listed(overview).length > 0, "the pinned seat");
  bed.mock.push(ping("n1", { page: `pg_${"a".repeat(20)}` }));
  await until(() => count(overview) === "1", "the ping");
  const row = card(overview).querySelector("li")!;
  expect(within(row).getAllByRole("button").map((each) => each.textContent?.trim())).toContain("Open seat");
  fireEvent.click(within(row).getByRole("button", { name: `Open ${SEATS.griffin.name}'s seat` }));
  const { app } = await import("../lib/app.svelte");
  await until(() => app.selectedSession === SEATS.griffin.id, "the seat on screen");
  expect(JSON.parse(localStorage.getItem("aterm.notices.v1") ?? "[]"), "a page ping stays until its page is opened").toHaveLength(1);
}, 30_000);
