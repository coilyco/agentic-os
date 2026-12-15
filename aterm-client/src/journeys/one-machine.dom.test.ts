// COI-5053: two daemons whose welcomes name one machine are one host row and one seat
// heading, each daemon's seats still its own.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const seat = (name: string, identity: string) => ({ name, role: "eng-platform", identity, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle" });
// A dev build lists its Mock host too, which is no daemon.
const rows = () => within(screen.getByRole("tablist", { name: "Hosts" })).getAllByRole("tab").map((tab) => tab.querySelector(".name")?.textContent).filter((name) => name !== "Mock host");
const remote = () => [...document.querySelectorAll('[id^="tab-remote-"]')].map((tab) => tab.querySelector(".name")?.textContent);

async function twoDaemons(node: string): Promise<void> {
  bed = await startBed({ daemonId: "host", node: "one", sessions: [seat("eng-platform-solo-ox", "Solo-Ox")] });
  const pod = await bed.another({ daemonId: "pod", node, contained: true, sessions: [seat("eng-platform-late-ox", "Late-Ox")] });
  localStorage.setItem("aterm.hosts.v1", JSON.stringify([{ label: "server-pod", address: pod.address }]));
  await bed.load();
  fireEvent.click(await bed.host());
  await until(() => document.querySelector('[id^="tab-session-"]'), "this Mac's seats");
  await until(() => remote().includes("Late-Ox"), "the pod's seats");
  await bed.unfold();
}

it("shows one host row and one heading for two daemons on one machine", async () => {
  await twoDaemons("one");
  expect(rows()).toEqual(["this Mac"]);
  await until(() => /2 running/.test(screen.getByRole("tab", { name: /^this Mac/ }).textContent ?? ""), "both daemons' seats on the row");
  expect(screen.queryByRole("heading", { name: /^server-pod/ }), "the pod's seats take no heading of their own").toBeNull();
  expect(screen.getByRole("heading", { name: /^this Mac/ }).textContent).toContain("2");
});

it("keeps a row and a heading each when the machines differ", async () => {
  await twoDaemons("another");
  expect(rows()).toEqual(["this Mac", "server-pod"]);
  // The overview heads each machine too (COI-5139), so this is the sidebar's heading.
  expect(within(document.querySelector<HTMLElement>('nav[aria-label="Hosts and sessions"]')!).getByRole("heading", { name: /^server-pod/ })).toBeTruthy();
});
