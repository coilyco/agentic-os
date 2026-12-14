// COI-4933: the seat list leads, lists every host's seats, and a machine is one row.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const there = { name: "eng-platform-solo-ox", role: "eng-platform", identity: "Solo-Ox", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle", activity: "reading the roster", activity_age_seconds: 30 };

async function twoHosts(device: "desktop" | "phone") {
  bed = await startBed({ device, daemonId: "daemon-mac" });
  const server = await bed.another({ daemonId: "daemon-server", sessions: [there] });
  localStorage.setItem("aterm.hosts.v1", JSON.stringify([{ label: "server", address: server.address }]));
  await bed.load();
  return server;
}

const remote = () => screen.queryByRole("tab", { name: /^Solo-Ox.*on server/ });

it.each(["desktop", "phone"] as const)("lists another host's seat with what it is doing, and opens it there, on a %s", async (device) => {
  const server = await twoHosts(device);
  await bed.openSeat(SEATS.imp);
  await bed.openList();
  const row = await until(remote, "the other host's seat");
  expect(row.textContent).toContain("reading the roster");
  expect(row.getAttribute("aria-label")).toContain("idle");
  const heading = screen.getByRole("heading", { name: /^Running/ });
  expect(Number(/(\d+)/.exec(heading.textContent ?? "")?.[1]), "the count covers both hosts").toBeGreaterThan(1);
  // The list comes before the fold in reading order, so it is what a person meets first.
  expect(row.compareDocumentPosition(screen.getByRole("button", { name: "Start a seat" })) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

  fireEvent.click(row);
  await until(() => document.querySelector(".xterm"), "its terminal");
  await until(() => server.mock.boxOf(there.name), "the other daemon to be asked for that seat");
});

it("shows a refused route as a note and a Fix on the machine's one row", async () => {
  bed = await startBed({ daemonId: "daemon-mac" });
  const server = await bed.another({ daemonId: "daemon-server" });
  // A second address for the same name that nothing answers.
  const gone = await bed.another();
  await gone.mock.stop();
  localStorage.setItem("aterm.hosts.v1", JSON.stringify([{ label: "server", address: server.address }, { label: "server.old", address: gone.address }]));
  await bed.load();
  await bed.host();
  const rows = () => screen.queryAllByRole("tab").filter((tab) => tab.id.startsWith("tab-host-") && tab.querySelector(".name")!.textContent!.startsWith("server"));
  await until(() => rows().length === 1 && rows()[0]!.textContent!.includes("direct route not answering"), "one row carrying the dead route", 15_000);
  fireEvent.click(screen.getByRole("button", { name: "Fix the direct route to server" }));
  await screen.findByRole("heading", { name: /server\.old is not answering/ });
});
