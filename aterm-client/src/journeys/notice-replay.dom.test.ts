// A daemon that keeps notices (COI-6389): a replay lists silently, and putting a
// note away tells the daemon so no device lists it again.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
});

const note = (id: string) => ({ id, session: SEATS.griffin.id, role: "prod-director", identity: "Griffin-Goose", title: "Decision needed", body: "Pick the order", at: new Date().toISOString() });
const waiting = (overview: HTMLElement) => within(overview).getByRole("region", { name: /^Waiting on you/ });
const count = (overview: HTMLElement) => waiting(overview).getAttribute("data-count");

async function overview(): Promise<HTMLElement> {
  await bed.reload();
  await bed.pickHost();
  const page = await screen.findByRole("region", { name: "Seats" });
  await until(() => page.querySelectorAll("section.group li.row").length > 0, "the seats");
  return page;
}

async function start(): Promise<HTMLElement> {
  bed = await startBed({ device: "desktop", noticeLog: true });
  return overview();
}

it("lists a held notice for a device that was away, without the sound or banner a live ping makes", async () => {
  const first = await start();
  bed.mock.keepNotice(note("n1"));
  await until(() => count(first) === "1", "the live ping");
  const { app } = await import("../lib/app.svelte");
  expect(app.notify?.id, "a live ping is announced").toBe("n1");

  localStorage.removeItem("aterm.notices.v1");
  const again = await overview();
  await until(() => count(again) === "1", "the replayed notice");
  const { app: reloaded } = await import("../lib/app.svelte");
  expect(reloaded.notify, "a replay makes no announcement").toBeNull();
}, 30_000);

it("tells the daemon when a held note is cleared, so a returning device does not list it", async () => {
  const first = await start();
  bed.mock.keepNotice(note("n1"));
  await until(() => count(first) === "1", "the ping");
  fireEvent.click(within(waiting(first)).getByRole("button", { name: "Clear the note from Griffin-Goose" }));
  await until(() => bed.mock.noticesSeen.includes("n1"), "the daemon to hear it");
  expect(count(first)).toBe("0");

  const again = await overview();
  await new Promise((done) => setTimeout(done, 300));
  expect(count(again), "nothing comes back").toBe("0");
}, 30_000);

it("empties the list when the daemon says another device put the note away", async () => {
  const first = await start();
  bed.mock.keepNotice(note("n1"));
  bed.mock.keepNotice(note("n2"));
  await until(() => count(first) === "2", "both pings");
  bed.mock.push({ type: "notice_seen", unseen: [note("n2")] });
  await until(() => count(first) === "1", "n1 to leave");
  expect(within(waiting(first)).getAllByRole("listitem")).toHaveLength(1);
}, 30_000);

it("tells the daemon about a note put away while it was out of reach, and does not list it again", async () => {
  const first = await start();
  localStorage.setItem("aterm.notices-seen.v1", JSON.stringify([{ id: "n9", at: Date.now() }]));
  bed.mock.keepNotice(note("n9"));
  await new Promise((done) => setTimeout(done, 100));
  const again = await overview();
  await until(() => bed.mock.noticesSeen.includes("n9"), "the daemon to be told");
  expect(count(again), "a replay is not listed").toBe("0");
  expect(first).toBeTruthy();
}, 30_000);
