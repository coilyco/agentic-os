// Journey: the enrollment code field (COI-3980). The terminal prints `abcd-2345`.
// In capitals with no dash, or as printed, the field shows the printed form.
import { expect, test as base } from "@playwright/test";
import { SEATS, seatEntry } from "../harness.ts";
import { startMock, type Mock } from "../mock-daemon.ts";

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

for (const [typed, name] of [
  ["ABCD2345", "capitals"],
  ["abcd-2345", "printed"],
] as const) {
  test(`a code typed as ${typed} shows as abcd-2345 and enrolls this phone`, async ({ page, mock }, info) => {
    // The app's key plugin, as a page sees it: no key until the code sets one up.
    await page.addInitScript(() => {
      const w = window as unknown as { __TAURI__: unknown; enrolled: boolean };
      w.enrolled = false;
      w.__TAURI__ = {
        core: {
          invoke: async (command: string) => {
            if (!command.startsWith("plugin:devicekey|")) return null;
            if (command.endsWith("status")) return { enrolled: w.enrolled, key_id: w.enrolled ? "k1" : null, biometric: "ready" };
            if (command.endsWith("enroll")) {
              w.enrolled = true;
              return { key_id: "k1", public_key: "PUB", attestation: ["CERT"] };
            }
            return { key_id: "k1", signature: "SIG" };
          },
        },
      };
    });
    const shot = (step: string) => page.screenshot({ path: info.outputPath(`${name}-${step}.png`) });

    await page.goto("/");
    await page.getByRole("tab", { name: /this Mac/ }).click();
    await seatEntry(page, SEATS.imp.name).click();
    const field = page.getByRole("textbox", { name: "Enrollment code" }).first();
    await expect(field).toBeVisible();
    await expect(field, "the placeholder shows the printed shape").toHaveAttribute("placeholder", "abcd-2345");
    await expect(field, "a phone keyboard does not start in capitals").toHaveAttribute("autocapitalize", "none");
    const submit = page.getByRole("button", { name: "Set up key" }).first();
    await shot("1-empty");

    await field.pressSequentially(typed.slice(0, 6));
    await expect(field).toHaveValue(typed === "ABCD2345" ? "abcd-23" : "abcd-2");
    await expect(submit, "a short code never spends one of the daemon's tries").toBeDisabled();
    await field.pressSequentially(typed.slice(6));
    await expect(field).toHaveValue("abcd-2345");
    await shot("2-typed");

    await field.press("Enter");
    await expect(page.getByText("Read only.").first()).toBeHidden();
    expect(mock.enrollCodes, "the client sends the printed form").toEqual(["abcd-2345"]);
    await shot("3-enrolled");
  });
}

test("Backspace takes a dash the person typed, and a pasted code with spaces lands whole", async ({ page }) => {
  await page.addInitScript(() => {
    (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
      core: { invoke: async (command: string) => (command.endsWith("status") ? { enrolled: false, key_id: null, biometric: "ready" } : null) },
    };
  });
  await page.goto("/");
  await page.getByRole("tab", { name: /this Mac/ }).click();
  await seatEntry(page, SEATS.imp.name).click();
  const field = page.getByRole("textbox", { name: "Enrollment code" }).first();
  await field.pressSequentially("abcd-");
  await expect(field).toHaveValue("abcd-");
  await field.press("Backspace");
  await expect(field).toHaveValue("abcd");
  await field.fill("");
  await field.fill(" AbCd 2345 ");
  await field.dispatchEvent("input");
  await expect(field).toHaveValue("abcd-2345");
});
