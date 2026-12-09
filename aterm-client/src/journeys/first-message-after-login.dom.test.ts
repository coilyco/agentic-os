// A first message is typed while the seat waits on Enter (COI-3680).
// The screen is a 2.1.327 capture from a made-up API key's run, laid out again per width.
import { afterEach, expect, it } from "vitest";
import { reflowed } from "../../testbed/scenes.ts";
import { card, composer, fireEvent, pause, SEATS, sentTo, startBed, typeInto, until, within, type Bed, type Device } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it.each(["desktop", "phone"] as const)("holds a first message on the Enter-only screen, and Continue answers it, on a %s", async (device: Device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  bed.mock.setScene(SEATS.imp.id, reflowed("claude-2.1.327-100-security-notes"));
  const shown = await until(card, "the card");
  within(shown).getByRole("heading", { name: /Security notes/ });
  within(shown).getByRole("button", { name: "Continue" });
  typeInto(composer(), "hello once I am signed in");
  // On touch Enter is a newline (COI-3514), and a disabled Send is the hold.
  if (device === "phone") await until(() => document.querySelector("form.composer button.primary")?.textContent === "Waits for answer", "Send to say it waits");
  else fireEvent.keyDown(composer(), { key: "Enter" });
  await until(() => document.querySelector("p.hold")?.textContent?.includes("waiting on Enter"), "the hold");
  await pause(600);
  expect(sentTo(bed), "the message went in on the screen that waits on Enter").not.toContain("hello once I am signed in");
  fireEvent.click(within(card()!).getByRole("button", { name: "Continue" }));
  await until(() => sentTo(bed) === "\r", "Continue's Enter");
  expect(composer().value, "the words stay in the box for the prompt").toBe("hello once I am signed in");
});
