// A menu stays on screen after its card was answered, then a message is sent (COI-3689).
// The capture ignores keys, so the menu stays.
import { expect, it } from "vitest";
import { captured } from "../../testbed/scenes.ts";
import { card, composer, fireEvent, pause, SEATS, sentTo, startBed, typeInto, until, within } from "./bed.ts";

it("never types a message into a menu the card was answered for", async () => {
  const bed = await startBed();
  try {
    await bed.openSeat(SEATS.imp);
    bed.mock.setScene(SEATS.imp.id, captured("claude-2.1.318-72-03-after-enter-q2"));
    fireEvent.click(within(await until(card, "the card")).getByRole("button", { name: /Qwen/ }));
    fireEvent.click(await until(() => within(card()!).queryByRole("button", { name: /^Next$/ }), "Next"));
    await until(() => !card(), "the card to go");
    // The card's own keys go in 150ms apart, and are not the message.
    await pause(1200);
    const before = sentTo(bed);
    typeInto(composer(), "a message for after the menu");
    fireEvent.keyDown(composer(), { key: "Enter" });
    await pause(600);
    expect(sentTo(bed), "the message went into the open menu").toBe(before);
    expect(composer().value, "the words stay in the box").toBe("a message for after the menu");
    await until(card, "a menu that did not take the keys to bring its card back", 6000);
  } finally {
    await bed.stop();
  }
});
