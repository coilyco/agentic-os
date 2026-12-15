// COI-4957: a page a seat showed stays in its transcript, opens any number of times, and
// the message typed after backing out says which page it is about. The soft keyboard and
// where the card's X sits are layout, which jsdom does not draw.
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, pressSend, screen, SEATS, startBed, typeInto, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const id = "pg_abcdefghijklmnopqrst";
const step = { id: "t1", kind: "tool", tool: { name: "mcp__treehouse__host_page", class: "mcp", summary: "Called treehouse.host_page", output: `hosted ${id}, shown to 1 clients`, ok: true }, at: "2026-12-14T21:00:00Z" };
const page = { id, title: "Parity gaps", origin: "treehouse", url: "", html: "<p>gaps</p>", standing: false, waiting: false };

const openButton = () => document.querySelector<HTMLButtonElement>(`.transcript button[data-page="${id}"]`);
const chip = () => screen.queryByRole("button", { name: "Remove the reference to Parity gaps" });
const reader = () => screen.queryByRole("dialog", { name: "Parity gaps" });

async function seat(device: "desktop" | "phone") {
  bed = await startBed({ device, transcript: true, artifacts: true });
  bed.mock.setTranscript(imp, [step]);
  await bed.openSeat(SEATS.imp);
  await bed.pickView("Focus");
  bed.mock.addArtifact(imp, page);
  await until(() => openButton()?.getAttribute("aria-label") === "Open Parity gaps", "the entry with its title");
}

async function openAndBack() {
  fireEvent.click(openButton()!);
  const open = await until(reader, "the reader");
  fireEvent.click(within(open).getByRole("button", { name: "Back" }));
  await until(() => !reader() && document.activeElement === composer(), "the composer to take focus");
}

it.each(["desktop", "phone"] as const)("on a %s: the entry opens again and again, and the reply names the page", async (device) => {
  await seat(device);
  for (let time = 0; time < 3; time++) await openAndBack();
  expect(openButton(), "still there").toBeTruthy();
  expect(chip()).toBeTruthy();
  expect(composer().getAttribute("aria-describedby")).toContain("composer-about");

  typeInto(composer(), "the second gap is closed");
  await pressSend();
  await until(() => bed.mock.typed(imp).join("").includes("re: Parity gaps\nthe second gap is closed"), "the seat to get both");
  await until(() => !chip(), "the reference to go with its message");
});

it.each(["desktop", "phone"] as const)("on a %s: the reference reopens its page and the draft stays", async (device) => {
  await seat(device);
  await openAndBack();
  typeInto(composer(), "about the second gap");
  fireEvent.click(screen.getByRole("button", { name: "Reopen Parity gaps" }));
  const open = await until(reader, "the reader again");
  fireEvent.click(within(open).getByRole("button", { name: "Back" }));
  await until(() => !reader() && document.activeElement === composer(), "the composer to take focus");
  expect(composer().value).toBe("about the second gap");
  expect(chip()).toBeTruthy();
});

it("the reference can be removed, and the message goes without it", async () => {
  await seat("phone");
  await openAndBack();
  fireEvent.click(chip()!);
  await until(() => !chip(), "the chip to go");
  typeInto(composer(), "unrelated");
  await pressSend();
  await until(() => bed.mock.typed(imp).join("").includes("unrelated"), "the send");
  expect(bed.mock.typed(imp).join("")).not.toContain("re:");
});

it("a published page leaves the same reference", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  const { app } = await import("../lib/app.svelte");
  Object.assign(app.hostedPages, { open: { page: id, title: "Parity gaps", url: "https://pages.invalid/x", load: 1 } });
  const open = await until(reader, "the reader");
  fireEvent.click(within(open).getByRole("button", { name: "Back" }));
  await until(() => chip() && document.activeElement === composer(), "the chip and the focused composer");
  const { pageRef } = await import("../lib/page-ref.svelte.ts");
  expect(pageRef.current?.hosted, "so it reopens in the published reader").toBe(true);
});
