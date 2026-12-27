// COI-4027: dead seats once rode in a phone's seat bar and stretched it into a band.
// The dead list is gone since COI-4473, and jsdom has no layout, so this holds the rest:
// one chip per live seat in the bar, no dead seat listed, and the shell resting so the
// host's page goes first.
import { afterEach, expect, it } from "vitest";
import { screen, startBed, until, type Bed } from "./bed.ts";
import type { SessionSpec } from "../testing/mock-daemon.ts";

let bed: Bed;
afterEach(() => bed.stop());

const seat = (role: string, identity: string): SessionSpec => ({
  name: `${role}-${identity.toLowerCase()}`,
  role,
  identity,
  seat: "claude",
  ready: true,
  bracketed_paste: true,
  kai_drafting: false,
  pending: 0,
  scene: "claude-idle",
});

it("a locked phone host keeps its seat bar to one chip per live seat, and lists no dead seat", async () => {
  bed = await startBed({
    device: "phone",
    lock: true,
    deadSeats: 8,
    pinnedRoles: ["prod-director"],
    sessions: [seat("prod-director", "Jaunty-Griffin"), seat("prod-director", "Calm-Griffin")],
  });
  await bed.reload();
  await bed.pickHost();
  const shell = await until(() => document.querySelector<HTMLElement>(".shell.resting"), "the shell resting, since no seat is open and no overview shows");
  const bar = await until(() => shell.querySelector<HTMLElement>(".seats"), "the seat bar");
  await until(() => bar.textContent?.includes("Jaunty-Griffin") && bar.textContent.includes("Calm-Griffin"), "both pinned chips in the bar");

  expect(bar.querySelectorAll("button, [role=tab]").length, "one chip for each live seat").toBe(2);
  expect(document.body.textContent, "no dead seat is listed anywhere on the page").not.toMatch(/Dead-\d/);
  expect(shell.querySelector("main"), "the host's own page is in the shell").not.toBeNull();
});
