// a host with no seat open rests on the overview. The logo is its own screen.
// coilyco's mark is on Settings only. COI-4133: a phone with one host
// repeats neither the host chip nor Roles and Settings. Font size, where a mark sits and
// whether it decoded are the engine's, so not here.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, seatRows, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.unstubAllEnvs();
});

const overview = () => screen.queryByRole("region", { name: "Seats" });
const seatRow = () => within(overview()!).queryAllByRole("button", { name: new RegExp(SEATS.imp.name) })[0];
const byline = (root: Element) => ({
  marks: [...root.querySelectorAll(".by img")].map((img) => img.classList[0] ?? ""),
  words: root.querySelector(".by .words")?.textContent,
});

async function toOverview(options: Parameters<typeof startBed>[0] = {}): Promise<HTMLElement> {
  bed = await startBed(options);
  await bed.load();
  fireEvent.click(await bed.host());
  return until(overview, "the overview");
}

it("shows the seats by what they want of you, and a seat opens from there", async () => {
  const home = await toOrder();
  expect(home).toBeTruthy();
  const row = await until(seatRow, "a seat row");
  expect(screen.queryByText("Pick a seat from the list to open its terminal."), "the old host page").toBeNull();
  fireEvent.click(row);
  await until(() => document.querySelector(".xterm"), "the seat's terminal");
  await until(() => !overview(), "the overview to give way to the seat");
});

async function toOrder(): Promise<HTMLElement> {
  const home = await toOverview();
  const order = ["Waiting", "Working", "Done"];
  await until(() => within(home).queryAllByRole("heading", { level: 2 }).length > 0, "the groups");
  const headings = within(home).getAllByRole("heading", { level: 2 }).map((h) => h.textContent ?? "").filter((text) => !/^Waiting on you/.test(text));
  const seen = headings.map((text) => order.findIndex((title) => text.startsWith(title)));
  expect(seen.every((index) => index >= 0), `headings ${headings.join(" | ")}`).toBe(true);
  expect(seen, "in the order needs you, working, done").toEqual([...seen].sort((a, b) => a - b));
  return home;
}

it("puts Treehouse alone on the overview, with no coilyco mark", async () => {
  const home = await toOverview();
  const brand = within(home).getByRole("button", { name: /^Treehouse\./ });
  const read = byline(home);
  expect(read.marks).toEqual(["canopy"]);
  expect(read.words).toBe("Treehouse");
  expect(brand.querySelectorAll("img")).toHaveLength(1);
  expect(document.querySelector("img.coil"), "nowhere on screen").toBeNull();
});

it("makes the logo screen the mark and the word, and one tap or Escape returns to the seats", async () => {
  const home = await toOverview();
  fireEvent.click(within(home).getByRole("button", { name: /^Treehouse\. Logo screen/ }));
  const logo = await screen.findByRole("region", { name: "Treehouse" });
  expect(logo.textContent?.replace(/\s+/g, " ").trim(), "the words and nothing else").toBe("Treehouse");
  expect(byline(logo).marks).toEqual(["canopy"]);
  fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
  await screen.findByRole("heading", { name: "Seats", level: 1 });
});

const seat = (n: string, identity: string, extra: Record<string, unknown> = {}) => ({
  name: `eng-platform-${n}`, role: "eng-platform", identity, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false,
  pending: 0, scene: "claude-idle", state: "idle", ref: n.padEnd(8, "0").slice(0, 8), background: 0, ...extra,
});
const MIXED = [
  seat("asks0001", "Asks-Ox", { activity: "Waiting on a merge call", activity_age_seconds: 30 }),
  // Not ready is how the client reads a seat as working: ready and silent is idle.
  // Inside the 180s start grace, since a longer start reads as parked (COI-5394).
  seat("busy0001", "Busy-Ox", { ready: false, activity: "Rebuilding the gate", activity_age_seconds: 30, state_seconds: 90 }),
  seat("calm0001", "Calm-Ox", { activity: "Pushed the branch", activity_age_seconds: 30, state_seconds: 600 }),
] as never;

it("moves a seat that asks to Waiting, with Answer, above the one working and the one done", async () => {
  const home = await toOverview({ sessions: MIXED });
  const titles = () => within(home).queryAllByRole("heading", { level: 2 }).map((h) => h.textContent ?? "").filter((text) => !/^Waiting on you/.test(text));
  await until(() => titles().length === 2, "the two groups");
  expect(titles().map((t) => t.split(/\s/)[0])).toEqual(["Working", "Done"]);
  bed.mock.push({
    type: "ask",
    ask: { id: "ask-1", session: "eng-platform-asks0001", header: "Merge", question: "Merge the fix?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
  });
  await until(() => titles().length === 3, "three groups");
  expect(titles().map((t) => t.split(/\s/)[0])).toEqual(["Waiting", "Working", "Done"]);
  const rows = seatRows(home);
  expect(rows[0]!.textContent).toContain("Asks-Ox");
  expect(within(rows[0]!).getAllByRole("button")[0]!.getAttribute("aria-label")).toContain("Answer");
  expect(rows.map((row) => !!row.querySelector(".ask-badge"))).toEqual([true, false, false]);
  expect(rows[1]!.textContent).toContain("Busy-Ox");
  expect(rows[2]!.textContent).toContain("Calm-Ox");
  fireEvent.click(within(rows[0]!).getAllByRole("button")[0]!);
  await until(() => document.querySelector(".card"), "the question on the screen");
});

it("with one host on a phone, has no host chip and one Roles and one Settings", async () => {
  // A dev build adds a Mock host row, which a person's build does not have.
  vi.stubEnv("DEV", false);
  const home = await toOverview({ device: "phone" });
  expect(home.textContent).toContain("this Mac //");
  expect(screen.queryByRole("tab", { name: /this Mac/ }), "a chip for the only host").toBeNull();
  expect(screen.getByRole("tabpanel", { name: "this Mac" }), "the panel keeps its name").toBeTruthy();
  const once = () => {
    for (const name of ["Roles", "Settings"]) expect(screen.getAllByRole("button", { name })).toHaveLength(1);
  };
  once();
  // The logo screen has no header, so the list under it keeps both.
  fireEvent.click(within(home).getByRole("button", { name: /^Treehouse\./ }));
  await screen.findByRole("region", { name: "Treehouse" });
  once();
  expect(screen.queryByRole("tab", { name: /this Mac/ }), "a lone chip there").toBeNull();
});

it("with two hosts on a phone, switches from inside Start a seat", async () => {
  bed = await startBed({ device: "phone" });
  const server = await bed.another({ sessions: [] });
  localStorage.setItem("aterm.hosts.v1", JSON.stringify([{ label: "server", address: server.address }]));
  await bed.load();
  fireEvent.click(await bed.host());
  await until(overview, "the overview");
  expect(overview()!.textContent).toContain("this Mac //");
  await bed.unfold();
  fireEvent.click(await until(() => screen.queryByRole("tab", { name: /^server/ }), "the server's row"));
  await until(() => overview()?.textContent?.includes("server //"), "the server's overview");
});

it("pairs coilyco's mark with Treehouse's on Settings", async () => {
  await toOverview();
  fireEvent.click(screen.getAllByRole("button", { name: "Settings" })[0]!);
  const settings = await screen.findByRole("region", { name: "Settings" });
  expect(byline(settings)).toEqual({ marks: ["coil", "canopy"], words: "Treehouse by coilyco" });
  expect(document.querySelectorAll("img.coil"), "once, on the page").toHaveLength(1);
});
