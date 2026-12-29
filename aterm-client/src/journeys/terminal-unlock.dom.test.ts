// A phone on the tailnet is refused a shell until its passkey assertion is fresh, so the
// refused pane offers the passkey and asks again once it is given (COI-6219, COI-6224).
// The daemon half is its own tests, so the connection here is a recorder.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import "./bed.ts"; // its stubs shut every way out but a mock daemon, which this test never dials
import TerminalPane from "../components/TerminalPane.svelte";
import { app } from "../lib/app.svelte";
import type { HostConnection, Session } from "../lib/protocol";

vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));

const session = { id: "s1", identity: "Imp-Dragonfly" } as Session;
const REFUSAL = "A terminal on the host needs this device's passkey first.";
let mounted: ReturnType<typeof mount> | undefined;
let target: HTMLElement;
let open: ReturnType<typeof vi.fn>;
let assert: ReturnType<typeof vi.fn>;

beforeEach(() => {
  open = vi.fn();
  assert = vi.fn(async () => {});
  app.terminalSupport = "yes";
  app.terminalsLoaded = true;
  app.terminals = [];
  app.terminalOpening = {};
  app.terminalClosed = [];
  app.typing = { allowed: true };
  app.terminalRefusals = { s1: REFUSAL };
  app.terminalUnlock = { s1: "ready" };
  app.terminalUnlockNote = {};
  app.connection = { terminals: { open, close: vi.fn() }, passkey: { enroll: vi.fn(), assert } } as unknown as HostConnection;
});
afterEach(() => {
  if (mounted) void unmount(mounted);
  mounted = undefined;
  target?.remove();
  app.connection = null;
  app.terminalRefusals = {};
  app.terminalUnlock = {};
});

function show(): void {
  target = document.body.appendChild(document.createElement("div"));
  mounted = mount(TerminalPane, { target, props: { session, accent: "#fff" } });
  flushSync();
}
const button = (name: string) => [...target.querySelectorAll("button")].find((each) => each.textContent === name);

it("says why, and offers the passkey in place of a retry that would be refused again", () => {
  show();
  expect(target.textContent).toContain(REFUSAL);
  expect(button("Unlock with passkey")).toBeDefined();
  expect(button("Try again")).toBeUndefined();
});

it("asserts the passkey, then asks for the shell again", async () => {
  show();
  button("Unlock with passkey")!.click();
  await vi.waitFor(() => expect(open).toHaveBeenCalledWith("s1"));
  expect(assert).toHaveBeenCalledTimes(1);
  expect(assert.mock.invocationCallOrder[0]).toBeLessThan(open.mock.invocationCallOrder[0]!);
});

it("keeps the button and says what failed, without asking for a shell", async () => {
  assert.mockRejectedValue(new Error("No passkey is enrolled for this device."));
  show();
  button("Unlock with passkey")!.click();
  await tick();
  await vi.waitFor(() => expect(target.textContent).toContain("No passkey is enrolled for this device."));
  expect(open).not.toHaveBeenCalled();
  expect((button("Unlock with passkey") as HTMLButtonElement).disabled).toBe(false);
});

it("leaves Try again where the connection has no passkey to give", () => {
  app.connection = { terminals: { open, close: vi.fn() } } as unknown as HostConnection;
  show();
  expect(button("Unlock with passkey")).toBeUndefined();
  expect(button("Try again")).toBeDefined();
});
