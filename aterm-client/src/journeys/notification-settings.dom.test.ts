// Journey: Settings > Notifications, a host's push legs in words and a test push through
// it (COI-6554). Delivery to a phone is COI-2568 and is not here.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

async function openNotifications(): Promise<HTMLElement> {
  await bed.reload();
  fireEvent.click(await bed.host());
  const home = await screen.findByRole("region", { name: "Seats" });
  fireEvent.click(within(home).getByRole("button", { name: "Settings" }));
  return (await screen.findByRole("heading", { name: "Notifications" })).closest("section") as HTMLElement;
}

const text = (node: HTMLElement) => node.textContent ?? "";

it("a host with push set up says what it holds and can send", async () => {
  bed = await startBed({ pushStatus: { webPush: true, subscriptions: 2, lastOk: new Date(Date.now() - 3 * 3600_000).toISOString(), broker: "sent", questionText: true } });
  const section = await openNotifications();
  await until(() => /2 browsers subscribed/.test(text(section)) || undefined, "the host's status");
  expect(text(section)).toContain("Last delivery 3 h ago");
  expect(text(section)).toContain("The broker link is up");
  expect(text(section)).toContain("Can send");
  expect(text(section)).toContain("Question text in pushes is on");
  expect(bed.mock.pushCalls.map((call) => call.type)).toContain("push_status");
});

it("a host nothing can receive from says so, in the words of each leg", async () => {
  bed = await startBed({ pushStatus: { webPush: false, broker: "no_link" } });
  const section = await openNotifications();
  await until(() => /no push key/.test(text(section)) || undefined, "the host's status");
  expect(text(section)).toContain("Cannot send");
  expect(text(section)).toContain("The broker link is down");
});

it("a test push reports each leg, and says plainly when nothing took it", async () => {
  bed = await startBed({ pushStatus: { webPush: true, subscriptions: 0, broker: "off", test: { broker: "off", state: "no_subscriptions" } } });
  const section = await openNotifications();
  const send = await until(() => within(section).queryAllByRole("button", { name: /Send test push from/ })[0], "the test button");
  fireEvent.click(send);
  await until(() => /No browser subscribed|no browser subscribed/.test(text(section)) || undefined, "the test result");
  expect(text(section)).toContain("Nothing took it");
  expect(bed.mock.pushCalls.map((call) => call.type)).toContain("push_test");
});

it("a test push that a push service took reports the count and no warning", async () => {
  bed = await startBed({ pushStatus: { webPush: true, subscriptions: 1, broker: "sent", test: { broker: "sent", state: "settled", tried: 1, accepted: 1 } } });
  const section = await openNotifications();
  fireEvent.click(await until(() => within(section).queryAllByRole("button", { name: /Send test push from/ })[0], "the test button"));
  await until(() => /taken by 1 of 1/.test(text(section)) || undefined, "the test result");
  expect(text(section)).not.toContain("Nothing took it");
});

it("a locked device is told to unlock, not shown a raw refusal", async () => {
  bed = await startBed({ pushStatus: { webPush: true, subscriptions: 1, broker: "sent", refuseTest: "unlock this device first" } });
  const section = await openNotifications();
  fireEvent.click(await until(() => within(section).queryAllByRole("button", { name: /Send test push from/ })[0], "the test button"));
  await until(() => within(section).queryAllByRole("alert").find((each) => /locked/.test(text(each))), "the lock notice");
});

it("a host on a build that predates push status says it shows after its update", async () => {
  bed = await startBed();
  const section = await openNotifications();
  await until(() => /predates push status/.test(text(section)) || undefined, "the old build notice");
});

// A browser that can push and has been told no, as with notifications blocked. Stubbing
// globals here takes the bed's own with it, so this is the file's last test.
it("subscribing this browser to a host asks the browser first, and a block leaves the daemon unasked", async () => {
  bed = await startBed({ webPush: true, pushStatus: { webPush: true, subscriptions: 0, broker: "off" } });
  vi.stubGlobal("Notification", Object.assign(function () {}, { permission: "denied", requestPermission: async () => "denied" }));
  const worker = { ready: new Promise(() => {}), getRegistration: async () => undefined, addEventListener() {}, removeEventListener() {}, startMessages() {} };
  Object.defineProperty(navigator, "serviceWorker", { value: worker, configurable: true });
  vi.stubGlobal("PushManager", function () {});
  // The bed is a dev build, which has no service worker and so cannot push at all.
  vi.stubEnv("PROD", true);
  const section = await openNotifications();
  await new Promise((r) => setTimeout(r, 1500));
  expect(text(section)).toContain("not subscribed to this host");
  fireEvent.click(await until(() => within(section).queryAllByRole("button", { name: "Subscribe this browser" })[0], "the subscribe button"));
  await until(() => within(section).queryAllByRole("alert").find((each) => /blocked for this site/.test(text(each))), "the blocked notice");
  expect(bed.mock.pushCalls.map((call) => call.type)).not.toContain("push_subscribe");
});
