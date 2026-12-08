// COI-4361: a page left in use slid its header, transcript and composer out of place.
// Each round is a stretch of real use, then the boxes must sit where a fresh load put
// them. SOAK_MINUTES=10 paces one round to a minute and keeps a screenshot of each.
import { writeFileSync } from "node:fs";
import type { Page } from "@playwright/test";
import { expect, kindOf, leaveSidebar, openSideTab, pickView, SEATS, sidebarButton, test, type Bed } from "../harness.ts";

test.use({ mockOptions: { transcript: true, transcriptSearch: true } });

const imp = SEATS.imp.id;
const MINUTES = Number(process.env.SOAK_MINUTES ?? 0);
const ROUNDS = MINUTES || 2;
const written = (tag: string, count: number) =>
  Array.from({ length: count }, (_, i) => ({
    id: `${tag}-${i}`,
    kind: i % 2 ? "reply" : "prompt",
    text: i % 5 === 3 ? "The gate ran.\n\n```\njust aterm-client-gate\n```" : `${tag} line ${i}. ${"Words that wrap on a phone. ".repeat(4)}`,
    complete: true,
  }));

/** Where the three parts sit, and anything that has made the seat movable. */
const layoutOf = (page: Page) =>
  page.evaluate(() => {
    const box = (element: Element | null | undefined) => {
      if (!element) return "absent";
      const r = element.getBoundingClientRect();
      return [r.x, r.y, r.width, r.height].map(Math.round).join(",");
    };
    const main = document.querySelector("main")!;
    const root = document.documentElement;
    return {
      topBar: box(document.querySelector("#side-toggle")?.parentElement),
      header: box(document.querySelector("section.session > header")),
      composer: box(document.querySelector("form.composer")),
      transcript: box(document.querySelector(".transcript")),
      moved: [Math.round(main.scrollTop), Math.round(root.scrollTop)].join(","),
      movable: [main.scrollHeight - main.clientHeight, root.scrollHeight - root.clientHeight].join(","),
    };
  });

/** A finger or a wheel that starts beside the transcript, not on it. */
async function strayScroll(bed: Bed, phone: boolean, chromium: boolean): Promise<void> {
  const box = (await bed.page.locator("form.composer").boundingBox())!;
  const x = box.x + box.width / 2;
  if (!phone) {
    await bed.page.mouse.move(x, box.y + 4);
    await bed.page.mouse.wheel(0, 600);
  } else if (chromium) {
    const cdp = await bed.page.context().newCDPSession(bed.page);
    await cdp.send("Input.synthesizeScrollGesture", { x, y: box.y + 4, yDistance: -400, gestureSourceType: "touch", speed: 1600 });
    await cdp.detach();
  }
  // Mobile WebKit takes neither, so there `movable` is what fails.
  await bed.page.waitForTimeout(300);
}

async function round(bed: Bed, n: number, phone: boolean): Promise<void> {
  const page = bed.page;
  const size = page.viewportSize()!;
  const composer = page.locator("#composer-input");
  const transcript = page.locator(".transcript");

  // Send, and the seat answers at length.
  await composer.fill(`round ${n}: run the gate again`);
  await page.locator("form.composer button.primary").click();
  bed.mock.appendTranscript(imp, [{ id: `sent-${n}`, kind: "prompt", text: `round ${n}: run the gate again` }, ...written(`reply${n}`, 12)]);
  await expect(transcript).toContainText(`reply${n} line 10`);

  // The keyboard up and down, as a shorter window.
  await composer.focus();
  await page.setViewportSize({ width: size.width, height: Math.round(size.height * 0.6) });
  await page.waitForTimeout(300);
  await composer.blur();
  await page.setViewportSize(size);

  // The side panel away and back. A desktop starts with it beside the seat.
  await openSideTab(page, "Messages");
  await sidebarButton(page).click();
  if (!phone) await sidebarButton(page).click();

  // A dropped connection.
  const dials = bed.mock.dialCount();
  bed.mock.dropClients();
  await expect.poll(() => bed.mock.dialCount(), { timeout: 15_000 }).toBeGreaterThan(dials);

  // A toast for another seat.
  bed.mock.push({ type: "ask", ask: { id: `toast-${n}`, session: SEATS.beetle.id, header: "Scope", question: "Which scope?", options: [{ label: "Yes", description: "" }], allow_other: false, multi: false } });
  const dismiss = page.getByRole("button", { name: "Dismiss" }).first();
  if (await dismiss.waitFor({ timeout: 2000 }).then(() => true, () => false)) await dismiss.click();

  // Away while this seat writes, then back to its "new since" line.
  await bed.switchSeat(SEATS.beetle);
  bed.mock.appendTranscript(imp, written(`away${n}`, 30));
  await bed.switchSeat(SEATS.imp);
  await expect(transcript).toContainText(`away${n} line 29`);
  const line = transcript.locator("[data-since]");
  await expect(line).toBeVisible();
  const top = (await transcript.locator(".feed").boundingBox())!.y;
  expect((await line.boundingBox())!.y - top, "the new since line opens at the top of the transcript").toBeLessThan(24);
}

/** The same seat, view and rest state every time, so two layouts compare. */
async function settle(bed: Bed): Promise<void> {
  await expect(bed.page.locator("#composer-input")).toBeVisible();
  await expect.poll(() => bed.mock.idleMs(), { timeout: 15_000 }).toBeGreaterThan(500);
  await bed.page.waitForTimeout(500);
}

test("after minutes of use the header, composer and transcript are where a fresh load put them", async ({ bed, browserName }, info) => {
  test.skip(kindOf(info) === "landscape", "the soak is for the upright sizes");
  test.setTimeout((MINUTES + 4) * 60_000);
  const page = bed.page;
  const phone = kindOf(info) === "phone";
  if (MINUTES && info.project.name === "iphone") await page.setViewportSize({ width: 390, height: 844 });
  bed.mock.setTranscript(imp, written("start", 20));
  await bed.openSeat(SEATS.imp);
  await pickView(page, "Default");
  await leaveSidebar(page);
  await settle(bed);

  const shots: Record<string, unknown>[] = [];
  const keep = async (name: string) => {
    const layout = await layoutOf(page);
    shots.push({ at: name, ...layout });
    if (MINUTES) console.log(`[${info.project.name}] ${name} ${JSON.stringify(layout)}`);
    await page.screenshot({ path: info.outputPath(`${name}.png`) });
    writeFileSync(info.outputPath("boxes.json"), JSON.stringify(shots, null, 1));
    return layout;
  };
  const fresh = await keep("minute-00");
  const started = Date.now();

  for (let n = 1; n <= ROUNDS; n++) {
    await round(bed, n, phone);
    await settle(bed);
    await strayScroll(bed, phone, browserName === "chromium");
    if (MINUTES) await page.waitForTimeout(Math.max(0, started + n * 60_000 - Date.now()));
    const now = await keep(`minute-${String(n).padStart(2, "0")}`);
    // The long run keeps going, so every minute of a drift is on record.
    (MINUTES ? expect.soft : expect)(now, `layout after round ${n}`).toEqual(fresh);
  }
});
