// Journey: a locked phone wakes and redials (COI-3305). Inside the resume window the
// unlock holds, with no button and no prompt. After it the button and one prompt return.
// COI-4029: a daemon restart redials and resumes with no visible disconnected state.
import { afterEach, expect, it } from "vitest";
import { fireEvent, pause, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
let prompts = 0;
afterEach(async () => {
  await bed.stop();
  delete (window as unknown as { __TAURI__?: object }).__TAURI__;
});

/** The app's plugin, as a page sees it. Each sign is one fingerprint prompt. */
function plugin(): void {
  prompts = 0;
  (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
    core: {
      invoke: async (command: string) => {
        // Another plugin's call, like the share target's `take`, is not a prompt.
        if (!command.startsWith("plugin:devicekey|")) return null;
        if (command.endsWith("status")) return { enrolled: true, key_id: "k1", biometric: "ready" };
        prompts += 1;
        return { key_id: "k1", signature: "SIG" };
      },
    },
  };
}

const readOnly = () => screen.queryAllByText(/Read only\./)[0];
const unlock = () => screen.queryByRole("button", { name: "Unlock with fingerprint" });

async function toSeat(): Promise<void> {
  bed = await startBed({ lock: true });
  plugin();
  await bed.load();
  fireEvent.click(await bed.host());
  fireEvent.click(await until(() => bed.entry(SEATS.imp), "the seat"));
  await until(readOnly, "the seat's own lock");
  await until(unlock, "the Unlock button");
}

it("keeps an unlock through a redial inside the window, and ends it after", async () => {
  await toSeat();
  fireEvent.click(unlock()!);
  await until(() => !readOnly(), "the lock to lift");
  expect(prompts).toBe(1);

  // The phone locks and wakes: the socket drops and the redial welcome says locked.
  bed.mock.dropClients();
  await until(() => bed.mock.resumes.length === 1, "the resume", 10_000);
  await until(() => !readOnly(), "the lock to stay lifted after a resume");
  expect(prompts).toBe(1);

  // The window ends while the phone is away.
  bed.mock.endResumeWindow();
  bed.mock.dropClients();
  await until(() => screen.queryAllByRole("status").some((s) => s.textContent?.includes("Your unlock ended while this device was away")), "the ended note", 10_000);
  expect(readOnly()).toBeTruthy();
  expect(unlock()).toBeTruthy();
  expect(prompts).toBe(1);

  fireEvent.click(unlock()!);
  await until(() => !readOnly(), "the lock to lift again");
  expect(prompts).toBe(2);
});

it("shows no banner and no Unlock when a restart resumes the unlock, and both when it refuses", async () => {
  await toSeat();
  fireEvent.click(unlock()!);
  await until(() => !readOnly(), "the lock to lift");
  // A recorder notes every look at the banner or an Unlock button.
  const seen = new Set<string>();
  const look = () => {
    if (document.querySelector(".link.shown")) seen.add("banner");
    if ([...document.querySelectorAll("button")].some((button) => /^Unlock/.test(button.textContent?.trim() ?? ""))) seen.add("unlock");
  };
  const watch = new MutationObserver(look);
  watch.observe(document.body, { subtree: true, childList: true, attributes: true, characterData: true });

  bed.mock.dropClients();
  await until(() => bed.mock.resumes.length === 1, "the resume", 10_000);
  // Past the moment the banner would have come up, and the lock with it.
  await pause(1500);
  look();
  expect([...seen], "something says the host went away").toEqual([]);

  bed.mock.endResumeWindow();
  bed.mock.dropClients();
  await until(unlock, "Unlock to return", 10_000);
  await until(() => document.querySelector(".link.shown")?.textContent?.includes("is back"), "the banner");
  watch.disconnect();
});
