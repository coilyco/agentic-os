// COI-4376: a seat that has printed nothing says one whole sentence, with or without a
// name and a harness to put in it.
import { expect, test } from "../harness.ts";

const BARE = { name: "frontend-eng-bare", role: "frontend-eng", identity: "", seat: "", ready: false, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "blank" };

test("a starting seat with no name or harness shows one whole waiting message at a time", async ({ bed }) => {
  await bed.page.clock.install();
  bed.mock.addSession(BARE);
  await bed.openSeat({ name: BARE.name, id: BARE.name } as never);
  const waiting = bed.page.locator(".screen [role=status]").filter({ hasText: /\S/ });
  await expect(waiting).toHaveText([`Starting ${BARE.name}. Its first screen shows here as soon as it has opened.`]);

  // The first ask for the screen again: the same one message stands.
  await bed.page.clock.runFor(3_000);
  await expect.poll(() => bed.mock.attachCalls.filter((call) => call.session === BARE.name && call.replay).length).toBeGreaterThan(1);
  await expect(waiting).toHaveText([`Starting ${BARE.name}. Its first screen shows here as soon as it has opened.`]);
  await bed.step("starting");

  // The asks are spent, so the way to ask again takes its place.
  await bed.page.clock.runFor(16_000);
  await expect(waiting).toHaveText(["This seat's screen has not arrived. Select the seat again to ask once more."]);
});
