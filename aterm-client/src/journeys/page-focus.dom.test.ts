// a seat brings one of its pages up. Beside the seat it docks atop the Views
// tab, under a pinned question. On a phone a question keeps the sheet down, so a row
// above the card opens the page. The host's frames are scripted here. Where things sit
// relative to each other is layout, which jsdom does not draw.
import { readFileSync } from "node:fs";
import { afterEach, expect, it } from "vitest";
import { fireEvent, openCard, screen, SEATS, startBed, type Bed, until, within } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const DESK = readFileSync(`${import.meta.dirname}/../testing/fixtures/desk-page.html`, "utf8");
const page = { id: "desk-1", title: "Desk", url: "https://claude.ai/artifact/desk-1", html: DESK, standing: false, waiting: false };
const ask = { type: "ask", ask: { id: "about-desk", session: imp, header: "Desk", question: "Does the desk read right?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false } };
const focus = (id = "desk-1") => bed.mock.push({ type: "artifact_focus", session: imp, artifact_id: id });
const docked = () => screen.queryByRole("region", { name: "Desk" });
const heading = () => screen.queryByRole("heading", { name: "Does the desk read right?" });

async function open(device: "desktop" | "phone") {
  bed = await startBed({ device, artifacts: true });
  await bed.openSeat(SEATS.imp);
}

it("a focus for a page the host does not hold changes nothing", async () => {
  await open("desktop");
  focus("nope");
  await new Promise((done) => setTimeout(done, 300));
  expect(heading()).toBeNull();
  expect(docked()).toBeNull();
});

it("beside the seat the page docks at the top of Views, and opens full size", async () => {
  await open("desktop");
  bed.mock.addArtifact(imp, page);
  focus();
  bed.mock.push(ask);
  await openCard();
  await until(() => document.querySelector("#side-panel")?.getAttribute("data-tab") === "views", "the Views tab");
  const dock = await until(docked, "the docked page");
  expect(dock.querySelector("iframe")?.getAttribute("sandbox")).toBe("allow-scripts allow-forms");
  await until(() => document.querySelector("aside.panel .question"), "the pinned question");
  fireEvent.click(within(dock).getByRole("button", { name: "Open Desk full size" }));
  const reader = await screen.findByRole("dialog");
  expect(reader.textContent).toContain("Desk");
});

it("Close puts the docked page away and leaves the list", async () => {
  await open("desktop");
  bed.mock.addArtifact(imp, page);
  focus();
  const dock = await until(docked, "the docked page");
  fireEvent.click(within(dock).getByRole("button", { name: "Put the page away" }));
  await until(() => !docked(), "the page to go");
  await until(() => screen.queryByRole("heading", { name: /Pages for you/ }), "the list of pages");
});

it("on a phone with no question the sheet rises on the docked page", async () => {
  await open("phone");
  bed.mock.addArtifact(imp, page);
  focus();
  const dock = await until(docked, "the docked page");
  expect(dock.querySelector("iframe")).not.toBeNull();
});

it("on a phone with a question up, one row above the card opens the page", async () => {
  await open("phone");
  bed.mock.addArtifact(imp, page);
  focus();
  bed.mock.push(ask);
  await openCard();
  const row = await until(() => screen.queryByRole("button", { name: /asking about a page.*Desk/ }), "the row above the card");
  fireEvent.click(row);
  // The question's sheet is a dialog too, and the page's reader opens over it.
  const reader = await screen.findByRole("dialog", { name: page.title });
  expect(reader.textContent).toContain("Desk");
  fireEvent.click(within(reader).getByRole("button", { name: "Back" }));
  await until(heading, "Back to return to the question");
});
