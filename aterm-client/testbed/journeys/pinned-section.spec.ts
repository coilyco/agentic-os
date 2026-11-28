// COI-3908: the Seats view gives pinned seats their own section above Needs you. A pinned
// seat shows there once, whatever its state, and its card still says what it wants.
import { expect, kindOf, loadFonts, test } from "../harness.ts";
import type { SessionSpec } from "../mock-daemon.ts";

test.beforeEach(({}, info) => test.skip(kindOf(info) === "landscape", "landscape is its own journey"));

const seat = (n: string, identity: string, extra: Record<string, unknown> = {}) => ({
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
const SEATS = [
  seat("asks0001", "Asks-Ox"),
  seat("pask0001", "Pinask-Ox"),
  // Not ready is how the client reads a seat as working.
  seat("pbsy0001", "Pinbusy-Ox", { ready: false, activity: "Rebuilding the gate", activity_age_seconds: 30 }),
  seat("calm0001", "Calm-Ox"),
] as unknown as SessionSpec[];

const ask = (id: string, session: string) => ({
  type: "ask",
  ask: { id, session, header: "Merge", question: "Merge the fix?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
});

test.use({ mockOptions: { sessions: SEATS } });

test("a pinned working seat and a pinned waiting seat both sit in Pinned above Needs you, once each", async ({ page, mock }, info) => {
  await page.addInitScript(() => {
    localStorage.setItem("aterm.pins.v1", JSON.stringify({ pinned: ["eng-platform-pbsy0001", "eng-platform-pask0001"], unpinned: [] }));
  });
  await page.goto("/");
  await loadFonts(page);
  await page.getByRole("tab", { name: /this Mac/ }).click();
  const overview = page.getByRole("region", { name: "Seats", exact: true });
  await expect(overview.getByRole("heading", { level: 2 }).first()).toHaveText(/^Pinned/);
  mock.push(ask("ask-1", "eng-platform-asks0001"));
  mock.push(ask("ask-2", "eng-platform-pask0001"));
  await expect(overview.getByRole("heading", { level: 2 })).toHaveText([/^Pinned 2/, /^Needs you 1/, /^Done 1/]);
  const pinned = overview.locator('section[data-group="pinned"] li');
  await expect(pinned).toHaveCount(2);
  const waiting = pinned.filter({ hasText: "Pinask-Ox" });
  await expect(waiting, "a pinned seat that asks still says Answer").toContainText("Answer");
  await expect(waiting).toHaveAttribute("data-group", "needs");
  await expect(pinned.filter({ hasText: "Pinbusy-Ox" })).toHaveAttribute("data-group", "working");
  for (const name of ["Pinask-Ox", "Pinbusy-Ox"]) await expect(overview.getByRole("listitem").filter({ hasText: name }), `${name} shows more than once`).toHaveCount(1);
  await expect(overview.locator('section[data-group="needs"] li')).toContainText("Asks-Ox");
  await page.mouse.move(0, 0);
  await page.screenshot({ path: info.outputPath("pinned-section.png") });
});
