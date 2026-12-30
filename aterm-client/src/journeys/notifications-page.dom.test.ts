// Every push is listed on the Notifications page, a push that asks something sits under
// "Needs you", and a tap on a ping lands on its own row (COI-6416).
import { afterEach, expect, it } from "vitest";
import { fireEvent, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
});

const ping = (id: string, extra: Record<string, unknown> = {}) => ({
  type: "notify",
  notify: { id, session: SEATS.griffin.id, role: "prod-director", identity: "Griffin-Goose", title: `Title ${id}`, body: `Body ${id}`, at: new Date().toISOString(), ...extra },
});

const page = () => document.querySelector<HTMLElement>("section.notifications");

async function start(device: "phone" | "desktop", noticeLog = false) {
  localStorage.removeItem("aterm.pushlog.v1");
  bed = await startBed({ device, noticeLog });
  await bed.openSeat(SEATS.imp);
  return import("../lib/app.svelte");
}

it.each(["phone", "desktop"] as const)("lists every push, asks first, and opens a tapped ping on its row, on a %s", async (device) => {
  const { openNotifications } = await start(device);
  bed.mock.push(ping("n1"));
  bed.mock.push(ping("n2", { needs: true, deadline: new Date(Date.now() + 3_600_000).toISOString(), link: "https://linear.app/coilyco/issue/COI-1" }));
  const { pushlog } = await import("../lib/pushlog.svelte");
  await until(() => pushlog.list.length === 2, "both pushes kept");

  openNotifications("n1");
  await until(page, "the Notifications page");
  const needs = within(page()!).getByRole("list", { name: /Needs you/ });
  const fyi = within(page()!).getByRole("list", { name: /FYI/ });
  expect(within(needs).getByText("Title n2")).toBeTruthy();
  expect(within(needs).getByText(/Needs an answer by/)).toBeTruthy();
  expect(within(needs).getByRole("button", { name: "Open the record for Title n2" })).toBeTruthy();
  expect(within(fyi).getByText("Body n1")).toBeTruthy();
  await until(() => page()!.querySelector("[data-note='n1'].focused"), "the tapped row highlighted");
}, 30_000);

it("keeps a push after it is read, and moves a done ask under FYI", async () => {
  const { openNotifications } = await start("desktop");
  bed.mock.push(ping("n3", { needs: true }));
  const { pushlog } = await import("../lib/pushlog.svelte");
  await until(() => pushlog.list.length === 1, "the push kept");
  openNotifications();
  const root = await until(page, "the Notifications page");
  fireEvent.click(within(root).getByRole("button", { name: "Mark done: Title n3" }));
  await until(() => within(root).queryByRole("list", { name: /FYI/ })?.textContent?.includes("Title n3"), "the row under FYI");
  expect(within(root).getByTestId("needs-empty")).toBeTruthy();
}, 30_000);

it("lists what the daemon kept while this device was away, and closes an ask cleared elsewhere", async () => {
  const { openNotifications } = await start("desktop", true);
  bed.mock.keepNotice({ ...ping("k1").notify, needs: true });
  bed.mock.keepNotice({ ...ping("k2").notify, needs: true });
  const { pushlog } = await import("../lib/pushlog.svelte");
  await until(() => pushlog.list.length === 2, "both pings heard live");
  openNotifications();
  const root = await until(page, "the Notifications page");
  fireEvent.click(within(root).getByRole("button", { name: "Mark done: Title k2" }));
  await until(() => bed.mock.noticesSeen.includes("k2"), "the daemon to hear it");

  // A device that was away comes back with an empty history of its own.
  localStorage.removeItem("aterm.pushlog.v1");
  await bed.reload();
  await bed.pickHost();
  const again = await import("../lib/pushlog.svelte");
  await until(() => again.pushlog.list.length === 2, "the daemon's history");
  const byId = Object.fromEntries(again.pushlog.list.map((each) => [each.id, each.done === true]));
  expect(byId).toEqual({ k1: false, k2: true });
}, 30_000);

it("lists a quiet ping on the page and nowhere else: no notice, no toast, no waiting row (COI-6371)", async () => {
  const { openNotifications, app } = await start("desktop");
  const { notices } = await import("../lib/notices.svelte");
  bed.mock.push(ping("q1", { quiet: true }));
  bed.mock.push(ping("l1"));
  const { pushlog } = await import("../lib/pushlog.svelte");
  await until(() => pushlog.list.length === 2, "both pings kept");
  expect(app.notify?.id).toBe("l1");
  expect(notices.list.map((note) => note.id)).toEqual(["l1"]);
  openNotifications();
  const root = await until(page, "the Notifications page");
  expect(within(root).getByText("Body q1")).toBeTruthy();
  bed.mock.push(ping("q2", { quiet: true }));
  await until(() => pushlog.list.length === 3, "the next quiet ping kept");
  expect(app.notify?.id).toBe("l1");
}, 30_000);
