// COI-4717: the seat sidebar shrinks to icons, and this device keeps the choice.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const nav = () => document.querySelector<HTMLElement>('nav[aria-label="Hosts and sessions"]')!;
const inNav = () => within(nav());

it("shrinks to seat icons and comes back, keeping focus on the button", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  const shrink = inNav().getByRole("button", { name: "Shrink the sidebar to icons" });
  shrink.focus();
  fireEvent.click(shrink);
  await until(() => nav().dataset.mode === "icons", "the icons");
  expect(document.activeElement).toBe(inNav().getByRole("button", { name: "Show the full sidebar" }));
  expect(localStorage.getItem("aterm.sidebar-icons")).toBe("1");
  expect(inNav().queryByRole("tablist", { name: "Hosts" })).toBeNull();
  expect(inNav().getByRole("tab", { name: new RegExp(SEATS.imp.name) }), "a seat keeps its name").toBeTruthy();
  fireEvent.click(inNav().getByRole("button", { name: "Show the full sidebar" }));
  await until(() => nav().dataset.mode === "wide", "the full sidebar");
  expect(localStorage.getItem("aterm.sidebar-icons")).toBeNull();
});

it("starts shrunk when this device chose it, and keeps Settings and starting a seat", async () => {
  bed = await startBed();
  localStorage.setItem("aterm.sidebar-icons", "1");
  await bed.openSeat(SEATS.imp);
  expect(nav().dataset.mode).toBe("icons");
  fireEvent.click(inNav().getByRole("button", { name: "Start a seat" }));
  await until(() => document.activeElement?.closest("#start-roles"), "focus on a role to start");
  fireEvent.click(inNav().getByRole("button", { name: "Shrink the sidebar to icons" }));
  fireEvent.click(inNav().getByRole("button", { name: "Settings" }));
  await screen.findByRole("region", { name: "Settings" });
});

it("leaves a phone's menu as it was", async () => {
  bed = await startBed({ device: "phone" });
  localStorage.setItem("aterm.sidebar-icons", "1");
  await bed.openSeat(SEATS.imp);
  expect(nav().dataset.mode).toBe("narrow");
  expect(inNav().queryByRole("button", { name: /sidebar to icons|full sidebar/ })).toBeNull();
});
