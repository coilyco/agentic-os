// Journey: the Mac app's unlock says Mac and Touch ID, never phone (COI-4111). The page
// gets the Mac app's WebKit user agent and a key plugin that answers as the Mac's does.
import { expect, test as base } from "@playwright/test";
import { SEATS, seatEntry } from "../harness.ts";
import { startMock, type Mock } from "../mock-daemon.ts";

const MAC_APP = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko)";

const test = base.extend<{ mock: Mock }>({
  mock: async ({}, use) => {
    const mock = await startMock({ lock: true });
    await use(mock);
    await mock.stop();
  },
  baseURL: async ({ mock }, use) => {
    await use(mock.url);
  },
});
test.use({ userAgent: MAC_APP });

// What each answer of the Mac's key plugin reads as. The key is software (COI-4187).
const CASES = {
  unsupported: { says: "This Mac cannot ask for Touch ID or a login password, so it can watch but not type. The Treehouse app on an Android device can type.", enrolled: false, offered: false },
  none_enrolled: { says: "This Mac has no login password, so it cannot ask for one. Set a login password in System Settings, then come back.", enrolled: false, offered: false },
  invalidated: { says: "This Mac's key is gone from its keychain, so it stopped working. Set it up again with a new code.", enrolled: true, offered: true },
  ready: { says: "Your Mac asks for Touch ID or its login password.", enrolled: true, offered: true },
} as const;

for (const [biometric, want] of Object.entries(CASES)) {
  test(`a Mac whose key plugin answers ${biometric} never says phone`, async ({ page }, info) => {
    await page.addInitScript(([answer, enrolled]) => {
      (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
        core: {
          invoke: async (command: string) => {
            if (!command.startsWith("plugin:devicekey|")) return null;
            if (command.endsWith("status")) return { enrolled, key_id: enrolled ? "k1" : null, biometric: answer };
            throw { code: answer, message: "stub" };
          },
        },
      };
    }, [biometric, want.enrolled] as const);

    await page.goto("/");
    await page.getByRole("tab", { name: /this Mac/ }).click();
    await seatEntry(page, SEATS.imp.name).click();
    await expect(page.getByText("This device is locked. It can watch, and types after you unlock it with Touch ID or your login password.").first()).toBeVisible();
    await expect(page.getByText(want.says).first()).toBeVisible();
    if (biometric === "ready") {
      await expect(page.getByRole("button", { name: "Unlock with Touch ID" }).first()).toBeVisible();
    } else if (want.offered) {
      await expect(page.getByRole("button", { name: "Set up key" }).first(), "a key that stopped working is set up again").toBeVisible();
    } else {
      await expect(page.getByRole("button", { name: "Set up key" }), "a Mac that cannot ask is never offered a code it would spend").toHaveCount(0);
    }
    await page.screenshot({ path: info.outputPath(`mac-${biometric}.png`) });
    const body = await page.locator("body").innerText();
    expect(body, "no screen on the Mac says phone").not.toMatch(/\bphone\b/i);
    expect(body, "no screen on the Mac says fingerprint").not.toMatch(/fingerprint/i);
  });
}
