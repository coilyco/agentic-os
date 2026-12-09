// COI-3914: a host that stops answering the transcript shows a round hourglass over the
// search button, not a line by the composer. A tap says what and when, Retry reads again.
// Where it sits and its target size are layout, so only what it says and does is here.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed, type Device } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const said = (n: number) => ({ id: `r${n}`, kind: "reply", text: `Reply number ${n}.`, complete: true });
const feed = () => document.querySelector<HTMLElement>(".transcript");
const hourglass = () => screen.queryByRole("button", { name: "Host not answering" });

it.each(["desktop", "phone"] as const)("shows the hourglass while the host is silent, says when it last answered, and brings it back on Retry, on a %s", async (device: Device) => {
  // A desktop opens on the screen, so it is set to open on the transcript.
  bed = await startBed({ device, transcript: true, transcriptSearch: true });
  localStorage.setItem("aterm.seat-view-default.v1", "focus");
  bed.mock.setTranscript(imp, [{ id: "p1", kind: "prompt", text: "Why is the stripe wrong?" }, said(1)]);
  await bed.openSeat(SEATS.imp);
  await until(() => feed()?.textContent?.includes("Reply number 1."), "the transcript");
  expect(hourglass(), "an hourglass while the host answers").toBeNull();

  // A reason the client does not know is a host that did not answer, not a refusal.
  bed.mock.refuseTranscript(imp, "host_down");
  const glass = await until(hourglass, "the hourglass", 10000);
  expect(within(feed()!).getAllByRole("status").filter((s) => s.textContent?.includes("Host not answering."))).toHaveLength(1);
  expect(feed()!.textContent, "the line by the composer is still there").not.toContain("Not updating. The host did not answer.");

  fireEvent.click(glass);
  await until(() => hourglass()?.getAttribute("aria-expanded") === "true", "the note to open");
  const note = screen.getByRole("group", { name: "Host not answering" });
  expect(note.textContent).toContain("Not updating. The host did not answer.");
  expect(note.textContent).toMatch(/It last answered/);

  // Retry while still silent keeps it, and once the host answers it goes.
  const before = bed.mock.transcriptCalls.length;
  fireEvent.click(within(note).getByRole("button", { name: "Retry" }));
  await until(() => bed.mock.transcriptCalls.length > before, "Retry to read again");
  expect(hourglass()).toBeTruthy();
  bed.mock.refuseTranscript(imp, null);
  bed.mock.appendTranscript(imp, [said(2)]);
  fireEvent.click(within(screen.getByRole("group", { name: "Host not answering" })).getByRole("button", { name: "Retry" }));
  await until(() => !hourglass(), "the hourglass to go");
  await until(() => feed()?.textContent?.includes("Reply number 2."), "the new reply");
});
