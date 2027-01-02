// the pages seats leave for Kai are listed, and one opens as the source it was
// published from, in a frame that runs scripts and has no origin of its own. What the
// source draws inside the frame, and the Tab key staying off the page behind, need a
// real engine, so the frame is read by its attributes and its policy.
import { readFileSync } from "node:fs";
import { afterEach, expect, it } from "vitest";
import { fireEvent, openSideTab, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const DESK = readFileSync(`${import.meta.dirname}/../testing/fixtures/desk-page.html`, "utf8");
const page = (extra: Record<string, unknown> = {}) => ({
  id: "desk-1",
  title: "Desk",
  url: "https://claude.ai/artifact/desk-1",
  html: DESK,
  standing: true,
  waiting: true,
  ...extra,
});

const reader = () => screen.queryByRole("dialog");
const frame = () => document.querySelector<HTMLIFrameElement>('iframe[title$="a copy of its source"]');
const rowOf = (title: string) => screen.queryByRole("button", { name: new RegExp(`^${title}, from `) });
const heading = () => screen.queryByRole("heading", { name: /Pages for you/ });

// The overview is where a launch rests, so that is where the list is looked for.
async function onOverview(device: "desktop" | "phone" = "desktop") {
  bed = await startBed({ device, artifacts: true });
  await bed.reload();
  fireEvent.click(await screen.findByRole("tab", { name: /^this Mac/ }));
  await screen.findByRole("heading", { name: "Seats", level: 1 });
}
const openDesk = async (extra: Record<string, unknown> = {}) => {
  await onOverview();
  bed.mock.addArtifact(SEATS.beetle.id, page(extra));
  fireEvent.click(await until(() => rowOf("Desk"), "the Desk row"));
  return until(reader, "the reader");
};

it("a host with no pages shows no list", async () => {
  await onOverview();
  await new Promise((done) => setTimeout(done, 300));
  expect(heading()).toBeNull();
});

it("a waiting page leads the overview, and it opens as its source in a script-only sandbox", async () => {
  await onOverview();
  bed.mock.addArtifact(SEATS.beetle.id, page());
  await until(heading, "the Pages for you heading");
  const row = (await until(() => rowOf("Desk"), "the Desk row"))!;
  expect(row.getAttribute("aria-label") ?? row.textContent, "named by its title, seat and state").toContain("Desk, from Beetle-Ox, waiting for you");
  expect(within(row).queryByText("Waiting")).not.toBeNull();
  fireEvent.click(row);

  await until(reader, "the reader");
  const shown = (await until(frame, "the source frame"))!;
  expect(shown.getAttribute("sandbox"), "scripts and forms, never the app's own origin").toBe("allow-scripts allow-forms");
  const doc = shown.getAttribute("srcdoc") ?? "";
  expect(doc.indexOf("Content-Security-Policy"), "the policy is pinned first").toBeLessThan(doc.indexOf("<title>"));
  expect(doc).toContain("https://fonts.googleapis.com");
  expect(doc).toContain("connect-src 'none'");
});

it("Open on claude.ai is a secondary link to the real address, beside Back and More, with Open seat inside More (COI-6462, COI-6450)", async () => {
  const open = await openDesk();
  expect(within(open).getAllByRole("button").map((button) => button.getAttribute("aria-label"))).toEqual(["Back", "More"]);
  fireEvent.click(within(open).getByRole("button", { name: "More" }));
  expect(await within(open).findByRole("menuitem", { name: "Open seat" })).toBeTruthy();
  expect(within(open).getByRole("link", { name: "Open on claude.ai" }).getAttribute("href")).toBe("https://claude.ai/artifact/desk-1");
});

it("a page whose seat ended says so, and is not waiting", async () => {
  await onOverview();
  bed.mock.addArtifact(SEATS.beetle.id, page({ seat_ended: true }));
  const row = (await until(() => rowOf("Desk"), "the Desk row"))!;
  expect(row.getAttribute("aria-label") ?? row.textContent).toContain("Desk, from Beetle-Ox, seat ended");
  expect(within(row).queryByText("Waiting")).toBeNull();
  fireEvent.click(row);
  expect((await until(reader, "the reader")).textContent).toContain("That seat has ended");
});

it("a page that saves answers on claude.ai says to answer there", async () => {
  const open = await openDesk({ html: `${DESK}<script>window.claude?.use?.("db")</script>` });
  expect(within(open).queryByText("Answer on the page.")).not.toBeNull();
});

it("an address that is not a claude.ai artifact is not offered", async () => {
  const open = await openDesk({ url: "https://example.com/artifact/desk-1" });
  expect(within(open).queryByRole("link", { name: "Open on claude.ai" })).toBeNull();
  expect(open.textContent).toContain("not a claude.ai artifact");
  await until(frame, "the source still shows");
});

it("a page with no source says so and still offers the real page", async () => {
  const open = await openDesk({ html: "" });
  expect(open.textContent).toContain("no source to show");
  expect(within(open).queryByRole("link", { name: "Open on claude.ai" })).not.toBeNull();
});

it("a page its seat closes while open says so, and leaves the list", async () => {
  const open = await openDesk();
  bed.mock.closeArtifact(SEATS.beetle.id, "desk-1");
  await until(() => reader()?.textContent?.includes("This page was removed."), "the closed note");
  fireEvent.click(within(open).getByRole("button", { name: "Back" }));
  await until(() => !reader(), "the reader to go");
  await until(() => !heading(), "the list to go");
});

it("Back returns to the row it came from", async () => {
  await onOverview();
  bed.mock.addArtifact(SEATS.beetle.id, page());
  const row = (await until(() => rowOf("Desk"), "the Desk row"))!;
  row.focus();
  fireEvent.click(row);
  const open = await until(reader, "the reader");
  await until(() => document.activeElement === within(open).getByRole("button", { name: "Back" }), "focus to move in");
  fireEvent.keyDown(within(open).getByRole("button", { name: "Back" }), { key: "Escape", code: "Escape" });
  await until(() => !reader(), "the reader to go");
  await until(() => document.activeElement === rowOf("Desk"), "focus to return to the row");
});

it("the same list is at the top of a seat's Views tab", async () => {
  bed = await startBed({ artifacts: true });
  await bed.openSeat(SEATS.imp);
  bed.mock.addArtifact(SEATS.beetle.id, page());
  await bed.pickView("Focus");
  await openSideTab(bed, "Views");
  fireEvent.click(await until(() => rowOf("Desk"), "the Desk row in Views"));
  await until(reader, "the reader");
});

it("on a phone the toast for a page opens the page, not the seat that left it", async () => {
  bed = await startBed({ device: "phone", artifacts: true });
  await bed.openSeat(SEATS.imp);
  // Asks and pages replay on attach, so the first moments are a baseline, not news.
  await new Promise((done) => setTimeout(done, 2200));
  bed.mock.addArtifact(SEATS.beetle.id, page());
  await until(() => screen.queryByText("Beetle-Ox left you a page"), "the toast");
  fireEvent.click(await screen.findByRole("button", { name: /^Open: Beetle-Ox left you a page/ }));
  const open = await until(reader, "the reader");
  expect(within(open).queryByRole("heading", { name: "Desk" })).not.toBeNull();
}, 15_000);
