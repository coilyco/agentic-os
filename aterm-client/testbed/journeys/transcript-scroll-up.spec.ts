// COI-4142: scrolling up a long transcript reaches the first turn with no button.
// Arrivals mid-scroll keep the place and a selection, and Jump to latest returns.
import type { Page } from "@playwright/test";
import { expect, kindOf, SEATS, test, type Bed, pickView } from "../harness.ts";

test.use({ mockOptions: { transcript: true } });

const imp = SEATS.imp.id;
const turn = (n: number) => [
  { id: `p${n}`, kind: "prompt", text: `Question number ${n}, with enough words to take a line or two on a phone.` },
  { id: `t${n}`, kind: "tool", tool: { name: "Bash", class: "shell", summary: `Ran step ${n}`, output: "a\nb\nc", ok: true } },
  { id: `r${n}`, kind: "reply", text: `Answer number ${n}. It says a few things so the row has some height.`, complete: true },
];
// 600 items, twelve pages of the client's 50, and past the 400 it holds.
const TURNS = 200;
const history = Array.from({ length: TURNS }, (_, i) => turn(i + 1)).flat();

const feed = (bed: Bed) => bed.page.locator(".transcript .feed");
const answer = (bed: Bed, n: number) => feed(bed).getByText(`Answer number ${n}.`, { exact: false }).first();
const gap = (bed: Bed) => feed(bed).evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight);

type Mover = (page: Page) => Promise<void>;

/** A wheel on a desktop, a finger on a Chromium phone, a plain scroll on WebKit. */
async function moverFor(bed: Bed, project: string, kind: string): Promise<Mover> {
  const box = (await feed(bed).boundingBox())!;
  const x = Math.round(box.x + box.width / 2);
  if (kind === "desktop") {
    await bed.page.mouse.move(x, box.y + box.height / 2);
    return (page) => page.mouse.wheel(0, -600);
  }
  if (project === "iphone") return (page) => page.locator(".transcript .feed").evaluate((el) => el.scrollBy(0, -600));
  const client = await bed.page.context().newCDPSession(bed.page);
  const y0 = Math.round(box.y + box.height / 4);
  return async () => {
    const touch = (type: "touchStart" | "touchMove" | "touchEnd", y?: number) => client.send("Input.dispatchTouchEvent", { type, touchPoints: y === undefined ? [] : [{ x, y }] });
    await touch("touchStart", y0);
    for (let step = 1; step <= 10; step++) await touch("touchMove", y0 + step * 30);
    await touch("touchEnd");
  };
}

