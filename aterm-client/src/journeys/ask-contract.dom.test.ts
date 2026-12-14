// COI-5008: a seat's ask marks what it recommends, carries previews the card opens on its
// own, says where a multi-question call is, and can leave more than one pending.
import { afterEach, expect, it } from "vitest";
import { ACCENT, ClaudeAsk } from "../testing/scenes.ts";
import { card, fireEvent, SEATS, sentTo, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const ask = (id: string, question: string, extra: Record<string, unknown> = {}) =>
  bed.mock.push({ type: "ask", ask: { id, session: imp, header: "Restart", question, options: [{ label: "Old time", description: "As announced.", recommended: true, preview: "21:00 restart" }, { label: "Two hours later", description: "After the fix." }], allow_other: true, multi: false, ...extra } });
const shown = () => within(card()!);

it.each(["desktop", "phone"] as const)("on a %s: a recommended option, a preview, and a seat's second question", async (device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  ask("one", "Which restart?", { position: 1, total: 2 });
  await until(card, "the card");
  expect(shown().getByRole("button", { name: /Old time.*Recommended/ })).toBeTruthy();
  expect(shown().queryByRole("button", { name: /Two hours later.*Recommended/ })).toBeNull();
  expect(card()!.textContent).toContain("1 of 2");
  expect(shown().getByRole("button", { name: /Something else/ })).toBeTruthy();

  const preview = shown().getByRole("button", { name: "Preview Old time" });
  expect(shown().queryByRole("button", { name: "Preview Two hours later" }), "only an option that has one").toBeNull();
  fireEvent.click(preview);
  await until(() => shown().queryByRole("region", { name: "Preview of Old time" }), "the preview");
  expect(card()!.textContent).toContain("21:00 restart");
  fireEvent.click(preview);
  await until(() => !shown().queryByRole("region", { name: "Preview of Old time" }), "it to close");
  expect(sentTo(bed, SEATS.imp), "a preview types nothing into the seat").toBe("");

  expect(shown().queryByRole("button", { name: /Next question/ }), "one question, no stepper").toBeNull();
  ask("two", "Merge now?");
  fireEvent.click(await until(() => shown().queryByRole("button", { name: "Next question // 1 of 2" }), "the second question"));
  await until(() => card()?.textContent?.includes("Merge now?"), "the second card");
  expect(shown().getByRole("button", { name: "Next question // 2 of 2" })).toBeTruthy();
  expect(shown().queryByRole("region", { name: "Preview of Old time" }), "nothing carried over").toBeNull();
});

// A question never expires, so its seat works on while it waits.
it.each(["desktop", "phone"] as const)("on a %s: a pending ask holds neither Send nor the seat's own dialog", async (device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  ask("one", "Which restart?");
  await until(card, "the card");
  const composer = document.querySelector<HTMLTextAreaElement>("#composer-input")!;
  fireEvent.input(composer, { target: { value: "carry on with the rest" } });
  const send = () => document.querySelector<HTMLButtonElement>("form.composer button.primary")!;
  await until(() => !send().disabled, "Send to be open");
  expect(send().textContent?.trim()).toBe("Send");
  fireEvent.click(send());
  await until(() => sentTo(bed, SEATS.imp).includes("carry on with the rest"), "the message to reach the seat");

  bed.mock.setScene(SEATS.imp.id, new ClaudeAsk([ACCENT]));
  await until(() => document.body.textContent?.includes("Which accent color do you want?") && card()?.textContent?.includes("Teal"), "the screen's own dialog");
});
