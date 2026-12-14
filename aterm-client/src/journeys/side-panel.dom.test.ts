// COI-3238 item 2: the side panel opens put away, one control opens and closes it
// and the choice is kept, a desktop's control being the rail's button (COI-4717).
// COI-3820: a visible close, Escape on a desktop, closed per seat across reloads,
// and the Browser tab can close its page. Widths and 44px targets are layout.
import { afterEach, expect, it } from "vitest";
import { fireEvent, openSideTab, pause, screen, SEATS, startBed, until, within, type Bed, type Device } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const rail = () => document.querySelector<HTMLElement>("nav.rail");
/** The rail's button for the view this seat is on. */
const toggle = () => document.querySelector<HTMLElement>("[data-rail-current]");
const panel = () => document.querySelector<HTMLElement>("aside.panel");
const close = () => screen.queryByRole("button", { name: "Close the side panel" });
const closePage = () => screen.queryByRole("button", { name: "Close page" });
const calls = () => bed.mock.browserCalls.filter((call) => call.type === "browser_close");

async function open(device: Device = "desktop", options: Parameters<typeof startBed>[0] = {}): Promise<void> {
  bed = await startBed({ device, ...options });
  await bed.openSeat(SEATS.imp);
}

it("opens put away, and one control opens and closes it", async () => {
  await open();
  await pause(300);
  expect(screen.queryByRole("tabpanel", { name: /Views|Browser|Terminal/ }), "open before anyone asked").toBeNull();
  expect(toggle()!.getAttribute("aria-pressed")).toBe("false");
  fireEvent.click(toggle()!);
  await until(() => toggle()!.getAttribute("aria-pressed") === "true", "the rail button to show it open");
  await until(close, "a close at the panel's top edge");
  fireEvent.click(close()!);
  await until(() => !panel(), "the panel to go");
  expect(toggle()!.getAttribute("aria-pressed")).toBe("false");
  expect(document.activeElement, "focus goes back to the button that opens it").toBe(toggle());
});

it("closes on Escape from the panel's heading on a desktop", async () => {
  await open();
  await openSideTab(bed, "Views");
  fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
  await until(() => !panel(), "Escape to close it");
});

it("leaves Escape in the shell to the shell", async () => {
  await open();
  const shell = bed.mock.addTerminal(imp);
  await openSideTab(bed, "Terminal");
  const field = await until(() => document.querySelector<HTMLElement>(".pane .xterm-helper-textarea"), "the shell's input");
  field.focus();
  fireEvent.keyDown(field, { key: "Escape", code: "Escape", keyCode: 27 });
  await until(() => bed.mock.typed(shell).join("").includes("\x1b"), "the shell to get Escape");
  expect(panel(), "the panel closed").toBeTruthy();
});

it("keeps a panel closed for one seat across a reopen while another seat keeps its own", async () => {
  await open();
  fireEvent.click(toggle()!);
  fireEvent.click(await until(close, "the close"));
  await until(() => !panel(), "the panel to go");
  await bed.switchSeat(SEATS.griffin);
  fireEvent.click(await until(toggle, "the toggle"));
  await until(panel, "Griffin-Goose's panel");
  await bed.reopenSeat(SEATS.griffin);
  await until(panel, "Griffin-Goose's panel to stay open");
  await bed.reopenSeat(SEATS.imp);
  await until(toggle, "the toggle");
  await pause(300);
  expect(panel(), "Imp-Dragonfly's stays closed").toBeNull();
});

it("raises a sheet on a phone with a close in its menu, and keeps it put away after a reopen", async () => {
  await open("phone");
  await openSideTab(bed, "Views");
  await until(() => panel()?.getAttribute("data-open") === "true", "the sheet to rise");
  fireEvent.click(panel()!.querySelector("#side-switch")!);
  fireEvent.click(await until(() => screen.queryByRole("button", { name: "Close the sidebar" }), "the menu's close"));
  await until(() => panel()?.getAttribute("data-open") === "false", "the sheet to go down");
  await bed.reopenSeat(SEATS.imp);
  await until(panel, "the panel");
  expect(panel()!.getAttribute("data-open"), "a reopen keeps it put away").toBe("false");
});

