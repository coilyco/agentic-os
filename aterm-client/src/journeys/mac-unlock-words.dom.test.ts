// The Mac app's unlock says Mac and Touch ID, never phone (COI-4111). The page gets the
// Mac app's WebKit user agent and a key plugin that answers as the Mac's does.
import { afterEach, expect, it } from "vitest";
import { screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  delete (navigator as { userAgent?: string }).userAgent;
  delete (window as unknown as { __TAURI__?: object }).__TAURI__;
});

const MAC_APP = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko)";

// What each answer of the Mac's key plugin reads as. The key is software (COI-4187).
const CASES = {
  unsupported: { says: "This Mac cannot ask for Touch ID or a login password, so it can watch but not type. The Treehouse app on an Android device can type.", enrolled: false, offered: false },
  none_enrolled: { says: "This Mac has no login password, so it cannot ask for one. Set a login password in System Settings, then come back.", enrolled: false, offered: false },
  invalidated: { says: "This Mac's key is gone from its keychain, so it stopped working. Set it up again with a new code.", enrolled: true, offered: true },
  ready: { says: "Your Mac asks for Touch ID or its login password. Right after an app update it asks for the password.", enrolled: true, offered: true },
} as const;

it.each(Object.entries(CASES))("never says phone when the Mac's key plugin answers %s", async (biometric, want) => {
  bed = await startBed({ lock: true });
  Object.defineProperty(navigator, "userAgent", { value: MAC_APP, configurable: true });
  (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
    core: {
      invoke: async (command: string) => {
        if (!command.startsWith("plugin:devicekey|")) return null;
        if (command.endsWith("status")) return { enrolled: want.enrolled, key_id: want.enrolled ? "k1" : null, biometric };
        throw { code: biometric, message: "stub" };
      },
    },
  };
  await bed.openSeat(SEATS.imp);
  const seen = (words: string) => until(() => screen.queryAllByText(words)[0], words);
  await seen("This device is locked. It can watch, and types after you unlock it with Touch ID or your login password.");
  await seen(want.says);
  const setUp = () => screen.queryAllByRole("button", { name: "Set up key" });
  if (biometric === "ready") await until(() => screen.queryAllByRole("button", { name: "Unlock with Touch ID" })[0], "the Touch ID button");
  else if (want.offered) await until(() => setUp()[0], "a key that stopped working is set up again");
  else expect(setUp(), "a Mac that cannot ask is offered a code it would spend").toHaveLength(0);
  // Without CSS the whole page is "visible", so the words are the unlock card's own.
  const locked = screen.queryAllByText(/^This device is locked/)[0]!;
  const body = (locked.closest("section, form, div[role], aside") ?? locked.parentElement!).textContent ?? "";
  expect(body, "a screen on the Mac says phone").not.toMatch(/\bphone\b/i);
  expect(body, "a screen on the Mac says fingerprint").not.toMatch(/fingerprint/i);
});
