// COI-3904: Escape and Back take a seat to Seats. Escape never takes a key the seat
// needs, a draft is let go of first and kept, and what is open over the seat goes first.
import { afterEach, expect, it } from "vitest";
import { card, fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const seats = () => screen.queryByRole("region", { name: "Seats" });
const composer = () => screen.queryByRole("textbox", { name: /^Message / }) as HTMLTextAreaElement;
const onSeat = () => until(() => document.querySelector(".xterm-rows, .xterm"), "the seat's terminal");
const toSeats = () => until(seats, "Seats");
const noTerminal = () => until(() => !document.querySelector(".xterm"), "the terminal to go");
// xterm reads the legacy keyCode, so the terminal's Escape carries it.
const escape = (on: Element = document.body) => fireEvent.keyDown(on, { key: "Escape", code: "Escape", keyCode: 27 });
const history_ = (move: "back" | "forward") => history[move]();

async function open(device: "desktop" | "phone") {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
}

// jsdom has no layout, so the two sizes differ only in the app's own switches.
for (const device of ["desktop", "phone"] as const) {
  {
    it(`Escape from a seat goes to Seats, on a ${device}`, async () => {
      await open(device);
      escape();
      await toSeats();
      await noTerminal();
    });

    it(`Back from a seat goes to Seats and stays in the app, and Forward returns, on a ${device}`, async () => {
      await open(device);
      const app = location.origin;
      history_("back");
      await toSeats();
      expect(location.origin, "Back stays in the app").toBe(app);
      history_("forward");
      await onSeat();
    });

    it(`Back from a second seat goes to Seats, not the first seat, on a ${device}`, async () => {
      await open(device);
      await bed.switchSeat(SEATS.beetle);
      await screen.findByRole("heading", { name: SEATS.beetle.name });
      history_("back");
      await toSeats();
    });

    it(`a seat that ended is not returned to by Forward, on a ${device}`, async () => {
      await open(device);
      history_("back");
      await toSeats();
      bed.mock.endSession(SEATS.imp.id);
      // The page hears of the end before Forward is pressed.
      await until(() => !within(seats()!).queryByRole("button", { name: new RegExp(SEATS.imp.name) }), "the ended seat to leave the list");
      history_("forward");
      await new Promise((done) => setTimeout(done, 100));
      expect(seats()).not.toBeNull();
    });
  }
}

it("in the seat's terminal Escape goes to the seat and does not leave it", async () => {
  await open("desktop");
  const helper = await until(() => document.querySelector<HTMLTextAreaElement>(".xterm-helper-textarea"), "the terminal's input");
  helper.focus();
  escape(helper);
  await expect.poll(() => bed.mock.typed(SEATS.imp.id).join(""), { message: "the seat got Escape" }).toContain("\x1b");
  await onSeat();
  expect(seats()).toBeNull();
});

it("with a draft the first Escape lets go of the composer, the second goes to Seats, and the draft is kept", async () => {
  await open("desktop");
  await until(composer, "the composer");
  fireEvent.input(composer(), { target: { value: "half a thought" } });
  // The device keeps the words a moment after they are typed, as a person's pause would.
  await until(() => localStorage.getItem("aterm.drafts.v1")?.includes("half a thought"), "the draft to be kept");
  composer().focus();
  escape(composer());
  await until(() => document.activeElement !== composer(), "focus to leave the composer");
  await onSeat();
  expect(composer().value).toBe("half a thought");
  // The app writes a draft a moment after typing, so wait for the write before leaving.
  await until(() => localStorage.getItem("aterm.drafts.v1")?.includes("half a thought"), "the draft to be stored");
  escape();
  await toSeats();
  fireEvent.click(within(seats()!).getAllByRole("button", { name: new RegExp(`^${SEATS.imp.name}`) })[0]!);
  await until(() => (document.querySelector("#composer-input") as HTMLTextAreaElement | null)?.value === "half a thought", "the draft to come back with the seat");
});

it("with focus in a card, Escape stays with the card and does not leave the seat", async () => {
  await open("desktop");
  bed.mock.push({
    type: "ask",
    ask: { id: "ask-esc", session: SEATS.imp.id, header: "Scope", question: "Pinned or behind a button?", options: [{ label: "Pinned" }, { label: "Behind a button" }], multi: false },
  });
  const open_ = await until(card, "the card");
  const option = within(open_).getByRole("button", { name: /Pinned/ });
  option.focus();
  escape(option);
  await onSeat();
  expect(seats()).toBeNull();
});

it("on a desktop Cmd-[ goes to Seats and Cmd-] comes back", async () => {
  await open("desktop");
  fireEvent.keyDown(document.body, { key: "[", code: "BracketLeft", metaKey: true });
  await toSeats();
  fireEvent.keyDown(document.body, { key: "]", code: "BracketRight", metaKey: true });
  await onSeat();
});

it("on a phone a raised sheet closes first, and the next Escape goes to Seats", async () => {
  await open("phone");
  await bed.sidebar();
  const sheet = () => document.querySelector("aside.panel")?.getAttribute("data-open");
  await until(() => sheet() === "true", "the sheet to rise");
  escape();
  await until(() => sheet() === "false", "the sheet to go down");
  await onSeat();
  escape();
  await toSeats();
});
