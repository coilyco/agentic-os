// `#` offers Discord channels, and the seat is told which each name is (COI-4508).
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, screen, sentTo, startBed, typeInto, until, within, SEATS, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const channel = (id: string, name: string, server: string) => ({ id, name, server, url: `https://discord.com/channels/${server}/${id}` });
const CHANNELS = [channel("2", "eco-trade", "a"), channel("1", "eco-news", "a"), channel("3", "general", "a")];

it("lists the channels a prefix starts, inserts the pick, and sends its id and link", async () => {
  bed = await startBed({ channels: CHANNELS });
  await bed.openSeat(SEATS.imp);
  typeInto(composer(), "post in #e");
  const list = await until(() => screen.queryByRole("listbox", { name: "Discord channels" }), "the channel list");
  expect(within(list).getAllByRole("option").map((row) => row.querySelector(".who")!.textContent)).toEqual(["#eco-news", "#eco-trade"]);

  fireEvent.keyDown(composer(), { key: "ArrowDown" });
  fireEvent.keyDown(composer(), { key: "Enter" });
  await until(() => composer().value === "post in #eco-trade ", "the name in the field");
  expect(sentTo(bed), "the picking Enter sent the draft").toBe("");

  fireEvent.keyDown(composer(), { key: "Enter" });
  await until(() => sentTo(bed).includes("[#eco-trade is Discord channel 2 on a: https://discord.com/channels/a/2]"), "the id and link");
});

it("opens nothing on a host with no Discord source", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  typeInto(composer(), "#e");
  await new Promise((done) => setTimeout(done, 200));
  expect(screen.queryByRole("listbox")).toBeNull();
});
