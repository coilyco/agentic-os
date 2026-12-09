// Journey: a seat asked for a guarded action, and the app brings it up full screen,
// focused, before anything else. Approve and Deny are each signed (COI-3960).
import type { Page } from "@playwright/test";
import { expect, test } from "../harness.ts";

test.use({ mockOptions: { approvals: true } });

// The app's devicekey plugin, as a page sees it. `sign_approval` is the approval prefix's
// own command. `broken` makes it refuse, as an app built before it would.
async function plugin(page: Page, broken = false): Promise<void> {
  await page.addInitScript((refuse) => {
    const w = window as unknown as { __TAURI__: unknown; signed: string[] };
    w.signed = [];
    w.__TAURI__ = {
      core: {
        invoke: async (command: string) => {
          if (!command.startsWith("plugin:devicekey|")) return null;
          if (command.endsWith("status")) return { enrolled: true, key_id: "k1", biometric: "ready" };
          w.signed.push(command);
          if (refuse && command.endsWith("sign_approval")) throw new Error("Command sign_approval not found");
          return { key_id: "k1", signature: "SIG" };
        },
      },
    };
  }, broken);
}

const signed = (page: Page) => page.evaluate(() => (window as unknown as { signed: string[] }).signed);

test("an approval comes up first and focused, and Approve signs with the app's approval command", async ({ page, mock, bed }) => {
  mock.openApproval({ id: "ap1" });
  await plugin(page);
  await page.goto("/");
  await page.getByRole("tab", { name: /this Mac/ }).click();
  const prompt = page.getByRole("alertdialog", { name: "Approve passkey enroll?" });
  await expect(prompt).toBeVisible();
  await expect(prompt).toContainText("Mint a passkey enrollment code that expires in 10 minutes");
  await expect(prompt).toContainText("Asked by Imp-Dragonfly.");
  await expect(prompt.getByRole("heading", { name: "Approve passkey enroll?" }), "the prompt takes focus, on its heading").toBeFocused();
  // The countdown ticks, so it is masked.
  await bed.step("prompt", { mask: [prompt.locator(".left")] });

  await prompt.getByRole("button", { name: "Approve" }).click();
  await expect(prompt).toHaveCount(0);
  await expect(page.getByRole("status").filter({ hasText: "Approved. The seat can go on." })).toBeVisible();
  expect(mock.approvalAnswers).toEqual([{ approval_id: "ap1", approve: true, key_id: "k1", signature: "SIG" }]);
  expect(await signed(page), "the unlock command never signs an approval").toEqual(["plugin:devicekey|sign_approval"]);
});

test("Deny is signed too, and Not now or Escape puts the prompt off without answering", async ({ page, mock }) => {
  mock.openApproval({ id: "ap1" });
  mock.openApproval({ id: "ap2", expiresInMs: 600_000 });
  await plugin(page);
  await page.goto("/");
  await page.getByRole("tab", { name: /this Mac/ }).click();
  const prompt = page.getByRole("alertdialog");
  await expect(prompt).toContainText("1 of 2 waiting");

  await page.keyboard.press("Escape");
  await expect(prompt, "the next one comes up").toContainText("this Mac");
  await expect(prompt).not.toContainText("1 of 2");
  await prompt.getByRole("button", { name: "Not now" }).click();
  await expect(prompt).toHaveCount(0);
  expect(mock.approvalAnswers).toEqual([]);

  // A reload brings back what is pending, over the page, and Deny sends a signed no.
  await page.reload();
  await page.getByRole("alertdialog").getByRole("button", { name: "Deny" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Denied. Nothing changed." })).toBeVisible();
  expect(mock.approvalAnswers[0]).toMatchObject({ approval_id: "ap1", approve: false, key_id: "k1" });
});

test("an app that cannot sign an approval says so in words, and nothing is answered", async ({ page, mock }) => {
  mock.openApproval({ id: "ap1" });
  await plugin(page, true);
  await page.goto("/");
  await page.getByRole("tab", { name: /this Mac/ }).click();
  const prompt = page.getByRole("alertdialog");
  await prompt.getByRole("button", { name: "Approve" }).click();
  await expect(prompt.getByRole("alert")).toBeVisible();
  await expect(prompt.getByRole("button", { name: "Approve" }), "the buttons come back for another try").toBeEnabled();
  expect(mock.approvalAnswers).toEqual([]);
});

// The prompt stays up until the key answers, so signing never settles here (COI-4192).
for (const [device, agent, says] of [
  ["Mac", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko)", "Waiting for Touch ID."],
  ["phone", "Mozilla/5.0 (Linux; Android 15; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Mobile Safari/537.36", "Waiting for your fingerprint or passkey."],
] as const) {
  test.describe(`on a ${device}`, () => {
    test.use({ userAgent: agent });

    test(`while the key is asked, an approval says "${says}"`, async ({ page, mock }, info) => {
      mock.openApproval({ id: "ap1" });
      await page.addInitScript(() => {
        (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
          core: {
            invoke: async (command: string) => {
              if (!command.startsWith("plugin:devicekey|")) return null;
              if (command.endsWith("status")) return { enrolled: true, key_id: "k1", biometric: "ready" };
              return new Promise(() => {});
            },
          },
        };
      });
      await page.goto("/");
      await page.getByRole("tab", { name: /this Mac/ }).click();
      const prompt = page.getByRole("alertdialog");
      await prompt.getByRole("button", { name: "Approve" }).click();
      await expect(prompt.getByRole("status")).toHaveText(says);
      await page.screenshot({ path: info.outputPath(`waiting-${device}.png`) });
      if (device === "Mac") expect(await prompt.innerText()).not.toMatch(/fingerprint|\bphone\b/i);
    });
  });
}