it("asks once before closing a page the seat is driving, and Keep it keeps it", async () => {
  bed = await startBed({ device: "desktop", browserClose: true });
  bed.mock.loadPage(imp, { url: "https://example.com/cart", title: "Cart" });
  await bed.openSeat(SEATS.imp);
  await openSideTab(bed, "Browser");
  fireEvent.click(await until(closePage, "Close page"));
  const ask = await until(() => screen.queryByRole("group", { name: "Close this page?" }), "the question");
  expect(ask.textContent).toContain("Imp-Dragonfly is using this page.");
  expect(document.activeElement, "focus waits on the safe choice").toBe(within(ask).getByRole("button", { name: "Keep it" }));
  fireEvent.click(within(ask).getByRole("button", { name: "Keep it" }));
  await until(() => !screen.queryByRole("group", { name: "Close this page?" }), "the question to go");
  expect(calls(), "something was closed").toHaveLength(0);
  fireEvent.click(closePage()!);
  fireEvent.click(within(await until(() => screen.queryByRole("group", { name: "Close this page?" }), "the question again")).getByRole("button", { name: "Close it anyway" }));
  await until(() => calls().length === 1, "the close");
  await until(() => screen.queryByText("You closed the page. Imp-Dragonfly's next page shows up here."), "the note");
  expect(document.querySelector("#side-panel")!.getAttribute("data-tab"), "the panel stays on its Browser tab").toBe("browser");
  bed.mock.loadPage(imp, { url: "https://example.com/next", title: "Next" });
  await until(closePage, "the seat's next page");
});

it("closes a page the person holds without asking", async () => {
  bed = await startBed({ device: "desktop", browserClose: true });
  bed.mock.loadPage(imp, { url: "https://example.com/cart", title: "Cart" });
  await bed.openSeat(SEATS.imp);
  await openSideTab(bed, "Browser");
  fireEvent.click(await until(() => screen.queryByRole("button", { name: "Take control" }), "Take control"));
  await until(() => screen.queryByRole("button", { name: /Hand back/ }), "Hand back");
  fireEvent.click(closePage()!);
  await until(() => calls().length === 1, "the close");
  expect(screen.queryByRole("group", { name: "Close this page?" })).toBeNull();
});

it("offers no Close page on a host without browser-close", async () => {
  await open();
  bed.mock.loadPage(imp, { url: "https://example.com/cart", title: "Cart" });
  await openSideTab(bed, "Browser");
  await until(() => screen.queryByRole("button", { name: "Take control" }), "Take control");
  expect(closePage()).toBeNull();
});

// COI-4717: a desktop's head only names the view, Find and More being on the rail.
// A phone's head holds only the picker, the rest its menu's items (COI-4473).
it.each(["desktop", "phone"] as const)("keeps one row, and Escape closes More before the panel, on a %s", async (device) => {
  await open(device);
  const own = await bed.sidebar();
  const row = () => [...own.querySelector<HTMLElement>(".head")!.querySelectorAll("button")].map((each) => each.id || each.getAttribute("aria-label"));
  expect(row()).toEqual(device === "phone" ? ["side-switch"] : ["Close the side panel"]);
  expect(screen.queryByRole("button", { name: /^View: / }), "View waits under More").toBeNull();
  const menu = await bed.seatMenu();
  for (const name of [/^View: /, /Pin to the top/, /Duplicate this seat/, /Send feedback/]) within(menu).getByRole("button", { name });
  expect(menu.textContent).toContain("Context");
  const pin = within(menu).getByRole("button", { name: /Pin to the top/ });
  pin.focus();
  fireEvent.keyDown(pin, { key: "Escape" });
  await until(() => !menu.isConnected, "the menu to go");
  expect(panel(), "the panel stays").toBeTruthy();
  const back = device === "phone" ? own.querySelector("#side-switch") : within(rail()!).getByRole("button", { name: `More for ${SEATS.imp.name}` });
  expect(document.activeElement, "focus goes back to what opened it").toBe(back);
});

