// COI-3253: a phone pins the seat's last reply under the message box. A tap reads it all.
// Directly below, a 44px target and staying on screen are layout, so not checked here.
import { afterEach, expect, it, vi } from "vitest";
import { composer, fireEvent, screen, SEATS, startBed, until, within, type Bed, type Device } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const FIRST = "I put an access sysadmin on it and the gate is green now.";
const WHOLE = `${FIRST}\n\n${Array.from({ length: 60 }, (_, i) => `Step ${i + 1}: the thing that changed and why it matters.`).join("\n")}\nEND-OF-THE-REPLY`;
const pin = () => screen.queryByRole("button", { name: /Last reply from Imp-Dragonfly/ });
const sheet = () => screen.queryByRole("dialog", { name: /Last reply from Imp-Dragonfly/ });

async function start(device: Device = "phone"): Promise<void> {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
}

it("pins the last reply once the seat has one, and a tap reads all of it", async () => {
  await start();
  bed.mock.setLastReply(imp, { text: WHOLE, ageSeconds: 200 });
  const pinned = await until(() => screen.queryByRole("button", { name: /Last reply from Imp-Dragonfly, 3m ago/ }), "the pin");
  expect(pinned.textContent).toContain(FIRST);
  fireEvent.click(pinned);
  const open = await until(sheet, "the sheet");
  const text = await within(open).findByRole("region", { name: /Full text of the last reply/ });
  await until(() => text.textContent?.includes("Step 30:"), "the whole reply, fetched");
  fireEvent.keyDown(open, { key: "Escape" });
  await until(() => !sheet(), "the sheet to close");
  await until(() => document.activeElement === pin(), "focus back on the pin");
});

it("gives way to the keyboard, so the terminal keeps its last lines", async () => {
  await start();
  bed.mock.setLastReply(imp, { text: WHOLE, ageSeconds: 30 });
  await until(pin, "the pin");
  fireEvent.focusIn(composer());
  composer().focus();
  await until(() => !pin(), "the pin to hide while the message box has focus");
  composer().blur();
  await until(pin, "the pin to come back");
});

it("says a reply was cut, and pins nothing for a seat with no reply", async () => {
  await start();
  expect(pin(), "a pin with no reply yet").toBeNull();
  bed.mock.setLastReply(imp, { text: `${FIRST}\nMore.`, ageSeconds: 5, truncated: true });
  fireEvent.click(await until(pin, "the pin"));
  await until(() => screen.queryByText("The host sent only the first 8 KiB of this reply."), "the cut note");
});

it("does not pin the reply on a desktop", async () => {
  await start("desktop");
  bed.mock.setLastReply(imp, { text: WHOLE, ageSeconds: 30 });
  await new Promise((done) => setTimeout(done, 400));
  expect(pin()).toBeNull();
});

// COI-3543: a reply is seat-written markdown, drawn formatted. Raw HTML stays text.
const MARKED = [
  "**Done**: merged `PR 304`, see [the notes](https://example.com/notes) <b>raw</b>",
  "",
  "- first **bold** item",
  "- second item with `code`",
  "",
  "```",
  "just aterm-client-gate",
  "```",
  "",
  '<img src=x onerror="window.__pwned = 1">',
].join("\n");

it("reads the last reply as formatted text, and raw HTML never runs", async () => {
  await start();
  bed.mock.setLastReply(imp, { text: MARKED, ageSeconds: 20 });
  const pinned = await until(pin, "the pin");
  expect(pinned.textContent, "no stray marks").toContain("Done: merged PR 304, see the notes <b>raw</b>");
  expect(pinned.textContent).not.toContain("**");
  expect(pinned.textContent).not.toContain("`");
  expect(pinned.querySelector("strong")?.textContent).toBe("Done");

  fireEvent.click(pinned);
  const text = await screen.findByRole("region", { name: /Full text of the last reply/ });
  await until(() => text.querySelectorAll("li").length === 2, "the list");
  expect(text.querySelector("li strong")?.textContent).toBe("bold");
  expect(text.querySelector("pre")?.textContent).toBe("just aterm-client-gate");
  expect(text.textContent).not.toContain("```");
  expect(text.textContent, "the tag shows as the words it is").toContain("<img src=x");
  expect(text.querySelectorAll("img, b, script"), "an element from raw HTML").toHaveLength(0);
  expect((window as unknown as { __pwned?: number }).__pwned).toBeUndefined();

  const link = within(text).getByRole("link", { name: "the notes" });
  expect(link.getAttribute("href")).toBe("https://example.com/notes");
  const opened = vi.spyOn(window, "open").mockReturnValue(null);
  fireEvent.click(link);
  expect(opened).toHaveBeenCalledWith("https://example.com/notes", expect.anything(), expect.anything());
  opened.mockRestore();
});

it("shows no stray mark on a pinned line cut mid-mark", async () => {
  await start();
  bed.mock.setLastReply(imp, { text: "Merged **PR 304 and the `orig", ageSeconds: 5 });
  const pinned = await until(pin, "the pin");
  expect(pinned.textContent).toContain("Merged PR 304 and the orig");
  expect(pinned.textContent).not.toContain("**");
  expect(pinned.textContent).not.toContain("`");
});
