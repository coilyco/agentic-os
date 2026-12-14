// A native dialog is open and a message is sent from the composer. The daemon half of
// COI-3243 bug 1 is not testable on a mock.
import { afterEach, expect, it } from "vitest";
import { ACCENT, ClaudeAsk } from "../testing/scenes.ts";
import { card, fireEvent, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it.each(["desktop", "phone"] as const)("holds a composer message while a dialog is open, on a %s", async (device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  const dialog = new ClaudeAsk([ACCENT]);
  bed.mock.setScene(SEATS.imp.id, dialog);
  const open = await until(card, "the dialog's card");
  const composer = document.querySelector<HTMLTextAreaElement>("#composer-input")!;
  fireEvent.input(composer, { target: { value: "hello while you ask" } });
  // On touch Enter is a newline (COI-3514), and the Send button says it waits.
  if (device === "phone") await until(() => document.querySelector("form.composer button.primary")?.textContent?.trim() === "Waits for answer", "Send to wait");
  else fireEvent.keyDown(composer, { key: "Enter" });
  // A held Send takes its own row on a phone, so the box keeps its width (COI-4857).
  await until(() => document.querySelector("form.composer[data-held]"), "the form to say it holds");
  await new Promise((resolve) => setTimeout(resolve, 600));
  expect(bed.mock.typed(SEATS.imp.id).join(""), "the message went into the open dialog").not.toContain("hello while you ask");
  expect(composer.value, "the draft stays").toBe("hello while you ask");
  fireEvent.click(within(open).getByRole("button", { name: /Teal/ }));
  await expect.poll(() => dialog.answers).toEqual(["Teal"]);
});
