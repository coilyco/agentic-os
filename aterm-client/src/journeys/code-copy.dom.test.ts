// COI-3952: a code block in a reply carries a Copy button that copies its exact text.
// Where the button sits and its focus ring are style, which jsdom does not draw.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const CODE = "just aterm-client-gate && just aterm-client-testbed --grep code-copy\n  echo done";
const REPLY = ["Run this from the repo root:", "", "```sh", CODE, "```", "", "Then push."].join("\n");

type Clip = "write" | "refuse";
let copied: string | undefined;

function stubClipboard(mode: Clip): void {
  copied = undefined;
  const writeText = async (text: string) => {
    if (mode === "refuse") throw new DOMException("Write permission denied.", "NotAllowedError");
    copied = text;
  };
  Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
}

async function open(device: "desktop" | "phone", mode: Clip) {
  bed = await startBed({ device, transcript: true });
  stubClipboard(mode);
  bed.mock.setTranscript(imp, [
    { id: "p1", kind: "prompt", text: "How do I run the gate?" },
    { id: "r1", kind: "reply", text: REPLY, complete: true },
  ]);
  await bed.openSeat(SEATS.imp);
  if (device === "desktop") await pickFocus();
  return until(() => document.querySelector<HTMLElement>(".transcript .code"), "the code block");
}

// The desktop opens on the terminal. Focus is the view that reads the transcript.
async function pickFocus(): Promise<void> {
  const panel = await bed.seatMenu();
  fireEvent.click(await until(() => within(panel).queryByRole("button", { name: /^View: / }), "the View button"));
  const menu = await until(() => screen.queryByRole("menu", { name: "View" }), "the view menu");
  fireEvent.click(within(menu).getByRole("menuitemradio", { name: /^Focus\b/ }));
}
const status = (text: string) => until(() => screen.queryAllByRole("status").find((each) => each.textContent?.includes(text)), `a status reading ${text}`);

it.each(["desktop", "phone"] as const)("Copy puts exactly the block's text on the clipboard and says Copied, on a %s", async (device) => {
  const block = await open(device, "write");
  fireEvent.click(within(block).getByRole("button", { name: "Copy" }));
  await until(() => within(block).queryByRole("button", { name: "Copied" }), "Copied");
  expect(copied, "no language label, no trailing newline").toBe(CODE);
  await status("Copied the code block.");
  await until(() => within(block).queryByRole("button", { name: "Copy" }), "the button to go back to Copy", 8000);
}, 15_000);

it.each(["desktop", "phone"] as const)("where the clipboard is refused, the block's text is selected instead, on a %s", async (device) => {
  const block = await open(device, "refuse");
  fireEvent.click(within(block).getByRole("button", { name: "Copy" }));
  await until(() => within(block).queryByRole("button", { name: "Selected" }), "Selected");
  expect(window.getSelection()?.toString()).toBe(CODE);
  await status("The code is selected, so copy it by hand.");
});

// The pin shows on the raw screen, which a seat with no readable transcript opens on.
it("the last reply's sheet carries the same button, on a phone", async () => {
  bed = await startBed({ device: "phone" });
  stubClipboard("write");
  await bed.openSeat(SEATS.imp);
  bed.mock.setLastReply(imp, { text: REPLY, ageSeconds: 20 });
  fireEvent.click(await until(() => screen.queryByRole("button", { name: /Last reply from Imp-Dragonfly/ }), "the last-reply pin"));
  const text = await screen.findByRole("region", { name: /Full text of the last reply/ });
  fireEvent.click(within(text).getByRole("button", { name: "Copy" }));
  await until(() => within(text).queryByRole("button", { name: "Copied" }), "Copied");
  expect(copied).toBe(CODE);
});
