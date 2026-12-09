// COI-3348 slice A: the host's roles beside Settings. COI-3749 named the entry Roles.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const SEATS_BUTTON = /Seats, starting a seat, hosts and settings/;
const entry = () => screen.getByRole("button", { name: "Roles", exact: true });
const section = () => screen.queryByRole("region", { name: "Roles" });
const home = () => screen.findByRole("region", { name: "Seats", exact: true });

it("with no host connected the section says so and offers the host list", async () => {
  bed = await startBed();
  await bed.reload();
  fireEvent.click(await until(entry, "the Roles entry"));
  const open = await until(section, "the Roles section");
  within(open).getByText("No host is connected.");
  fireEvent.click(within(open).getByRole("button", { name: "Pick a host" }));
  await until(() => !section(), "the section to go");
});

it("opens from home, lists each role with its seat and pool, and Back returns", async () => {
  bed = await startBed();
  await bed.reload();
  fireEvent.click(await screen.findByRole("tab", { name: /this Mac/ }));
  const seats = await home();
  fireEvent.click(within(seats).getByRole("button", { name: "Roles", exact: true }));

  const open = await until(section, "the Roles section");
  expect(open.textContent).toContain("Editing arrives once this host can store configuration.");
  within(open).getByRole("heading", { name: "Roles" });
  // The host sends its roles a moment after it connects.
  const role = (name: string) => within(open).queryAllByRole("listitem").find((item) => item.textContent?.includes(name));
  const platform = (await until(() => role("Platform Engineer"), "the Platform Engineer role")).textContent!;
  expect(platform).toContain("Beetle-Ox");
  expect(platform).toContain("Later seats: Stag-Ox, Weevil-Ox, Cricket-Ox");
  expect(platform).toContain("Runs on: claude // claude-sonnet-5-5 // high effort");
  expect(platform).toContain("Runs on: codex // default");
  expect(role("Frontend Engineer")?.textContent).toContain("Imp-Dragonfly");

  fireEvent.click(within(open).getByRole("button", { name: "Back" }));
  await until(() => !section(), "the section to go");
  await home();
});

it.each(["desktop", "phone"] as const)("opens from a seat's menu, and picking a seat closes it, on a %s", async (device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  if (device === "desktop") {
    const nav = await screen.findByRole("navigation", { name: "Hosts and sessions" });
    fireEvent.click(within(nav).getByRole("button", { name: "Roles", exact: true }));
  } else {
    fireEvent.click(await screen.findByRole("button", { name: SEATS_BUTTON }));
    fireEvent.click(await until(entry, "the Roles entry"));
  }
  await until(section, "the Roles section");
  await bed.switchSeat(SEATS.beetle);
  await until(() => !section(), "the section to go");
  await until(() => document.querySelector(".xterm"), "the seat's terminal");
});

it("the keyboard reaches Back and Enter closes the section", async () => {
  bed = await startBed();
  await bed.reload();
  fireEvent.click(await screen.findByRole("tab", { name: /this Mac/ }));
  fireEvent.click(within(await home()).getByRole("button", { name: "Roles", exact: true }));
  const open = await until(section, "the Roles section");
  const back = within(open).getByRole("button", { name: "Back" });
  back.focus();
  expect(document.activeElement).toBe(back);
  // A real Enter on a focused button clicks it. jsdom does not, so the click stands in.
  fireEvent.click(back);
  await until(() => !section(), "the section to go");
});

it("a phone's seat menu shows Roles and Settings on its first tap, and no Configuration row", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  fireEvent.click(await screen.findByRole("button", { name: SEATS_BUTTON }));
  const menu = await until(() => document.querySelector<HTMLElement>("#sidebar-menu"), "the seat menu");
  within(menu).getByRole("button", { name: "Roles", exact: true });
  within(menu).getByRole("button", { name: "Settings", exact: true });
  within(menu).getByRole("tab", { name: /this Mac/ });
  expect(within(menu).queryByRole("button", { name: "Configuration" }), "the entry is named for what it holds (COI-3749)").toBeNull();
  expect(within(menu).queryByText("Hosts and settings")).toBeNull();
  fireEvent.click(within(menu).getByRole("button", { name: "Roles", exact: true }));
  const roles = await until(section, "the roles list");
  await until(() => within(roles).queryAllByRole("listitem").find((item) => item.textContent?.includes("Platform Engineer")), "the roles list");
});
