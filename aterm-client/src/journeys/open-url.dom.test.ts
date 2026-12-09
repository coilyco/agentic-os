// COI-3258: a seat's page waits in a card, and a click loads it in that seat's browser.
// COI-3328: a card nobody is looking at still pulls the eye, the way a seat asking does.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const URL = "https://accounts.example.com/login?state=SECRET";
const card = () => screen.queryByRole("region", { name: "A seat opened a page" });
const driven = () => bed.mock.browserCalls.filter((call) => call.type === "browser_control" || call.type === "browser_navigate");
const push = (session: string, url: string) => bed.mock.push({ type: "open_url", session, url });

async function open(device: "desktop" | "phone" = "desktop") {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.griffin);
}

it("a seat's page waits in a card and moves nothing", async () => {
  await open();
  await until(() => bed.mock.browserCalls.some((call) => call.type === "subscribe" && call.channel === "open_url"), "the client to say it can show a page");
  push(SEATS.beetle.id, URL);
  const shown = await until(card, "the card");
  expect(shown.textContent).toContain("Beetle-Ox opened a page");
  expect(shown.textContent).toContain("accounts.example.com/login?…");
  expect(shown.textContent, "a login's state is never shown").not.toContain("SECRET");
  expect(screen.queryByRole("heading", { name: SEATS.griffin.name, level: 1 })).not.toBeNull();
  expect(driven(), "nothing took control before a click").toEqual([]);
});

it("Show here switches to that seat, shows its browser, takes control and loads the page", async () => {
  await open();
  push(SEATS.beetle.id, URL);
  fireEvent.click(within(await until(card, "the card")).getByRole("button", { name: /Show here/ }));
  await until(() => !card(), "the card to go");
  await screen.findByRole("heading", { name: SEATS.beetle.name, level: 1 });
  await until(() => document.querySelector("#side-panel")?.getAttribute("data-tab") === "browser", "the seat's browser tab");
  await until(() => driven().length === 2, "control, then the page");
  expect(driven(), "control is taken, then the page is loaded").toEqual([
    { type: "browser_control", session: SEATS.beetle.id, take: true },
    { type: "browser_navigate", session: SEATS.beetle.id, url: URL },
  ]);
  const address = () => screen.queryByLabelText("Page address") as HTMLInputElement | null;
  await until(() => address()?.value === URL, "the address field to show the page");
});

it("Not now clears the card and touches nothing", async () => {
  await open();
  push(SEATS.beetle.id, URL);
  fireEvent.click(within(await until(card, "the card")).getByRole("button", { name: "Not now" }));
  await until(() => !card(), "the card to go");
  expect(driven()).toEqual([]);
});

it("a second link from the same seat is one card, and two seats count behind the newest", async () => {
  await open();
  push(SEATS.beetle.id, URL);
  push(SEATS.beetle.id, URL);
  const shown = await until(card, "the card");
  await until(() => shown.textContent?.includes("Beetle-Ox opened a page"), "the first seat named");
  expect(shown.textContent).not.toContain("more");
  push(SEATS.turtle.id, "https://docs.example.com/");
  await until(() => card()?.textContent?.includes("Turtle-Ox opened a page, and 1 more is waiting"), "the count behind the newest");
});

it.each(["desktop", "phone"] as const)("a seat's page card is a waiting seat: the title says so, on a %s", async (device) => {
  await open(device);
  expect(document.title).toBe("Treehouse");
  push(SEATS.beetle.id, URL);
  await until(() => document.title === "(1) Beetle-Ox opened a page // Treehouse", "the tab title to name who opened a page");
  if (device === "phone") await until(() => screen.queryAllByRole("status").find((each) => each.textContent?.includes("Beetle-Ox opened a page")), "the status line");
  fireEvent.click(within(await until(card, "the card")).getByRole("button", { name: "Not now" }));
  await until(() => document.title === "Treehouse", "an answered card to stop waiting");
});
