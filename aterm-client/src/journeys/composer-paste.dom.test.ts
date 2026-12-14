// COI-3461: a paste lands in the message box every time. A focused box must only leave a
// paste alone, since the browser inserts it. A paste anywhere else is ours to insert.
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, screen, SEATS, startBed, typeInto, until, attachImage, pressSend, sentTo, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const clipboard = (words: string) => ({ clipboardData: { getData: (type: string) => (type === "text/plain" ? words : ""), items: [], files: [], types: ["text/plain"] } });
/** True when nothing cancelled it, so the browser would do its own insert. */
const paste = (where: Element, words: string) => fireEvent.paste(where, clipboard(words));
const ask = (session: string, id: string) => ({ type: "ask", ask: { id, session, header: "H", question: `Q ${id}`, options: [{ label: "a", description: "" }, { label: "b", description: "" }], allow_other: false, multi: false } });

async function start(): Promise<void> {
  bed = await startBed({ transcript: true, images: true });
  await bed.openSeat(SEATS.imp);
}

/** Other seats start and stop waiting while the seat on screen prints. */
function noise(turn: number): void {
  const id = `noise-${turn}`;
  bed.mock.push(ask(SEATS.beetle.id, id));
  bed.mock.push({ type: "ask_resolved", id, ask_id: id, session: SEATS.beetle.id });
  bed.mock.setLastReply(SEATS.imp.id, { text: `output ${turn}` });
}

it("leaves 20 of 20 pastes to the browser when the box has focus", async () => {
  await start();
  composer().focus();
  for (let turn = 0; turn < 20; turn++) {
    noise(turn);
    expect(paste(composer(), `words ${turn} `), `paste ${turn} was cancelled`).toBe(true);
    expect(document.activeElement, `focus left the box before paste ${turn + 1}`).toBe(composer());
  }
});

it("lands 20 of 20 pastes in the box when focus is somewhere else", async () => {
  await start();
  typeInto(composer(), "start: ");
  composer().setSelectionRange(composer().value.length, composer().value.length);
  let expected = "start: ";
  for (let turn = 0; turn < 20; turn++) {
    noise(turn);
    composer().blur();
    const elsewhere = turn % 2 ? document.body : document.querySelector(".screen")!;
    paste(elsewhere, `w${turn} `);
    expected += `w${turn} `;
    await until(() => composer().value === expected && document.activeElement === composer(), `paste ${turn + 1} of 20`);
  }
});

it("replaces the selection and keeps the lines of a paste from outside", async () => {
  await start();
  typeInto(composer(), "run the OLD gate");
  composer().setSelectionRange(8, 11);
  composer().blur();
  paste(document.body, "new\r\nline");
  await until(() => composer().value === "run the new\nline gate", "the selection replaced");
});

it("leaves a paste into another field alone", async () => {
  await start();
  const other = document.body.appendChild(document.createElement("input"));
  expect(paste(other, "not for the seat")).toBe(true);
  expect(composer().value).toBe("");
  other.remove();
});

it("keeps words pasted while an image uploads, and they are not sent with it", async () => {
  await start();
  typeInto(composer(), "look at this");
  await attachImage("a.png");
  await screen.findByRole("button", { name: /Remove image 1/ });
  await pressSend();
  await until(() => composer().readOnly, "the upload to hold the box");
  paste(composer(), "and the next thing");
  await until(() => !composer().readOnly && composer().value === "and the next thing", "the words after the send");
  await until(() => sentTo(bed).includes("look at this"), "the send to reach the seat");
  expect(sentTo(bed), "the words pasted during the upload stay in the box").not.toContain("and the next thing");
});
