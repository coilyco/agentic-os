// Journey: a locked direct connection (COI-4762). The account's button leads, the code
// is a closed fallback, and no line names an aterm command. 320px is layout, not here.
import { mount, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import { screen } from "./bed.ts";

vi.mock("../lib/treehouse", () => ({ treehouseConfig: () => ({ accountsUrl: "https://accounts.testbed.invalid", brokerUrl: "https://broker.testbed.invalid", hop: true }) }));

let shown: Record<string, unknown> | undefined;
afterEach(() => void (shown && unmount(shown)));

it("leads with the account button and keeps the code closed under it", async () => {
  const { app } = await import("../lib/app.svelte");
  const Unlock = (await import("../components/Unlock.svelte")).default;
  app.hosts = [{ id: "found:ser8", label: "ser8", address: "ser8:1", kind: "daemon", status: { kind: "online", sessionCount: 1 } }];
  app.connection = { deviceKey: { status: async () => ({ enrolled: false, keyId: null, biometric: "ready" }), enroll: async () => {}, assert: async () => {} } } as never;
  Object.assign(app, { attachedHostId: "found:ser8", deviceKeyAvailable: true, typing: { allowed: false, reason: "passkey_required" } });

  const container = document.body.appendChild(document.createElement("div"));
  shown = mount(Unlock, { target: container });
  expect(screen.getByRole("button", { name: "Unlock with your account" })).toBeTruthy();
  const summary = await screen.findByText("Set up a key with a code instead");
  expect((summary.parentElement as HTMLDetailsElement).open).toBe(false);
  expect(container.textContent).toContain("Enter a code from treehouse passkey enroll for ser8.");
  expect(container.textContent).not.toMatch(/aterm|terminal/);
});
