// a durable host's page opens live and answers through window.treehouse.
// What runs inside the sandboxed frame (the bridge, what the page sends and the policy
// blocking a request) needs a real engine, so only the frame's attributes and policy, and
// what the reader says around it, are checked here.
import { readFileSync } from "node:fs";
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const HOSTED = readFileSync(`${import.meta.dirname}/../testing/fixtures/hosted-page.html`, "utf8");
const ID = "pg_abcdefghijklmnopqrst";
const hosted = (extra: Record<string, unknown> = {}) => ({ id: ID, origin: "treehouse", title: "Launch date", html: HOSTED, standing: true, waiting: true, store_rev: 0, ...extra });

const reader = () => screen.queryByRole("dialog");
const frame = () => document.querySelector<HTMLIFrameElement>('iframe[title="Launch date"]');

async function openHosted() {
  bed = await startBed({ artifacts: true, pageStore: true });
  await bed.reload();
  fireEvent.click(await screen.findByRole("tab", { name: /^this Mac/ }));
  bed.mock.addArtifact(SEATS.beetle.id, hosted());
  fireEvent.click(await until(() => screen.queryByRole("button", { name: /^Launch date, from / }), "the Launch date row"));
  return until(reader, "the reader");
}

it("a hosted page opens live, with the bridge, in a script-only sandbox, and no claude.ai link", async () => {
  const open = await openHosted();
  const shown = (await until(frame, "the page's frame"))!;
  expect(shown.getAttribute("sandbox"), "scripts and forms, never the app's own origin").toBe("allow-scripts allow-forms");
  expect(shown.getAttribute("referrerpolicy")).toBe("no-referrer");
  const doc = shown.getAttribute("srcdoc") ?? "";
  expect(doc.indexOf("Content-Security-Policy"), "the policy is pinned first").toBeLessThan(doc.indexOf("window.treehouse"));
  expect(within(open).getAllByRole("button")[0]!.getAttribute("aria-label") ?? within(open).getAllByRole("button")[0]!.textContent).toMatch(/Back/);
  expect(within(open).queryByText("Open on claude.ai")).toBeNull();
  expect(open.textContent, "the reader carries no note about where answers are kept (COI-6462)").not.toContain("Answers on this page are kept on its machine");
});

it("an offline machine says so in the reader", async () => {
  const open = await openHosted();
  // It stays down, so the redial outlasts the quiet window.
  bed.mock.dials("refuse");
  bed.mock.dropClients();
  await until(() => open.textContent?.includes("The machine that keeps this page is offline"), "the offline note", 20_000);
}, 30_000);

it("an unlock that lapses says answers are not saved, and the reader offers Unlock", async () => {
  const open = await openHosted();
  bed.mock.lockAll();
  await until(() => open.textContent?.includes("This device is locked, so answers on this page are not saved"), "the locked note");
  within(open).getByRole("button", { name: "Go to the host page" });
  expect(bed.mock.storeOf(ID)).toEqual({});
});

// a page with no form of its own still takes free text.
const BARE = "<!doctype html><p>Nothing to fill in.</p>";

async function openBare() {
  bed = await startBed({ artifacts: true, pageStore: true });
  await bed.reload();
  fireEvent.click(await screen.findByRole("tab", { name: /^this Mac/ }));
  bed.mock.addArtifact(SEATS.beetle.id, hosted({ html: BARE }));
  fireEvent.click(await until(() => screen.queryByRole("button", { name: /^Launch date, from / }), "the Launch date row"));
  return until(reader, "the reader");
}

const box = (open: HTMLElement) => within(open).getByRole<HTMLTextAreaElement>("textbox", { name: /^Reply to / });

it("a bare hosted page gets one reply box outside its frame, and what is sent is kept", async () => {
  const open = await openBare();
  const field = box(open);
  expect(frame()!.getAttribute("srcdoc"), "the box is the host's, not the page's").not.toContain("<textarea");
  const send = within(open).getByRole<HTMLButtonElement>("button", { name: "Send" });
  expect(send.disabled, "nothing to send yet").toBe(true);
  await fireEvent.input(field, { target: { value: "  ship it on Friday\nnot before  " } });
  fireEvent.click(send);
  await until(() => open.textContent?.includes("Sent to "), "the sent line");
  expect(Object.values(bed.mock.storeOf(ID))).toEqual(["ship it on Friday\nnot before"]);
  expect(field.value).toBe("");
});

it("a draft survives closing the reader", async () => {
  const open = await openBare();
  await fireEvent.input(box(open), { target: { value: "half a thought" } });
  fireEvent.click(within(open).getByRole("button", { name: "Back" }));
  await until(() => !reader(), "the reader closed");
  fireEvent.click(screen.getByRole("button", { name: /^Launch date, from / }));
  expect(box(await until(reader, "the reader again")).value).toBe("half a thought");
});

it("a lapsed unlock stops Send and keeps the words", async () => {
  const open = await openBare();
  await fireEvent.input(box(open), { target: { value: "keep me" } });
  bed.mock.lockAll();
  await until(() => open.textContent?.includes("This device is locked"), "the locked note");
  expect(within(open).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled).toBe(true);
  expect(box(open).value).toBe("keep me");
  expect(bed.mock.storeOf(ID)).toEqual({});
});
