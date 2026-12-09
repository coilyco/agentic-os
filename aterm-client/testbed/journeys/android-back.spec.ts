// COI-3736: Android's Back goes up one level, and only the top level closes the app.
// The fake shell acts as Tauri's AppPlugin: a listener, else history, else exit.
import type { Page } from "@playwright/test";
import { expect, kindOf, openSideTab, SEATS, test, type Bed } from "../harness.ts";

test.use({
  userAgent: "Mozilla/5.0 (Linux; Android 15; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Mobile Safari/537.36",
  mockOptions: { approvals: true },
});
test.beforeEach(({}, info) => test.skip(kindOf(info) !== "phone", "the Android app"));

type Shell = { exits: number; removed: number[]; back(): void; held(): boolean };
const shell = <T>(page: Page, read: (s: Shell) => T): Promise<T> => page.evaluate(`(${read})(window.shell)`) as Promise<T>;

async function androidApp(page: Page): Promise<void> {
  await page.addInitScript(() => {
    let listener: (() => void) | null = null;
    let next = 0;
    const removed: number[] = [];
    const shell = {
      exits: 0,
      removed,
      held: () => listener !== null,
      back() {
        if (listener) listener();
        else if ((window as unknown as { navigation: { canGoBack: boolean } }).navigation.canGoBack) history.back();
        else shell.exits += 1;
      },
    };
    Object.assign(window, {
      shell,
      __TAURI__: {
        core: {
          invoke: async (command: string, args?: { channelId?: number }) => {
            if (command === "plugin:app|remove_listener") removed.push(args!.channelId!);
            return null;
          },
          addPluginListener: async (plugin: string, event: string, callback: () => void) => {
            const drop = async (): Promise<void> => {
              listener = null;
            };
            if (plugin !== "app" || event !== "back-button") return { unregister: async (): Promise<void> => {} };
            listener = callback;
            return { channelId: (next += 7), unregister: drop };
          },
        },
      },
    });
  });
}

// The listener moves on the next turn, as the native call does.
async function back(page: Page): Promise<void> {
  await expect.poll(() => shell(page, (s) => s.held()), { message: "the app holds Back" }).toBe(true);
  await shell(page, (s) => s.back());
}

async function atTheTop(bed: Bed): Promise<void> {
  await expect(bed.page.getByRole("region", { name: "Seats", exact: true })).toBeVisible();
  await expect.poll(() => shell(bed.page, (s) => s.held()), { message: "the top level is Android's" }).toBe(false);
  await shell(bed.page, (s) => s.back());
  expect(await shell(bed.page, (s) => s.exits), "Back at the top closes the app").toBe(1);
}

const switcher = (page: Page) => page.getByRole("button", { name: /Seats, starting a seat, hosts and settings/ });

test("three levels deep, each Back goes up one: the sheet's menu, the sheet, then the seat", async ({ bed }) => {
  await androidApp(bed.page);
  await bed.openSeat(SEATS.imp);
  const sheet = bed.page.locator("aside.panel");
  await openSideTab(bed.page, "Messages");
  await sheet.locator("#side-switch").click();
  await expect(bed.page.getByRole("menu", { name: "Side panel views" })).toBeVisible();

  await back(bed.page);
  await expect(bed.page.getByRole("menu", { name: "Side panel views" })).toHaveCount(0);
  await expect(sheet).toHaveAttribute("data-open", "true");
  await back(bed.page);
  await expect(sheet).toHaveAttribute("data-open", "false");
  await expect(bed.page.locator(".xterm-rows").first()).toBeVisible();
  await back(bed.page);
  await atTheTop(bed);
});

test("Back closes the seat menu, then Settings returns to the seat under it", async ({ bed }) => {
  await androidApp(bed.page);
  await bed.openSeat(SEATS.imp);
  await switcher(bed.page).click();
  await back(bed.page);
  await expect(switcher(bed.page)).toHaveAttribute("aria-expanded", "false");

  await switcher(bed.page).click();
  await bed.page.locator("#sidebar-menu").getByRole("button", { name: "Settings" }).click();
  await expect(bed.page.getByRole("heading", { name: "Settings", level: 1 })).toBeVisible();
  await back(bed.page);
  await expect(bed.page.locator(".xterm-rows").first()).toBeVisible();
  await back(bed.page);
  await atTheTop(bed);
});

test("Back closes the composer's suggestion list, mention or emoji, and keeps the draft", async ({ bed }) => {
  await androidApp(bed.page);
  await bed.openSeat(SEATS.imp);
  const field = bed.page.locator("#composer-input");
  for (const [draft, name] of [["ask @", "Live sessions"], ["done :spark", "Emoji"]] as const) {
    await field.fill(draft);
    await expect(bed.page.getByRole("listbox", { name })).toBeVisible();
    await back(bed.page);
    await expect(bed.page.getByRole("listbox", { name })).toHaveCount(0);
    await expect(field).toHaveValue(draft);
    await expect(bed.page.locator(".xterm-rows").first()).toBeVisible();
  }
  await back(bed.page);
  await atTheTop(bed);
});

test("an approval over a seat is put off by Back, and nothing is answered", async ({ bed, mock }) => {
  await androidApp(bed.page);
  await bed.openSeat(SEATS.imp);
  mock.openApproval({ id: "ap1" });
  await expect(bed.page.getByRole("alertdialog")).toBeVisible();
  await back(bed.page);
  await expect(bed.page.getByRole("alertdialog")).toHaveCount(0);
  await expect(bed.page.locator(".xterm-rows").first()).toBeVisible();
  expect(mock.approvalAnswers).toEqual([]);
});

test("a reload clears the listener the old page left, so the top level still closes the app", async ({ bed }) => {
  await androidApp(bed.page);
  await bed.openSeat(SEATS.imp);
  await expect.poll(() => shell(bed.page, (s) => s.held())).toBe(true);
  await bed.page.reload();
  await expect.poll(() => shell(bed.page, (s) => s.removed)).toEqual([7]);
});
