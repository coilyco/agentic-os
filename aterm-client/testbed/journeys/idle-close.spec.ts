// COI-3488: a fully idle seat shows Close in its own view, never on its row. A seat that
// works, waits on background work, asks, holds a message or is silent about it does not.
import type { Page, TestInfo } from "@playwright/test";
import { expect, kindOf, SEATS, test, seatEntry } from "../harness.ts";
import type { SessionSpec } from "../mock-daemon.ts";

const seat = (n: string, identity: string, extra: Record<string, unknown> = {}) => ({
  name: `eng-platform-${n}`,
  role: "eng-platform",
  identity,
  seat: "claude",
  ready: true,
  bracketed_paste: true,
  kai_drafting: false,
  pending: 0,
  scene: "claude-idle",
  state: "idle",
  ref: `${n.padEnd(8, "0")}`.slice(0, 8),
  background: 0,
  ...extra,
});
const { background: _none, ...impSeat } = seat("imp", SEATS.imp.name, { role: "frontend-eng" });
const imp = { ...impSeat, name: SEATS.imp.id };
const SESSIONS = ([
  imp,
  seat("calm0001", "Calm-Ox"),
  seat("busy0001", "Busy-Ox", { state: "busy" }),
  seat("ci000001", "Ci-Ox", { background: 1 }),
  (({ background: _b, ...rest }) => rest)(seat("silent01", "Silent-Ox")),
  seat("queued01", "Queued-Ox", { pending: 1 }),
  seat("asks0001", "Asks-Ox"),
  seat("draft001", "Draft-Ox", { refuse_close: "Draft-Ox holds Kai's unsent draft. Close it with --force." }),
  seat("push0001", "Push-Ox", { unpushed: true }),
] as unknown) as SessionSpec[];