it("closes the panel on the rail button that is already showing, and switches on another", async () => {
  await open();
  await openSideTab(bed, "Views");
  fireEvent.click(within(rail()!).getByRole("button", { name: /^Browser/ }));
  await until(() => document.querySelector("#side-panel")?.getAttribute("data-tab") === "browser", "the other view");
  fireEvent.click(within(rail()!).getByRole("button", { name: /^Browser/ }));
  await until(() => !panel(), "the panel to close");
});

it("names the views beside the rail, and Escape there puts away only the names", async () => {
  await open();
  const expander = within(rail()!).getByRole("button", { name: "Show panel names" });
  fireEvent.click(expander);
  const names = await until(() => screen.queryByRole("group", { name: "Panel names" }), "the names");
  expect(within(names).getAllByRole("button").map((each) => each.textContent?.trim())).toEqual(["Views", "Browser", "Terminal", "Find in output", `More for ${SEATS.imp.name}`]);
  expect(document.activeElement, "the keyboard starts in the list").toBe(within(names).getByRole("button", { name: "Views" }));
  fireEvent.keyDown(document.activeElement!, { key: "Escape" });
  await until(() => !screen.queryByRole("group", { name: "Panel names" }), "the names to go");
  expect(document.activeElement, "focus goes back to the expander").toBe(expander);
  expect(screen.queryByRole("heading", { name: SEATS.imp.name, level: 1 }), "still on the seat").not.toBeNull();
  fireEvent.click(expander);
  fireEvent.click(within(await until(() => screen.queryByRole("group", { name: "Panel names" }), "the names again")).getByRole("button", { name: "Views" }));
  await until(() => document.querySelector("#side-panel")?.getAttribute("data-tab") === "views", "the named panel");
  expect(screen.queryByRole("group", { name: "Panel names" }), "picking one puts the names away").toBeNull();
});

it("holds every seat action in a phone's one menu, with no More inside it", async () => {
  await open("phone");
  await openSideTab(bed, "Views");
  fireEvent.click(panel()!.querySelector("#side-switch")!);
  const menu = await until(() => screen.queryByRole("group", { name: "Sidebar menu" }), "the menu");
  await until(() => within(menu).queryByRole("button", { name: /^View: / }), "the view row");
  for (const name of ["Find in output", /Pin to the top/, /Duplicate this seat/, /Send feedback/, "Close the sidebar"]) within(menu).getByRole("button", { name });
  expect(within(menu).queryByRole("button", { name: /^More for / })).toBeNull();
  expect(menu.textContent).toContain("Context");
});

it("ends the shell from a phone's menu", async () => {
  await open("phone");
  await openSideTab(bed, "Terminal");
  await until(() => document.querySelector(".pane .xterm"), "the shell the tab starts");
  fireEvent.click(panel()!.querySelector("#side-switch")!);
  fireEvent.click(await until(() => screen.queryByRole("button", { name: "End the shell" }), "the item"));
  await until(() => screen.queryByRole("button", { name: /^Open (a new )?terminal$/ }), "the offer of another shell");
  expect(document.activeElement?.id).toBe("side-switch");
});

it("puts More away on a tap elsewhere in the panel", async () => {
  await open();
  await bed.sidebar();
  const own = await bed.seatMenu();
  fireEvent.pointerDown(panel()!.querySelector("#side-panel")!);
  await until(() => !document.querySelector(".seat-menu"), "the menu to go");
  expect(own, "the menu had opened").toBeTruthy();
});
