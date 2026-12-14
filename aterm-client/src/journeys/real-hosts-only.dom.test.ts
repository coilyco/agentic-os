// COI-3743: a fresh client lists only real hosts. The shipped build has no Demo host, no
// "Try the demo", and no dev Mock host, and the test bed's daemon is the one row.
import { afterEach, expect, it, vi } from "vitest";
import { screen, startBed, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it("a fresh client lists only the real host, with no demo or mock row", async () => {
  bed = await startBed();
  // Vitest runs as a dev build, where the Mock host lives. The shipped build has none.
  vi.stubEnv("DEV", false);
  vi.stubEnv("PROD", true);
  await bed.reload();
  await screen.findByRole("tab", { name: /^this Mac/ });
  expect(screen.queryByRole("button", { name: "Try the demo" })).toBeNull();
  expect(screen.queryAllByRole("tab", { name: /Demo host|Mock host/ })).toHaveLength(0);
  expect(screen.queryByText(/scripted, (no daemon|dev only)/)).toBeNull();
  expect(document.title).not.toMatch(/^DEMO/);
});
