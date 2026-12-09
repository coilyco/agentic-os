// COI-2497: another seat launching must leave the open seat's terminal as it was.
import { afterEach, expect, it } from "vitest";
import { pause, screenText, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const starting = (name: string) =>
  ({ name, role: "eng-platform", identity: "", seat: "", ready: false, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "blank" }) as never;
const asks = () => bed.mock.attachCalls.filter((call) => call.session === SEATS.imp.id).length;

it("keeps an open seat's screen, its element and its selection through five launches in a row", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  await until(() => screenText().trim().length > 0, "the open seat's screen");
  const terminal = document.querySelector(".xterm")!;
  const before = screenText();
  const attached = asks();

  for (const index of [1, 2, 3, 4, 5]) {
    bed.mock.addSession(starting(`eng-platform-launch-${index}`));
    await pause(30);
    expect(document.querySelector(".xterm"), `after launch ${index} the terminal is the same element`).toBe(terminal);
    expect(terminal.isConnected, `after launch ${index} it is still on the page`).toBe(true);
    expect(screenText(), `after launch ${index} its rows are the same`).toBe(before);
  }

  expect(asks(), "no launch made the client ask for the open seat's screen again").toBe(attached);
  expect(document.querySelector("#composer-input")?.getAttribute("placeholder") ?? "", "the composer still belongs to the open seat").toContain(SEATS.imp.name);
});

it("keeps it when a launched seat arrives ready and the roster reorders as another seat changes state", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  await until(() => screenText().trim().length > 0, "the open seat's screen");
  const terminal = document.querySelector(".xterm")!;
  const before = screenText();
  const attached = asks();

  bed.mock.addSession({ ...(starting("eng-platform-ready") as object), ready: true, scene: "claude-idle" } as never);
  bed.mock.patchSession(SEATS.beetle.id, { pending: 2 });
  bed.mock.patchSession(SEATS.turtle.id, { pending: 1 });
  await pause(50);

  expect(document.querySelector(".xterm")).toBe(terminal);
  expect(screenText()).toBe(before);
  expect(asks()).toBe(attached);
});
