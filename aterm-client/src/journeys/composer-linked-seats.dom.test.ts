// `@` offers every matching live seat, this host's and the linked hosts' (COI-4787).
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, screen, startBed, typeInto, until, within, SEATS, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const turtle = (identity: string, host: string) => ({ name: `sysadmin-senior-${identity.toLowerCase()}-turtle`, host, role: "sysadmin-senior", identity: `${identity} Turtle`, seat: "claude" });
const LINKED = [turtle("Warm", "home-server"), turtle("Spry", "build-box")];
const offered = () => within(screen.getByRole("listbox", { name: "Live sessions" })).getAllByRole("option");

it("lists this host's matches first, then each linked host's with its host named", async () => {
  bed = await startBed({ linked: LINKED });
  await bed.openSeat(SEATS.imp);
  typeInto(composer(), "ask @sys");
  await until(() => screen.queryByRole("listbox") && offered().length === 3, "all three seats");

  const rows = offered().map((row) => row.textContent!.replace(/\s+/g, " ").trim());
  expect(rows[0]).toContain(SEATS.turtle.id);
  expect(rows[0]).not.toContain("on ");
  expect(rows[1]).toContain("on build-box sysadmin-senior-spry-turtle@build-box");
  expect(rows[2]).toContain("on home-server sysadmin-senior-warm-turtle@home-server");

  fireEvent.keyDown(composer(), { key: "ArrowDown" });
  fireEvent.keyDown(composer(), { key: "Enter" });
  await until(() => composer().value === "ask sysadmin-senior-spry-turtle@build-box ", "the name a send can reach");
});

it("offers a linked seat when no seat on this host matches", async () => {
  bed = await startBed({ linked: LINKED });
  await bed.openSeat(SEATS.imp);
  typeInto(composer(), "@spry");
  await until(() => screen.queryByRole("listbox", { name: "Live sessions" }), "the list");
  expect(offered()).toHaveLength(1);
});
