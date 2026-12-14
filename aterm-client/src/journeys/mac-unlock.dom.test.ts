// COI-4784: the Mac's host page offers Unlock only while the device is locked, and only
// the click itself asks the plugin for a key it may have to show a dialog for.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  delete (navigator as { userAgent?: string }).userAgent;
  delete (window as unknown as { __TAURI__?: object }).__TAURI__;
});

const MAC_APP = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko)";

it("unlocks in one click, then stops offering to", async () => {
  bed = await startBed({ lock: true });
  Object.defineProperty(navigator, "userAgent", { value: MAC_APP, configurable: true });
  const calls: string[] = [];
  (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
    core: {
      invoke: async (command: string, args?: { read?: boolean }) => {
        if (!command.startsWith("plugin:devicekey|")) return null;
        const name = command.split("|")[1]!;
        calls.push(args?.read ? `${name} for use` : name);
        if (name === "status") return { enrolled: true, key_id: args?.read ? "k1" : null, biometric: "ready" };
        return { key_id: "k1", signature: "SIG" };
      },
    },
  };
  await bed.load();
  fireEvent.click(await bed.host());
  // A tailnet-listed host keeps its full page once unlocked, where Kai saw both.
  const { selectedHost } = await import("../lib/app.svelte");
  (await until(() => selectedHost(), "the host")).found = true;
  const button = () => screen.queryByRole("button", { name: "Unlock with Touch ID" });
  fireEvent.click(await until(button, "the Unlock button"));
  await until(() => screen.queryByText("Typing is on for this device."), "the unlocked page");
  await until(() => !button(), "the button to go once nothing is locked");
  expect(calls.filter((call) => call !== "status")).toEqual(["status for use", "sign"]);
  // An enrolled Mac that can type is offered a replacement, not told it has no key.
  expect(screen.queryByText(/No key yet/)).toBeNull();
  expect(screen.getByText("Set this Mac's key up again with a code")).toBeTruthy();
});
