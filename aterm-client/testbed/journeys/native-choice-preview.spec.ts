// Journey: a question with previews shows its box and takes a note (COI-4045).
// The dialog is the bed's emulation of Claude Code 2.1.334, so it reflows for a phone.
import { card, expect, kindOf, SEATS, test } from "../harness.ts";
import { ClaudePreviewAsk } from "../scenes.ts";

const open = async (bed: Parameters<Parameters<typeof test>[2]>[0]["bed"]) => {
  await bed.openSeat(SEATS.imp);
  const dialog = new ClaudePreviewAsk();
  bed.mock.setScene(SEATS.imp.id, dialog);
  await expect(card(bed.page).getByRole("heading", { name: /blip is in flight/ })).toBeVisible();
  return dialog;
};

test("the box of the highlighted option shows with it, in monospace", async ({ bed }) => {
  await open(bed);
  const box = card(bed.page).getByLabel(/^Preview of Hold, then send/);
  await expect(box).toContainText("[ Sending… ]");
  expect(await box.evaluate((el) => getComputedStyle(el).fontFamily)).toMatch(/mono|Menlo|Consolas|monospace/i);
  await expect(card(bed.page).getByLabel(/^Preview of Keep refusing/), "only the highlighted option carries a box").toHaveCount(0);
  await bed.step("preview-shown");
});

test("Preview moves the seat's highlight and the box follows, without answering or remaking the card", async ({ bed }, info) => {
  const dialog = await open(bed);
  await card(bed.page).evaluate((el) => el.setAttribute("data-same-card", "yes"));
  await card(bed.page).getByRole("button", { name: "Preview Disable Send briefly" }).click();
  await expect(card(bed.page).getByLabel("Preview of Disable Send briefly")).toContainText("re-enables on finish");
  await expect(card(bed.page).getByLabel(/^Preview of Hold/)).toHaveCount(0);
  await expect.poll(() => bed.mock.typed(SEATS.imp.id).join("")).toBe("\x1b[B\x1b[B");
  expect(dialog.phase, "a Preview press answered").toBe("asking");
  // A phone's terminal is shorter than this dialog, so the box's height moves its top.
  if (kindOf(info) === "desktop") await expect(card(bed.page), "the arrow remade the card").toHaveAttribute("data-same-card", "yes");
  await bed.step("preview-moved");
});

test("a note goes with the picked option, also the one the highlight is already on", async ({ bed }) => {
  const dialog = await open(bed);
  await card(bed.page).getByRole("button", { name: "Add a note" }).click();
  await expect(bed.page.getByLabel("Note with your answer")).toBeFocused();
  await bed.page.getByLabel("Note with your answer").fill("Keep it quiet");
  await bed.step("note-open");
  await card(bed.page).getByRole("button", { name: /^Hold, then send/ }).click();
  await expect.poll(() => dialog.phase).toBe("done");
  expect(dialog.answer, "the note replaced the pick").toBe("Hold, then send (Recommended)");
  expect(dialog.note).toBe("Keep it quiet");
});

test("a note rides with an option the highlight has to walk to", async ({ bed }) => {
  const dialog = await open(bed);
  await card(bed.page).getByRole("button", { name: "Add a note" }).click();
  await bed.page.getByLabel("Note with your answer").fill("Thanks");
  await card(bed.page).getByRole("button", { name: /^Disable Send briefly$/ }).click();
  await expect.poll(() => dialog.phase).toBe("done");
  expect([dialog.answer, dialog.note]).toEqual(["Disable Send briefly", "Thanks"]);
});

test("Chat about this answers plainly and says it leaves the note behind", async ({ bed }) => {
  const dialog = await open(bed);
  await card(bed.page).getByRole("button", { name: "Add a note" }).click();
  await expect(card(bed.page).getByText(/except Chat about this/)).toBeVisible();
  await bed.page.getByLabel("Note with your answer").fill("Not for chat");
  await card(bed.page).getByRole("button", { name: /^Chat about this$/ }).click();
  await expect.poll(() => dialog.phase).toBe("done");
  expect([dialog.answer, dialog.note]).toEqual(["Chat about this", ""]);
});

test("with no note typed the pick is one tap, as before", async ({ bed }) => {
  const dialog = await open(bed);
  await card(bed.page).getByRole("button", { name: /^Keep refusing, quieter$/ }).click();
  await expect.poll(() => bed.mock.typed(SEATS.imp.id).join("")).toBe("\x1b[B\r");
  await expect.poll(() => dialog.phase).toBe("done");
  expect([dialog.answer, dialog.note]).toEqual(["Keep refusing, quieter", ""]);
});
