// COI-4112: every row in the host list shows its own host's count, whichever host is
// selected, and a seat that starts on a host nobody is looking at bumps its row.
import type { Page } from "@playwright/test";
import { expect, kindOf, test } from "../harness.ts";
import { startMock, type Mock } from "../mock-daemon.ts";

const seat = (name: string, identity: string) => ({ name, role: "eng-platform", identity, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle" });
const row = (page: Page, label: string) => page.getByRole("tab", { name: new RegExp(`^${label}`) });
const count = async (page: Page, label: string) => Number(/(\d+) running/.exec((await row(page, label).textContent()) ?? "")?.[1] ?? NaN);

let server: Mock | undefined;

test.beforeEach(async ({ page }, info) => {
  test.skip(kindOf(info) !== "desktop", "the host list is the same list in the phone's menu");
  const solo = await startMock({ sessions: [seat("eng-platform-solo-ox", "Solo-Ox")] });
  server = solo;
  const address = `${solo.url.replace(/^http/, "ws")}/`;
  await page.addInitScript((saved) => localStorage.setItem("aterm.hosts.v1", saved), JSON.stringify([{ label: "server", address }]));
  await page.clock.install();
});

test.afterEach(async () => {
  await server?.stop();
  server = undefined;
});

test("each host's row keeps its own count, whichever host is selected", async ({ bed, mock }) => {
  await bed.page.goto("/");
  await row(bed.page, "this Mac").click();
  await expect(row(bed.page, "this Mac")).toContainText(/\d+ running/);
  await expect(row(bed.page, "server")).toContainText("1 running");
  const mac = await count(bed.page, "this Mac");
  expect(mac).toBeGreaterThan(1);

  await row(bed.page, "server").click();
  await expect(row(bed.page, "server")).toContainText("1 running");
  await expect(row(bed.page, "this Mac"), "the host not selected keeps its own count").toContainText(`${mac} running`);

  // A seat starts on the Mac while the server is selected.
  mock.addSession(seat("eng-platform-late-ox", "Late-Ox"));
  await bed.page.clock.fastForward(16_000);
  await expect(row(bed.page, "this Mac"), "its row counts the new seat without being selected").toContainText(`${mac + 1} running`);

  await row(bed.page, "this Mac").click();
  server!.addSession(seat("eng-platform-late-goose", "Late-Goose"));
  await bed.page.clock.fastForward(16_000);
  await expect(row(bed.page, "server")).toContainText("2 running");
  await expect(row(bed.page, "this Mac")).toContainText(`${mac + 1} running`);
});
