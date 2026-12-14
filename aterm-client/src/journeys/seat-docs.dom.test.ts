// COI-4979: Kai opens a seat's AGENTS.md from her phone or Mac and sees which host,
// repo and file it is. Read at each ask, so an edit shows on the next one.
import { afterEach, expect, it } from "vitest";
import { fireEvent, openSideTab, screen, SEATS, startBed, until, within, type Bed, type Device } from "./bed.ts";
import type { MockRepo } from "../testing/mock-daemon.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const WIDGETS = { repo: "acme/widgets", branch: "main", files: { "AGENTS.md": "# Widget rules\n\nRead this first.", "docs/build.md": "# Building" } };
const GADGETS = { repo: "acme/gadgets", files: { "AGENTS.md": "# Gadget rules", "README.md": "# Gadgets" } };

async function open(repos: MockRepo[] = [WIDGETS], device: Device = "desktop"): Promise<void> {
  bed = await startBed({ device, seatFiles: true });
  bed.mock.setSeatFiles(imp, repos);
  await bed.openSeat(SEATS.imp);
  await openSideTab(bed, "Docs");
}

const panel = () => document.querySelector<HTMLElement>("#side-panel")!;
const text = (path: string) => within(panel()).queryByRole("region", { name: `Text of ${path}` });
const where = () => panel().querySelector(".where")?.textContent ?? "";

it("opens AGENTS.md at once for one checkout, and names the host, repo, branch and file", async () => {
  await open();
  const shown = await until(() => text("AGENTS.md"), "AGENTS.md on screen");
  expect(shown.textContent).toContain("Read this first.");
  expect(within(panel()).getByRole("heading", { level: 3, name: "AGENTS.md" })).toBeTruthy();
  expect(where()).toMatch(/\S.* \/\/ acme\/widgets \/\/ main/);
});

it("reads the file again on each ask, not a kept copy", async () => {
  await open();
  await until(() => text("AGENTS.md"), "AGENTS.md on screen");
  bed.mock.setSeatFiles(imp, [{ ...WIDGETS, files: { "AGENTS.md": "Changed since." } }]);
  fireEvent.click(screen.getByRole("button", { name: "Read it again" }));
  await until(() => text("AGENTS.md")?.textContent?.includes("Changed since."), "the new text");
});

it("goes back to the list with focus on the file it left, and opens another", async () => {
  await open();
  await until(() => text("AGENTS.md"), "AGENTS.md on screen");
  fireEvent.click(screen.getByRole("button", { name: "Back to the files" }));
  const row = await until(() => screen.queryByRole("button", { name: "AGENTS.md in acme/widgets" }), "the list");
  await until(() => document.activeElement === row, "focus on the row it opened");
  fireEvent.click(screen.getByRole("button", { name: "docs/build.md" }));
  await until(() => text("docs/build.md"), "the doc on screen");
});

it("lists every checkout when there are several, and reads none until one is picked", async () => {
  await open([GADGETS, WIDGETS]);
  await until(() => screen.queryByRole("button", { name: "AGENTS.md in acme/gadgets" }), "the list");
  expect(screen.getByRole("button", { name: "AGENTS.md in acme/widgets" })).toBeTruthy();
  expect(bed.mock.seatFileReads).toEqual([]);
  fireEvent.click(screen.getByRole("button", { name: "AGENTS.md in acme/widgets" }));
  await until(() => text("AGENTS.md")?.textContent?.includes("Widget rules"), "that repo's file");
  expect(bed.mock.seatFileReads).toEqual(["acme/widgets/AGENTS.md"]);
});

it("says so when the seat has no file to show, and looks again on request", async () => {
  await open([]);
  await until(() => panel().textContent?.includes("no AGENTS.md, README.md or docs"), "the empty state");
  bed.mock.setSeatFiles(imp, [WIDGETS]);
  fireEvent.click(screen.getByRole("button", { name: "Look again" }));
  await until(() => text("AGENTS.md"), "the file that has appeared");
});

it("says why the host refused, and asks again", async () => {
  await open([GADGETS, WIDGETS]);
  const row = await until(() => screen.queryByRole("button", { name: "AGENTS.md in acme/widgets" }), "the list");
  bed.mock.refuseSeatFiles("secret");
  fireEvent.click(row);
  const alert = await until(() => within(panel()).queryByRole("alert"), "the refusal");
  expect(alert.textContent).toContain("holds a private key");
  bed.mock.refuseSeatFiles(null);
  fireEvent.click(within(alert).getByRole("button", { name: "Try again" }));
  await until(() => text("AGENTS.md"), "the file after all");
});

it("offers no Docs view on a host that does not read them", async () => {
  bed = await startBed({ device: "desktop" });
  await bed.openSeat(SEATS.imp);
  await openSideTab(bed, "Views");
  expect(screen.queryByRole("button", { name: /^Docs/ })).toBeNull();
});

it("opens from the view menu on a phone", async () => {
  await open([WIDGETS], "phone");
  await until(() => text("AGENTS.md"), "AGENTS.md on screen");
});
