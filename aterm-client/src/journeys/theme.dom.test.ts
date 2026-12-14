// COI-3554: light, dark or the device's, chosen in Settings and kept on this device.
// Dropped, because jsdom cannot hold them:
// * the ground colours and the terminal's paint, which jsdom does not paint
// * the device flipping its scheme, since the bed's media query is fixed
// * the pick surviving a reload, since the bed remounts without main.ts, which reads it
// * the arrow keys, since the handler reads currentTarget in a microtask that a
//   synthetic event has already cleared
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const theme = () => document.documentElement.dataset.theme;

async function settings() {
  fireEvent.click(await screen.findByRole("tab", { name: /^this Mac/ }));
  fireEvent.click(await until(() => screen.queryByRole("region", { name: "Seats" }) && within(screen.queryByRole("region", { name: "Seats" })!).queryByRole("button", { name: "Settings" }), "the Settings entry"));
  const open = await screen.findByRole("region", { name: "Settings" });
  return { open, group: within(open).getByRole("radiogroup", { name: "Theme" }) };
}
const radio = (group: HTMLElement, name: string) => within(group).getByRole("radio", { name });
const checked = (group: HTMLElement, name: string) => radio(group, name).getAttribute("aria-checked") === "true";

it("Settings picks the theme and keeps it on this device", async () => {
  bed = await startBed();
  await bed.reload();
  const { open, group } = await settings();
  expect(checked(group, "System")).toBe(true);
  expect(open.textContent).toContain("System follows the device");

  fireEvent.click(radio(group, "Dark"));
  await until(() => theme() === "dark", "the dark theme");
  expect(localStorage.getItem("aterm.theme.v1")).toBe("dark");

  fireEvent.click(radio(group, "Light"));
  await until(() => theme() === "light", "the light theme");
  expect(localStorage.getItem("aterm.theme.v1")).toBe("light");
});
