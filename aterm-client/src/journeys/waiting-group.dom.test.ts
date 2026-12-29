// COI-6293: a seat that asks moves into Waiting with its ask title on the row, and leaves
// when the ask is answered or withdrawn.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";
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
const ROSTER = [seat("ask10001", "First-Ox", { activity: "Rebuilding the gate", activity_age_seconds: 30, last_reply: "Pushed the branch." }), seat("ask20001", "Second-Ox"), seat("busy0001", "Busy-Ox", { ready: false, activity: "Rebuilding the gate", activity_age_seconds: 30 }), seat("calm0001", "Calm-Ox")];

const ask = (id: string, session: string, question: string) => ({
  type: "ask",
  ask: { id, session, header: "Merge", question, options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
});

const QUESTIONS = { first: "Merge the retry fix into main?", second: "Which host should the daemon log to?" };

it.each(["desktop", "phone"] as const)("an ask moves its seat into Waiting with the ask title on the row, and answering it sends the seat out, on a %s", async (device) => {
  bed = await startBed({ device, sessions: ROSTER });
  await bed.load();
  fireEvent.click(await bed.host());
  const overview = await screen.findByRole("region", { name: "Seats" });
  const headings = () => within(overview).queryAllByRole("heading", { level: 2 }).map((each) => each.textContent ?? "").filter((text) => !/^Waiting on you/.test(text));
  const waiting = () => [...overview.querySelectorAll<HTMLElement>('section[data-group="needs"] li')];
  await until(() => /^Working/.test(headings()[0] ?? ""), "Working to lead while no one asks");
  expect(waiting()).toHaveLength(0);

  bed.mock.push(ask("ask-1", "eng-platform-ask10001", QUESTIONS.first));
  bed.mock.push(ask("ask-2", "eng-platform-ask20001", QUESTIONS.second));
  await until(() => /^Waiting 2/.test(headings()[0] ?? ""), "Waiting 2 above everything else");
  expect(headings().map((each) => each.replace(/ \d+$/, ""))).toEqual(["Waiting", "Working", "Done"]);
  const rows = waiting();
  expect(rows).toHaveLength(2);
  const row = (name: string) => rows.find((each) => each.textContent?.includes(name))!;
  expect(row("First-Ox").textContent, "the ask title replaces the activity line").toContain(QUESTIONS.first);
  expect(row("Second-Ox").textContent).toContain(QUESTIONS.second);
  expect(row("First-Ox").textContent).not.toContain("asking you");
  expect(overview.querySelector('section[data-group="working"] li')?.textContent, "a working seat stays under Working").toContain("Busy-Ox");

  bed.mock.push({ type: "asked", ask_id: "ask-1", state: "answered", picks: [0] });
  await until(() => waiting().length === 1, "the answered seat to leave Waiting");
  expect(waiting()[0]!.textContent).toContain("Second-Ox");
  expect(overview.querySelector('section[data-group="done"]')?.textContent, "the answered seat lands under Done").toContain("First-Ox");

  bed.mock.push({ type: "asked", ask_id: "ask-2", state: "cancelled" });
  await until(() => waiting().length === 0 && !/^Waiting/.test(headings()[0] ?? ""), "Waiting to go when no ask is open");
}, 30_000);
