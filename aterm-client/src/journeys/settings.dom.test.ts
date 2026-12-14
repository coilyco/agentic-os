// COI-3521: one Settings page, reached from home, holding this device's settings.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const stored = (key: string) => localStorage.getItem(key);
const SEATS_BUTTON = /Seats, starting a seat, hosts and settings/;
const settings = () => screen.queryByRole("region", { name: "Settings" });

/** Home, then the Settings entry beside Roles. */
async function openFromHome(): Promise<HTMLElement> {
  await bed.reload();
  fireEvent.click(await bed.host());
  const home = await screen.findByRole("region", { name: "Seats" });
  fireEvent.click(within(home).getByRole("button", { name: "Settings" }));
  return until(settings, "the Settings page");
}

it("opens from home, changes take effect, and Back returns", async () => {
  bed = await startBed();
  const page = await openFromHome();
  expect(page.textContent).toContain("These apply to this device only.");
  for (const name of ["Alerts", "Seats by role", "New seats open in", "Terminal text", "Hosts on this device", "Install Treehouse as an app"]) {
    // Some groups wait on the roster, so each is waited for.
    await until(() => within(page).queryByRole("heading", { name }), `the ${name} heading`);
  }
  // Sound is on by default for the coordinator's ping, and off is kept at once.
  const sound = within(page).getByRole("switch", { name: "Sound" }) as HTMLInputElement;
  expect(sound.checked).toBe(true);
  fireEvent.click(sound);
  expect(JSON.parse(stored("aterm.attention.v1") ?? "{}").sound, "stored without a reload").toBe(false);

  const size = page.querySelector("output")!;
  expect(size.textContent).toBe("14px");
  fireEvent.click(within(page).getByRole("button", { name: "Smaller text" }));
  await until(() => size.textContent === "13px", "13px");
  expect(stored("aterm.terminal-text-size.v1")).toBe("13");
  fireEvent.click(within(page).getByRole("button", { name: /Reset to 14px/ }));
  await until(() => size.textContent === "14px", "14px");

  fireEvent.click(within(page).getByRole("button", { name: "Back" }));
  await until(() => !settings(), "Settings to go");
  await screen.findByRole("region", { name: "Seats" });
});

it.each(["desktop", "phone"] as const)("opens from a seat's menu, and picking a seat closes it, on a %s", async (device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  if (device === "desktop") {
    const nav = await screen.findByRole("navigation", { name: "Hosts and sessions" });
    fireEvent.click(within(nav).getByRole("button", { name: "Settings" }));
  } else {
    fireEvent.click(await screen.findByRole("button", { name: SEATS_BUTTON }));
    fireEvent.click(await until(() => screen.queryByRole("button", { name: "Settings" }), "the Settings entry"));
  }
  await until(settings, "the Settings page");
  await bed.switchSeat(SEATS.beetle);
  await until(() => !settings(), "picking a seat closes Settings");
  await until(() => document.querySelector(".xterm"), "the seat's terminal");
});

it("a seat opens in the view chosen in Settings, and keeps its own pick", async () => {
  bed = await startBed({ transcript: true });
  const page = await openFromHome();
  const opens = within(page).getByRole("radiogroup", { name: "New seats open in" });
  expect(within(opens).getByRole("radio", { name: "Auto" }).getAttribute("aria-checked"), "Auto until chosen").toBe("true");
  fireEvent.click(within(opens).getByRole("radio", { name: "Default" }));
  await until(() => within(opens).getByRole("radio", { name: "Default" }).getAttribute("aria-checked") === "true", "Default chosen");
  expect(stored("aterm.seat-view-default.v1"), "stored without a reload").toBe("default");
  fireEvent.click(within(page).getByRole("button", { name: "Back" }));
  fireEvent.click(await until(() => bed.entry(SEATS.beetle), "Beetle-Ox"));
  await until(() => document.querySelector("#composer-input"), "the composer");
  const view = async () => (await within(await bed.seatMenu()).findByRole("button", { name: /^View: / })).getAttribute("aria-label");
  expect(await view(), "the seat opens in the chosen view").toBe("View: Default. Change the view");
  await bed.pickView("Focus");
  await bed.reopenSeat(SEATS.beetle);
  expect(await view(), "the seat's own pick wins").toBe("View: Focus. Change the view");
});

it("Wrap long lines has a device default that is Auto until chosen and is kept at once", async () => {
  bed = await startBed();
  const page = await openFromHome();
  const group = within(page).getByRole("radiogroup", { name: "Wrap long lines" });
  const radio = (name: string) => within(group).getByRole("radio", { name });
  expect(radio("Auto").getAttribute("aria-checked")).toBe("true");
  fireEvent.click(radio("Off"));
  await until(() => radio("Off").getAttribute("aria-checked") === "true", "Off chosen");
  expect(stored("aterm.terminal-wrap-default.v1"), "stored without a reload").toBe("off");
  fireEvent.keyDown(radio("Off"), { key: "ArrowLeft" });
  await until(() => radio("On").getAttribute("aria-checked") === "true", "arrows move between the stops");
  expect(stored("aterm.terminal-wrap-default.v1")).toBe("on");
});
