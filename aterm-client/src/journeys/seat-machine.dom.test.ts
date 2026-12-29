// A seat row names the machine it runs on once there is more than one, so a pinned
// seat and its live row read the same wherever it shows (COI-6386).
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const seat = (name: string, identity: string) => ({ name, role: "eng-platform", identity, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle" });
const overview = () => screen.queryByRole("region", { name: "Seats" });
const labels = (root: Element) => [...root.querySelectorAll("[data-seat-machine]")].map((each) => each.textContent);

async function twoMachines(device: "phone" | "desktop"): Promise<void> {
  bed = await startBed({ device, daemonId: "daemon-mac" });
  const server = await bed.another({ daemonId: "daemon-server", sessions: [seat("eng-platform-solo-ox", "Solo-Ox")] });
  localStorage.setItem("aterm.hosts.v1", JSON.stringify([{ label: "server", address: server.address }]));
  await bed.load();
  fireEvent.click(await bed.host());
  await until(overview, "the overview");
}

it.each(["phone", "desktop"] as const)("names the machine on this machine's rows and on the other's, on a %s", async (device) => {
  await twoMachines(device);
  await until(() => labels(overview()!).length > 0, "a machine label on the page");
  const page = labels(overview()!);
  expect(page.length).toBeGreaterThan(0);
  expect(new Set(page)).toEqual(new Set(["this Mac"]));
  fireEvent.click(await until(() => screen.queryByRole("button", { name: /^server\b/ }), "the server's fold"));
  await until(() => within(overview()!).queryAllByRole("tab", { name: /Solo-Ox/ })[0], "the server's seat");
  expect(labels(overview()!)).toContain("server");
});
