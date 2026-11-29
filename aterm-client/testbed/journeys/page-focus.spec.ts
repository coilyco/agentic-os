// COI-3905: a seat brings one of its pages up. Beside the seat it docks atop the Views
// tab, under a pinned question. On a phone a question keeps the sheet down, so a row
// above the card opens the page. The host's frames are scripted here.
import { readFileSync } from "node:fs";
import { expect, kindOf, SEATS, test, type Bed } from "../harness.ts";

test.use({ mockOptions: { artifacts: true } });

const imp = SEATS.imp.id;
const DESK = readFileSync(new URL("../fixtures/desk-page.html", import.meta.url), "utf8");
const page = { id: "desk-1", title: "Desk", url: "https://claude.ai/artifact/desk-1", html: DESK, standing: false, waiting: false };
const ask = { type: "ask", ask: { id: "about-desk", session: imp, header: "Desk", question: "Does the desk read right?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false } };
const focus = (bed: Bed, id = "desk-1") => bed.mock.push({ type: "artifact_focus", session: imp, artifact_id: id });
const docked = (bed: Bed) => bed.page.getByRole("region", { name: "Desk" });

test("a focus for a page the host does not hold changes nothing", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  focus(bed, "nope");
  await expect(bed.page.getByRole("heading", { name: "Does the desk read right?" })).toHaveCount(0);
  await expect(docked(bed)).toHaveCount(0);
});

test.describe("beside the seat", () => {
  test.beforeEach(({}, info) => test.skip(kindOf(info) !== "desktop", "the panel beside the seat"));

  test("the page docks at the top of Views, under the question, and opens full size", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.addArtifact(imp, page);
    focus(bed);
    bed.mock.push(ask);
    await expect(bed.page.locator("#side-panel")).toHaveAttribute("data-tab", "views");
    await expect(docked(bed).locator("iframe")).toBeVisible();
    await expect(docked(bed).locator("iframe")).toHaveAttribute("sandbox", "allow-scripts");
    const question = (await bed.page.locator("aside.panel .question").boundingBox())!;
    const frame = (await docked(bed).locator("iframe").boundingBox())!;
    expect(frame.y, "the page sits under the question").toBeGreaterThan(question.y + question.height - 1);
    await bed.step("docked", { compare: false });
    await docked(bed).getByRole("button", { name: "Open Desk full size" }).click();
    await expect(bed.page.getByRole("dialog")).toContainText("Desk");
  });

  test("Close puts the docked page away and leaves the list", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.addArtifact(imp, page);
    focus(bed);
    await expect(docked(bed)).toBeVisible();
    await docked(bed).getByRole("button", { name: "Put the page away" }).click();
    await expect(docked(bed)).toHaveCount(0);
    await expect(bed.page.getByRole("heading", { name: /Pages for you/ })).toBeVisible();
  });
});

test.describe("on a phone", () => {
  test.beforeEach(({}, info) => test.skip(kindOf(info) !== "phone", "the sheet below the split"));

  test("with no question the sheet rises on the docked page", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.addArtifact(imp, page);
    focus(bed);
    await expect(docked(bed).locator("iframe")).toBeVisible();
    const box = (await docked(bed).boundingBox())!;
    expect(box.x + box.width, "inside the screen").toBeLessThanOrEqual(bed.page.viewportSize()!.width + 1);
  });

  test("with a question up, one row above the card opens the page", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.addArtifact(imp, page);
    focus(bed);
    bed.mock.push(ask);
    const row = bed.page.getByRole("button", { name: /asking about a page.*Desk/ });
    await expect(row).toBeVisible();
    const card = (await bed.page.getByText("Does the desk read right?").boundingBox())!;
    const box = (await row.boundingBox())!;
    expect(box.y + box.height, "the row sits above the question").toBeLessThanOrEqual(card.y + 1);
    expect(box.height, "a 44px target").toBeGreaterThanOrEqual(44);
    await expect(bed.page.locator("section.card").getByRole("button", { name: /No/ }), "every answer still on screen").toBeInViewport();
    await bed.step("asking", { compare: false });
    await row.click();
    await expect(bed.page.getByRole("dialog")).toContainText("Desk");
    await bed.page.getByRole("button", { name: "Back" }).click();
    await expect(bed.page.getByText("Does the desk read right?"), "Back returns to the question").toBeVisible();
  });
});
