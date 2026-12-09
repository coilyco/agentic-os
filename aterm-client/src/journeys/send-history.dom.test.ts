// COI-3691: up arrow on the first line recalls past sends, down walks back to the draft,
// a phone's History control does the same, and a send is kept the moment Send is pressed.
import { afterEach, expect, it } from "vitest";
import { ACCENT, ClaudeAsk } from "../../testbed/scenes.ts";
import { card, composer, fireEvent, pressSend, screen, SEATS, startBed, typeInto, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const arrow = (key: "ArrowUp" | "ArrowDown") => fireEvent.keyDown(composer(), { key });
const holds = (words: string) => until(() => composer().value === words, `"${words}" in the field`);
// A person's caret sits at the end of what they typed or recalled.
const caretAt = (index: number) => composer().setSelectionRange(index, index);

async function send(words: string): Promise<void> {
  typeInto(composer(), words);
  await pressSend();
  await holds("");
}

async function start(device: "desktop" | "phone" = "desktop"): Promise<void> {
  bed = await startBed({ device, images: true });
  await bed.openSeat(SEATS.imp);
}

it("recalls older sends on up, walks back on down, and brings the draft back past the newest", async () => {
  await start();
  await send("first send");
  await send("second send");
  typeInto(composer(), "half typed");
  arrow("ArrowUp");
  await holds("second send");
  arrow("ArrowUp");
  await holds("first send");
  arrow("ArrowUp");
  await holds("first send");
  arrow("ArrowDown");
  await holds("second send");
  arrow("ArrowDown");
  await holds("half typed");
  arrow("ArrowDown");
  await holds("half typed");
});

it("moves the caret on up inside a draft of several lines, and recalls from the first line", async () => {
  await start();
  await send("an earlier send");
  typeInto(composer(), "line one\nline two");
  caretAt(composer().value.length);
  expect(arrow("ArrowUp"), "up on the second line recalled a send").toBe(true);
  expect(composer().value).toBe("line one\nline two");
  caretAt(3);
  expect(arrow("ArrowUp"), "up on the first line did not recall").toBe(false);
  await holds("an earlier send");
});

it("still has the sends after the app is reopened", async () => {
  await start();
  await send("survives a restart");
  await bed.reopenSeat(SEATS.imp);
  arrow("ArrowUp");
  await holds("survives a restart");
});

it("records a send held back by a dialog when Send was pressed", async () => {
  await start();
  bed.mock.setScene(SEATS.imp.id, new ClaudeAsk([ACCENT]));
  await until(card, "the card");
  typeInto(composer(), "swallowed by the dialog");
  fireEvent.keyDown(composer(), { key: "Enter" });
  await until(() => document.querySelector("p.hold")?.textContent?.includes("A question is waiting"), "the hold");
  typeInto(composer(), "");
  arrow("ArrowUp");
  await holds("swallowed by the dialog");
});

it("lists this seat's sends under History on a phone, puts one in the field, and gets the draft back", async () => {
  await start("phone");
  const control = () => screen.queryByRole("button", { name: "Recent sends" });
  expect(control(), "no sends yet, so no control").toBeNull();
  await send("first send");
  await send("second send");
  await until(control, "the History control");
  typeInto(composer(), "my draft");
  fireEvent.click(control()!);
  const list = await screen.findByRole("list", { name: "Recent sends" });
  expect(within(list).getAllByRole("button")).toHaveLength(3);
  expect(within(list).getAllByRole("button")[0]!.textContent).toContain("second send");
  fireEvent.click(within(list).getByRole("button", { name: /first send/ }));
  await holds("first send");
  await until(() => !screen.queryByRole("list", { name: "Recent sends" }), "the list to close");

  fireEvent.click(control()!);
  fireEvent.click(await screen.findByRole("button", { name: "Back to your draft" }));
  await holds("my draft");

  fireEvent.click(control()!);
  fireEvent.click(await screen.findByRole("button", { name: "Clear recent sends" }));
  await until(() => !control(), "the control to go");
});
