// both empty screens carry one hidden canopy, and the words stay a status.
// Where it sits and how faint it is are the engine's, so not here.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.unstubAllEnvs();
});

/** The status words beside a canopy, and what the canopy tells a screen reader. */
function canopied(root: Element) {
  const block = [...root.querySelectorAll("img[aria-hidden='true']")].map((img) => img.parentElement!).find((el) => el.querySelector("[role='status']"));
  if (!block) return null;
  const img = block.querySelector("img")!;
  return { alt: img.getAttribute("alt"), hidden: img.getAttribute("aria-hidden"), said: block.querySelector("[role='status']")!.textContent?.replace(/\s+/g, " ").trim() };
}

it("shows the canopy over both lines on an overview with no seats", async () => {
  bed = await startBed({ sessions: [] });
  await bed.load();
  fireEvent.click(await bed.host());
  const overview = await screen.findByRole("region", { name: "Seats" });
  const read = await until(() => canopied(overview), "the empty overview");
  expect(read).toMatchObject({ alt: "", hidden: "true" });
  expect(read.said).toBe("No one is up in the tree yet. Nothing is running on this Mac. Start a seat from the roles in the list.");
});

it("shows the same canopy in a transcript with nothing in it", async () => {
  bed = await startBed({ transcript: true });
  bed.mock.setTranscript(SEATS.imp.id, []);
  await bed.load();
  await bed.openSeat(SEATS.imp);
  await bed.pickView("Focus");
  const transcript = await screen.findByRole("region", { name: "Transcript" });
  const read = await until(() => canopied(transcript), "the empty transcript");
  expect(read).toMatchObject({ alt: "", hidden: "true" });
  expect(read.said).toBe("Quiet up here. No messages yet. View, in the seat's sidebar, shows its own screen as Raw.");
  expect(within(transcript).queryByText(/Climbing up/), "not still reading").toBeNull();
});

it("keeps a faint canopy behind a seat overview that has seats, hidden from a screen reader (COI-5263)", async () => {
  bed = await startBed();
  await bed.load();
  fireEvent.click(await bed.host());
  const overview = await screen.findByRole("region", { name: "Seats" });
  const back = await until(() => overview.querySelector<HTMLElement>(".backdrop"), "the canopy behind the page");
  expect(back.getAttribute("aria-hidden")).toBe("true");
  expect(back.querySelector("img")!.getAttribute("alt")).toBe("");
});
