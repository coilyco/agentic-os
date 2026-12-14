// COI-4112: every row in the host list shows its own host's count, whichever host is
// selected, and a seat that starts on a host nobody is looking at bumps its row.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, pause, screen, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.useRealTimers();
});

const seat = (name: string, identity: string) => ({ name, role: "eng-platform", identity, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle" });
const row = (label: string) => screen.queryByRole("tab", { name: new RegExp(`^${label}`) });
const running = (label: string) => Number(/(\d+) running/.exec(row(label)?.textContent ?? "")?.[1] ?? NaN);
const reads = (label: string, count: number) => until(() => running(label) === count, `${label} to read ${count} running`);

/** Past the client's count refresh, a second at a time so the replies arrive. */
async function refresh(): Promise<void> {
  for (let spent = 0; spent < 16; spent++) {
    await vi.advanceTimersByTimeAsync(1000);
    await pause(15);
  }
}

it("keeps each host's own count on its row, whichever host is selected", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] });
  bed = await startBed();
  const server = await bed.another({ sessions: [seat("eng-platform-solo-ox", "Solo-Ox")] });
  localStorage.setItem("aterm.hosts.v1", JSON.stringify([{ label: "server", address: server.address }]));
  await bed.load();
  fireEvent.click(await bed.host());
  // The hosts are in Start a seat, which shuts once a host is open.
  await until(() => document.querySelector('[id^="tab-session-"]'), "this Mac's seats");
  await bed.unfold();
  await reads("server", 1);
  // The probe's count shows first, then the attached host's own list replaces it.
  await pause(500);
  await until(() => running("this Mac") > 1, "the Mac's count");
  const mac = running("this Mac");

  fireEvent.click(row("server")!);
  await reads("server", 1);
  expect(running("this Mac"), "the host not selected keeps its own count").toBe(mac);

  // A seat starts on the Mac while the server is selected.
  bed.mock.addSession(seat("eng-platform-late-ox", "Late-Ox"));
  await refresh();
  await reads("this Mac", mac + 1);

  fireEvent.click(row("this Mac")!);
  server.mock.addSession(seat("eng-platform-late-goose", "Late-Goose"));
  await refresh();
  await reads("server", 2);
  expect(running("this Mac")).toBe(mac + 1);
});