async function scrollToFirstTurn(bed: Bed, project: string, kind: string): Promise<void> {
  await expect(answer(bed, TURNS)).toBeVisible();
  const move = await moverFor(bed, project, kind);
  // A few moves up, then a selection in a reply that arrivals must keep.
  for (let i = 0; i < 4; i++) await move(bed.page);
  await expect(bed.page.getByRole("button", { name: /Jump to latest/ })).toBeVisible();
  // A fling glides on after the finger lifts, so the place is taken once it stops.
  let last = -1;
  await expect.poll(async () => { const now = await feed(bed).evaluate((el) => el.scrollTop); const still = now === last; last = now; return still; }, { intervals: [300], timeout: 10_000 }).toBe(true);
  const picked =await feed(bed).evaluate((el) => {
    const rows = [...el.querySelectorAll<HTMLElement>(".turn[data-row^='r']")];
    const box = el.getBoundingClientRect();
    const row = rows.find((one) => { const r = one.getBoundingClientRect(); return r.top >= box.top && r.bottom <= box.bottom; })!;
    const text = row.querySelector("p")!;
    const range = document.createRange();
    range.selectNodeContents(text);
    getSelection()!.removeAllRanges();
    getSelection()!.addRange(range);
    return { id: row.dataset.row!, words: getSelection()!.toString(), top: row.getBoundingClientRect().top };
  });
  expect(picked.words, "a reply's words can be selected").toContain("Answer number");

  // Two turns arrive mid-read. Neither moves the view or drops the selection.
  const calls = bed.mock.transcriptCalls.length;
  bed.mock.appendTranscript(imp, [...turn(TURNS + 1), ...turn(TURNS + 2)]);
  await expect.poll(() => bed.mock.transcriptCalls.slice(calls).some((call) => call.since), { timeout: 6000 }).toBe(true);
  await bed.page.waitForTimeout(500);
  const after = await bed.page.evaluate((id) => ({ words: getSelection()!.toString(), top: document.querySelector(`[data-row="${id}"]`)!.getBoundingClientRect().top }), picked.id);
  expect(after.words, "the selection survives an arrival").toBe(picked.words);
  expect(Math.abs(after.top - picked.top), "the row read stays where it was").toBeLessThan(2);
  await expect(bed.page.getByRole("button", { name: /Jump to latest/ })).toBeVisible();

  // On up to the first turn, with no button pressed.
  // Until the feed sits at its top with nothing earlier left to read.
  const atTop = () => feed(bed).evaluate((el) => el.scrollTop < 1 && !el.querySelector(".earlier"));
  for (let i = 0; i < 300 && !(await atTop()); i++) {
    await move(bed.page);
    if (i === 3) bed.mock.appendTranscript(imp, turn(TURNS + 3));
    await bed.page.waitForTimeout(20);
  }
  await expect(answer(bed, 1), "the first turn is reached by scrolling alone").toBeInViewport();
  await expect(feed(bed).getByText("Question number 1,", { exact: false })).toBeVisible();
  await expect(bed.page.locator(".earlier"), "nothing is left to read before the first turn").toHaveCount(0);
  await bed.step("first-turn", { compare: false });

  await bed.page.getByRole("button", { name: /Jump to latest/ }).click();
  await expect(answer(bed, TURNS + 3), "Jump to latest brings back what arrived mid-scroll").toBeVisible({ timeout: 6000 });
  await expect.poll(() => gap(bed)).toBeLessThan(4);
}

test("a long transcript scrolls up to its first turn and back, with arrivals mid-scroll", async ({ bed }, info) => {
  test.skip(kindOf(info) === "landscape", "the three widths are desktop, tablet and phone");
  test.setTimeout(180_000);
  bed.mock.setTranscript(imp, history);
  await bed.openSeat(SEATS.imp);
  await pickView(bed.page, "Focus");
  await scrollToFirstTurn(bed, info.project.name, kindOf(info));
});

test("a tablet's width scrolls up to the first turn and back, with arrivals mid-scroll", async ({ bed }, info) => {
  test.skip(info.project.name !== "desktop-1440", "one tablet width, on Chromium");
  test.setTimeout(180_000);
  await bed.page.setViewportSize({ width: 820, height: 1180 });
  bed.mock.setTranscript(imp, history);
  await bed.openSeat(SEATS.imp);
  await pickView(bed.page, "Focus");
  await scrollToFirstTurn(bed, info.project.name, "desktop");
});

test("a first page shorter than the box reads back until it scrolls", async ({ bed }) => {
  // Focus draws only a turn's last reply, so a page of 50 replies draws two rows.
  const busy = (n: number) => [
    { id: `p${n}`, kind: "prompt", text: `Question number ${n}.` },
    ...Array.from({ length: 48 }, (_, i) => ({ id: `m${n}-${i}`, kind: "reply", text: `Working on ${n}, part ${i}.`, complete: true })),
    { id: `r${n}`, kind: "reply", text: `Answer number ${n}.`, complete: true },
  ];
  bed.mock.setTranscript(imp, Array.from({ length: 12 }, (_, i) => busy(i + 1)).flat());
  await bed.openSeat(SEATS.imp);
  await pickView(bed.page, "Focus");
  await expect(answer(bed, 12)).toBeVisible();
  await expect.poll(() => feed(bed).evaluate((el) => el.scrollHeight > el.clientHeight), { message: "the feed can scroll" }).toBe(true);
});