const ask = {
  type: "ask",
  ask: { id: "ask-1", session: "eng-platform-asks0001", header: "Scope", question: "Merge it?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
};

const openSeats = async (page: Page, phone: boolean) => {
  if (phone) await page.getByRole("button", { name: /Seats, starting a seat, hosts and settings/ }).click();
};
// Close sits inside the seat: the desktop header, or the phone's seat menu (left open).
const visit = async (page: Page, phone: boolean, name: string) => {
  if (phone && !(await page.locator("#sidebar-menu").isVisible())) await openSeats(page, true);
  await page.getByRole("tab", { name: new RegExp(name) }).first().click();
  await expect(page.getByRole("heading", { name, level: 1 })).toBeAttached();
  await openSeats(page, phone);
};
const ownClose = (page: Page, phone: boolean, name: string) =>
  phone ? page.locator("#sidebar-menu .close-seat").filter({ hasText: `Close ${name}` }) : page.locator("header").getByRole("button", { name: `Close ${name}` });
const desktopOnly = (info: TestInfo) => test.skip(kindOf(info) !== "desktop", "a phone closes from the seat menu and a sheet (COI-3913)");

test.describe("close a fully idle seat", () => {
  test.use({ mockOptions: { sessions: SESSIONS } });

  test("Close shows inside the seats that are fully idle and no others, and never on a row", async ({ bed }, info) => {
    const phone = kindOf(info) === "phone";
    await bed.openSeat(SEATS.imp);
    bed.mock.push(ask);
    await openSeats(bed.page, phone);
    await expect(bed.page.getByRole("tab", { name: /Asks-Ox/ }).first()).toBeVisible();
    await expect(bed.page.locator(".seat-row").getByRole("button", { name: /^Close / }), "no row carries Close").toHaveCount(0);
    await bed.step("rows", { compare: false });
    for (const name of ["Calm-Ox", "Draft-Ox", "Push-Ox"]) {
      await visit(bed.page, phone, name);
      await expect(ownClose(bed.page, phone, name)).toBeVisible();
    }
    for (const name of ["Busy-Ox", "Ci-Ox", "Silent-Ox", "Queued-Ox", "Asks-Ox"]) {
      await visit(bed.page, phone, name);
      await expect(ownClose(bed.page, phone, name), `${name} is not fully idle`).toHaveCount(0);
    }
  });

  test("a tap asks first, Keep leaves the seat, Close it ends it by name and ref and says how to bring it back", async ({ bed }, info) => {
    desktopOnly(info);
    await bed.openSeat(SEATS.imp);
    await visit(bed.page, false, "Calm-Ox");
    await ownClose(bed.page, false, "Calm-Ox").click();
    await expect(bed.page.getByRole("group", { name: "Close Calm-Ox?" })).toBeVisible();
    expect(bed.mock.closes, "one tap closes nothing").toEqual([]);
    await bed.step("asking", { compare: false });
    await bed.page.getByRole("button", { name: "Keep" }).click();
    await expect(ownClose(bed.page, false, "Calm-Ox")).toBeVisible();
    await ownClose(bed.page, false, "Calm-Ox").click();
    await bed.page.getByRole("button", { name: "Close it" }).click();
    await expect.poll(() => bed.mock.closes).toEqual(["eng-platform-calm0001@calm0001"]);
    await expect(bed.page.getByRole("tab", { name: /Calm-Ox/ })).toHaveCount(0);
    await expect(bed.page.getByRole("status").filter({ hasText: /Closed Calm-Ox\. Reopen it to pick its conversation up again, or start Platform Engineer fresh from Start\./ })).toBeVisible();
    await bed.step("closed", { compare: false });
  });

  test("the daemon's refusal is said and the seat stays", async ({ bed }, info) => {
    desktopOnly(info);
    await bed.openSeat(SEATS.imp);
    await visit(bed.page, false, "Draft-Ox");
    await ownClose(bed.page, false, "Draft-Ox").click();
    await bed.page.getByRole("button", { name: "Close it" }).click();
    await expect(bed.page.getByRole("status").filter({ hasText: /Not closed\. Draft-Ox holds Kai's unsent draft/ })).toBeVisible();
    await expect(bed.page.getByRole("tab", { name: /Draft-Ox/ }).first()).toBeVisible();
    await bed.step("refused", { compare: false });
  });

  test("commits on no remote are said first, and Close anyway is the person's second decision", async ({ bed }, info) => {
    desktopOnly(info);
    await bed.openSeat(SEATS.imp);
    await visit(bed.page, false, "Push-Ox");
    await ownClose(bed.page, false, "Push-Ox").click();
    await bed.page.getByRole("button", { name: "Close it" }).click();
    await expect(bed.page.getByRole("status").filter({ hasText: /Not closed\. Push-Ox holds commits on no remote\./ })).toBeVisible();
    expect(bed.mock.forced, "the first close was not forced").toEqual([]);
    await expect(bed.page.getByRole("tab", { name: /Push-Ox/ }).first()).toBeVisible();
    await bed.step("unpushed", { compare: false });
    await bed.page.getByRole("button", { name: "Close anyway" }).click();
    await expect.poll(() => bed.mock.forced).toEqual(["eng-platform-push0001@push0001"]);
    await expect(bed.page.getByRole("tab", { name: /Push-Ox/ })).toHaveCount(0);
  });

  test("Reopen brings the closed seat back under a fresh name and opens it", async ({ bed }, info) => {
    desktopOnly(info);
    await bed.openSeat(SEATS.imp);
    await visit(bed.page, false, "Calm-Ox");
    await ownClose(bed.page, false, "Calm-Ox").click();
    await bed.page.getByRole("button", { name: "Close it" }).click();
    await bed.page.getByRole("button", { name: "Reopen" }).click();
    await expect.poll(() => bed.mock.reopens).toEqual(["eng-platform-calm0001@calm0001"]);
    await expect(bed.page.getByRole("heading", { name: "Calm-Ox", level: 1 })).toBeAttached();
    await bed.step("reopened", { compare: false });
  });

  test("in its own view a fully idle seat has Close", async ({ bed }, info) => {
    desktopOnly(info);
    await bed.page.goto("/");
    await bed.page.getByRole("tab", { name: /this Mac/ }).click();
    await seatEntry(bed.page, /Calm-Ox/).click();
    await expect(bed.page.getByRole("heading", { name: "Calm-Ox", level: 1 })).toBeAttached();
    const own = bed.page.locator("header").getByRole("button", { name: "Close Calm-Ox" });
    await expect(own).toBeVisible();
    await bed.step("own-view", { compare: false });
    await own.click();
    await bed.page.getByRole("button", { name: "Close it" }).click();
    await expect.poll(() => bed.mock.closes).toEqual(["eng-platform-calm0001@calm0001"]);
  });

  // COI-3913: on a phone no Close row sits under the header. Close is in the seat menu,
  // and a bottom sheet asks, with Keep as the default.
  const openOwn = async (bed: import("../harness.ts").Bed, name: string) => {
    await bed.page.goto("/");
    await bed.page.getByRole("tab", { name: /this Mac/ }).click();
    await seatEntry(bed.page, new RegExp(name)).click();
    await expect(bed.page.getByRole("heading", { name, level: 1 })).toBeAttached();
  };
  const fromMenu = async (bed: import("../harness.ts").Bed, name: string) => {
    await expect(bed.page.locator("header").getByRole("button", { name: /^Close/ }), "a Close row under the header").toHaveCount(0);
    await openSeats(bed.page, true);
    await bed.page.locator(".close-seat").filter({ hasText: `Close ${name}` }).click();
    return bed.page.getByRole("dialog", { name: `Close ${name}?` });
  };

  test("on a phone Close is in the seat menu, and a sheet asks with Keep first", async ({ bed }, info) => {
    test.skip(kindOf(info) !== "phone", "the sheet is a phone's");
    await openOwn(bed, "Calm-Ox");
    const sheet = await fromMenu(bed, "Calm-Ox");
    await expect(sheet).toBeVisible();
    await expect(sheet.getByRole("button", { name: "Keep" }), "Keep is the default").toBeFocused();
    const keep = (await sheet.getByRole("button", { name: "Keep" }).boundingBox())!;
    const close = (await sheet.getByRole("button", { name: "Close", exact: true }).boundingBox())!;
    expect(keep.x, "Keep sits on the thumb side").toBeGreaterThan(close.x);
    expect(keep.y + keep.height, "the sheet sits at the bottom").toBeGreaterThan(bed.page.viewportSize()!.height * 0.75);
    await bed.step("close-sheet", { compare: false });
    expect(bed.mock.closes, "the menu entry closes nothing by itself").toEqual([]);
    await bed.page.keyboard.press("Enter");
    await expect(sheet).toHaveCount(0);
    expect(bed.mock.closes, "Keep closes nothing").toEqual([]);
    await (await fromMenu(bed, "Calm-Ox")).getByRole("button", { name: "Close", exact: true }).click();
    await expect.poll(() => bed.mock.closes).toEqual(["eng-platform-calm0001@calm0001"]);
  });

  test("on a phone the sheet says why the daemon refused", async ({ bed }, info) => {
    test.skip(kindOf(info) !== "phone", "the sheet is a phone's");
    await openOwn(bed, "Draft-Ox");
    const sheet = await fromMenu(bed, "Draft-Ox");
    await sheet.getByRole("button", { name: "Close", exact: true }).click();
    await expect(sheet.getByRole("alert")).toContainText("Draft-Ox holds Kai's unsent draft");
    await bed.step("close-refused", { compare: false });
    await sheet.getByRole("button", { name: "Dismiss" }).click();
    await expect(sheet).toHaveCount(0);
    await expect(bed.page.getByRole("heading", { name: "Draft-Ox", level: 1 })).toBeAttached();
  });
});
