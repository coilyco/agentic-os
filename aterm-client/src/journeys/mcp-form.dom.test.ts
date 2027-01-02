// COI-6368: a harness form (an MCP server asking for input) holds the seat. The screen is
// a capture of one, and the phone must show it with a way to answer.
import { readFileSync } from "node:fs";
import { afterEach, expect, it } from "vitest";
import { sceneFor } from "../testing/scenes.ts";
import { card, composer, fireEvent, pause, screen, SEATS, sentTo, startBed, typeInto, until, within, type Bed } from "./bed.ts";

// Kept apart from the choice captures, which the daemon's menu reader is held to.
const form = {
  render: () => readFileSync(`${import.meta.dirname}/../testing/fixtures/forms/mcp-consent-51.txt`, "utf8").replace(/\n+$/, "").split("\n"),
};

let bed: Bed;
afterEach(() => bed.stop());

const seat = async (device: "phone" | "desktop") => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  bed.mock.setScene(SEATS.imp.id, form);
  return until(card, "a card for the form", 4000);
};
const sendButton = () => composer().closest("form")!.querySelector<HTMLButtonElement>('button[type="submit"]')!;

it.each(["phone", "desktop"] as const)("on a %s: shows the form's text, and its keys reach the seat as the operator's own", async (device) => {
  const shown = await seat(device);
  expect(within(shown).getByRole("heading").textContent).toContain("requests your input");
  expect(shown.textContent).toContain("Consent:");
  expect(shown.textContent).toContain("Accept    Decline");

  const before = sentTo(bed);
  fireEvent.click(within(shown).getByRole("button", { name: "Move right" }));
  fireEvent.click(within(shown).getByRole("button", { name: "Move down" }));
  fireEvent.click(within(shown).getByRole("button", { name: "Select" }));
  fireEvent.click(within(shown).getByRole("button", { name: "Cancel" }));
  await until(() => sentTo(bed).slice(before.length) === "\x1b[C\x1b[B\r\x1b", "the four keys, as pressed");
});

it("holds the composer on Waits for answer, through a blank redraw, until the form is gone", async () => {
  await seat("phone");
  typeInto(composer(), "I see no waiting");
  await until(() => sendButton().textContent === "Waits for answer", "the held button");
  expect(sendButton().disabled).toBe(true);

  // A redraw can show a frame with no form for a moment. The button never flips to Send.
  const labels: string[] = [];
  const watch = new MutationObserver(() => labels.push(sendButton().textContent ?? ""));
  watch.observe(sendButton(), { childList: true, characterData: true, subtree: true });
  bed.mock.setScene(SEATS.imp.id, { render: () => [""] });
  await pause(150);
  bed.mock.setScene(SEATS.imp.id, form);
  await pause(700);
  watch.disconnect();
  expect(labels, "Send never showed").not.toContain("Send");
  expect(card(), "and the card stayed").toBeTruthy();

  bed.mock.setScene(SEATS.imp.id, sceneFor("claude-idle", { scene: "claude-idle" } as never));
  await until(() => !card(), "the card to go once the form closed");
  await until(() => sendButton().textContent === "Send" && !sendButton().disabled, "Send to come back");
  expect(screen.queryByText(/requests your input/)).toBeNull();
});
