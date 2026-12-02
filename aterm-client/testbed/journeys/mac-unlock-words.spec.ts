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

for (const biometric of ["unsupported", "ready"] as const) {
  test(`a Mac whose key plugin answers ${biometric} never says phone`, async ({ page }, info) => {
    await page.addInitScript((answer) => {
      (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
        core: {
          invoke: async (command: string) => {
            if (!command.startsWith("plugin:devicekey|")) return null;
            if (command.endsWith("status")) return { enrolled: answer === "ready", key_id: answer === "ready" ? "k1" : null, biometric: answer };
            throw { code: answer, message: "stub" };
          },
        },
      };
    }, biometric);

    await page.goto("/");
    await page.getByRole("tab", { name: /this Mac/ }).click();
    await seatEntry(page, SEATS.imp.name).click();
    await expect(page.getByText("This device is locked. It can watch, and types after you unlock it with Touch ID or your login password.").first()).toBeVisible();
    if (biometric === "ready") {
      await expect(page.getByRole("button", { name: "Unlock with Touch ID" }).first()).toBeVisible();
      await expect(page.getByText("Your Mac asks for Touch ID or its login password.").first()).toBeVisible();
    } else {
      await expect(page.getByText("Treehouse for the Mac cannot hold a Touch ID key yet, so this Mac can watch but not type. The Treehouse app on an Android device can type for now.").first()).toBeVisible();
      await expect(page.getByRole("button", { name: "Set up key" }), "a Mac that cannot ask is never offered a code it would spend").toHaveCount(0);
    }
    await page.screenshot({ path: info.outputPath(`mac-${biometric}.png`) });
    expect(await page.locator("body").innerText(), "no screen on the Mac says phone").not.toMatch(/\bphone\b/i);
  });
}
