// the Seats view gives pinned seats their own section above Waiting. A pinned
// seat shows there once, whatever its state, and its card still says what it wants.
import { afterEach, expect, it } from "vitest";
import { fireEvent, seatRows, screen, startBed, until, within, type Bed } from "./bed.ts";
import type { SessionSpec } from "../testing/mock-daemon.ts";

let bed: Bed;
afterEach(() => bed.stop());

const seat = (n: string, identity: string, extra: Partial<SessionSpec> = {}): SessionSpec => ({
  name: `eng-platform-${n}`,
  role: "eng-platform",
  identity,
  seat: "claude",
  ready: true,
  bracketed_paste: true,
  kai_drafting: false,
  pending: 0,
  scene: "claude-idle",
  state: "idle",
  ref: n.padEnd(8, "0").slice(0, 8),
  background: 0,
  ...extra,
});
const ROSTER = [
  seat("asks0001", "Asks-Ox"),
  seat("pask0001", "Pinask-Ox"),
  // Not ready is how the client reads a seat as working.
  seat("pbsy0001", "Pinbusy-Ox", { ready: false, activity: "Rebuilding the gate", activity_age_seconds: 30 }),
  seat("calm0001", "Calm-Ox"),
];

const ask = (id: string, session: string) => ({
  type: "ask",
  ask: { id, session, header: "Merge", question: "Merge the fix?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
});

it.each(["desktop", "phone"] as const)("a pinned working seat and a pinned waiting seat both sit in Pinned above Waiting, once each, on a %s", async (device) => {
  bed = await startBed({ device, sessions: ROSTER });
  localStorage.setItem("aterm.pins.v1", JSON.stringify({ pinned: ["eng-platform-pbsy0001", "eng-platform-pask0001"], unpinned: [] }));
  await bed.reload();
  fireEvent.click(await screen.findByRole("tab", { name: /^this Mac/ }));
  const overview = await screen.findByRole("region", { name: "Seats" });
  const headings = () => within(overview).queryAllByRole("heading", { level: 2 }).map((each) => each.textContent ?? "").filter((text) => !/^Waiting on you/.test(text));
  await until(() => /^Pinned/.test(headings()[0] ?? ""), "Pinned to lead");
  bed.mock.push(ask("ask-1", "eng-platform-asks0001"));
  bed.mock.push(ask("ask-2", "eng-platform-pask0001"));
  await until(() => /^Pinned 2/.test(headings()[0] ?? "") && /^Waiting 1/.test(headings()[1] ?? "") && /^Done 1/.test(headings()[2] ?? ""), "Pinned 2, Waiting 1, Done 1");
  expect(headings()).toHaveLength(3);
  const pinned = [...overview.querySelectorAll<HTMLElement>('section[data-group="pinned"] li')];
  expect(pinned).toHaveLength(2);
  const waiting = pinned.find((each) => each.textContent?.includes("Pinask-Ox"))!;
  expect(waiting.querySelector("button")!.getAttribute("aria-label"), "a pinned seat that asks still says Answer").toContain("Answer");
  expect(waiting.getAttribute("data-group")).toBe("needs");
  expect(pinned.find((each) => each.textContent?.includes("Pinbusy-Ox"))?.getAttribute("data-group")).toBe("working");
  for (const name of ["Pinask-Ox", "Pinbusy-Ox"]) {
    expect(seatRows(overview).filter((each) => each.textContent?.includes(name)), `${name} shows more than once`).toHaveLength(1);
  }
  expect(overview.querySelector('section[data-group="needs"] li')?.textContent).toContain("Asks-Ox");
});
