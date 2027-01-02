// a file dropped on the shell beside a seat is uploaded to the shell's host and its
// quoted path typed at the cursor with no Enter. The seat's own composer is untouched.
import { afterEach, expect, it } from "vitest";
import { fireEvent, openSideTab, SEATS, startBed, until, type Bed } from "./bed.ts";
import type { Scene } from "../testing/scenes.ts";

let bed: Bed;
afterEach(() => bed.stop());

const shell = (): Scene => ({ render: () => ["$ "], input: () => true });
const drop = (target: Element, ...files: File[]) => fireEvent.drop(target, { dataTransfer: { types: ["Files"], files } });

async function open(options: Parameters<typeof startBed>[0] = { files: 100_000_000 }): Promise<{ pane: Element; name: string }> {
  bed = await startBed(options);
  await bed.openSeat(SEATS.griffin);
  const name = bed.mock.addTerminal(SEATS.griffin.id, shell());
  await openSideTab(bed, "Terminal");
  const pane = await until(() => document.querySelector(".pane:has(.xterm-helper-textarea)"), "the shell");
  return { pane, name };
}
const note = () => Array.from(document.querySelectorAll(".pane [role=status]"), (each) => each.textContent).join(" ");

it("uploads a dropped file and types its quoted path, never Enter", async () => {
  const { pane, name } = await open();
  drop(pane, new File(["hello"], "my notes.txt", { type: "text/plain" }));
  await until(() => bed.mock.typed(name).length > 0, "the path typed");
  expect(bed.mock.fileUploads[0]).toMatchObject({ session: name, name: "my notes.txt" });
  const typed = bed.mock.typed(name).join("");
  expect(typed).toBe(`'/tmp/aterm/images/${name}-1/1-my-notes.txt'`);
  expect(typed).not.toMatch(/[\r\n]/);
  expect(document.querySelector("form.composer button[aria-label^='Remove']"), "the composer took nothing").toBeNull();
});

it("shows the drop target while a file is over the shell", async () => {
  const { pane } = await open();
  fireEvent.dragOver(pane, { dataTransfer: { types: ["Files"] } });
  await until(() => pane.classList.contains("dropping"), "the cue");
  fireEvent.dragLeave(pane, { relatedTarget: document.body });
  await until(() => !pane.classList.contains("dropping"), "the cue to go");
});

it("says the daemon's reason when the host refuses, and types nothing", async () => {
  const { pane, name } = await open();
  bed.mock.refuseUploads("disk_full");
  drop(pane, new File(["x"], "a.txt"));
  await until(() => note().includes("The host's disk has no room for that file."), "the refusal in words");
  expect(bed.mock.typed(name)).toEqual([]);
});

it("a read-only browser uploads nothing and says it can only watch", async () => {
  const { pane, name } = await open({ files: 100_000_000, lock: true });
  const handled = drop(pane, new File(["x"], "a.txt"));
  expect(handled, "the browser must not open the file over the app").toBe(false);
  await until(() => note().includes("can watch the shell but not type into it"), "the watch-only words");
  expect(bed.mock.fileUploads).toHaveLength(0);
  expect(bed.mock.typed(name)).toEqual([]);
});
