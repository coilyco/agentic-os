import { describe, expect, it } from "vitest";
import { machineRows } from "./machine-rows";
import { brokeredToAsk, otherSeats, remoteStateText, rolePinned, withoutHidden } from "./machine-seats";
import type { Role } from "./roster";
import type { Host, Session } from "./protocol";

const seat = (id: string, extra: Partial<Session> = {}): Session => ({ id, role: "eng-platform", identity: "Beetle", seat: "claude", state: "idle", pending: 0, drafting: false, paste: true, degraded: [], ...extra });
const route = (id: string, label: string, daemonId: string, extra: Partial<Host> = {}): Host => ({ id, label, address: `wss://${label}`, kind: "daemon", status: { kind: "online", sessionCount: 1 }, daemonId, ...extra });
const broker = (label: string, daemonId: string, extra: Partial<Host> = {}): Host => ({ id: `broker:${daemonId}`, label, address: "through the broker", kind: "daemon", status: { kind: "online", sessionCount: null }, brokered: { daemonId, substrate: "host" }, ...extra });

const mac = route("local", "this Mac", "mac", { seats: [seat("a")] });

describe("otherSeats", () => {
  it("lists every other machine by name and never the attached one", () => {
    const rows = machineRows([mac, route("saved:wss://ser8", "ser8", "ser8", { seats: [seat("b")] }), broker("kserv", "kserv", { seats: [seat("c")] })], "local", null);
    expect(otherSeats(rows, "local").map((group) => [group.label, group.sessions.map((each) => each.id)])).toEqual([["kserv", ["c"]], ["ser8", ["b"]]]);
  });

  it("takes the broker's rows when the direct route is refused", () => {
    const refused: Host = { id: "found:wss://ser8", label: "ser8", address: "wss://ser8", kind: "daemon", found: true, status: { kind: "unreachable", reason: "no", layer: "ownership" } };
    const rows = machineRows([mac, refused, broker("ser8", "ser8", { seats: [seat("b")] })], "local", null);
    expect(otherSeats(rows, "local").map((group) => [group.label, group.host.id, group.sessions.length])).toEqual([["ser8", "broker:ser8", 1]]);
  });

  it("says a machine is still being asked, or could not be listed, and drops an empty one", () => {
    const rows = machineRows([mac, broker("asking", "a"), broker("failed", "f", { seatsFailed: true }), broker("empty", "e", { seats: [] })], "local", null);
    expect(otherSeats(rows, "local").map((group) => [group.label, group.listing])).toEqual([["asking", "asking"], ["failed", "failed"]]);
  });

  it("says a machine is locked when its daemon refused the ask for that", () => {
    const rows = machineRows([mac, broker("ser8", "ser8", { seatsLocked: true })], "local", null);
    expect(otherSeats(rows, "local").map((group) => [group.label, group.listing])).toEqual([["ser8", "locked"]]);
  });
});

describe("brokeredToAsk", () => {
  it("spends a ticket only where no direct route answers", () => {
    const rows = machineRows([mac, route("saved:wss://pod", "pod", "pod"), broker("pod", "pod"), broker("ser8", "ser8"), broker("this Mac", "mac")], "local", null);
    expect(brokeredToAsk(rows, "local").map((host) => host.id)).toEqual(["broker:ser8"]);
  });
});

describe("what a seat on another machine says", () => {
  it("puts a prompt ahead of busy or idle", () => {
    expect(remoteStateText(seat("a", { screen: "prompt", state: "working" }), 0)).toBe("waiting on a prompt");
    expect(remoteStateText(seat("a", { state: "working" }), 0)).toBe("working");
    expect(remoteStateText(seat("a", { quietSince: 1000 }), 301_000)).toBe("idle 5m");
  });

  it("keeps a hidden role's seat that waits on a person, and counts the rest", () => {
    const rows = machineRows([mac, broker("ser8", "ser8", { seats: [seat("quiet"), seat("asks", { screen: "prompt" })] })], "local", null);
    const out = withoutHidden(otherSeats(rows, "local"), ["eng-platform"]);
    expect(out.hidden).toBe(1);
    expect(out.groups[0]!.sessions.map((each) => each.id)).toEqual(["asks"]);
  });
});

describe("otherSeats, daemons on one machine", () => {
  const node = { key: "k3s", contained: false };
  const host = route("saved:wss://kserv", "kserv", "host", { node, seats: [seat("eng-platform-a")] });
  const pod = route("saved:wss://pod", "kai-server-aterm", "pod", { node: { ...node, contained: true }, seats: [seat("eng-platform-a")] });
  const other = route("saved:wss://box", "box", "box", { seats: [seat("b")] });

  it("lists each daemon's seats under the one machine", () => {
    const groups = otherSeats(machineRows([mac, host, pod], "local", null), "local");
    expect(groups.map((group) => [group.label, group.host.id])).toEqual([["kserv", "saved:wss://kserv"], ["kserv", "saved:wss://pod"]]);
    expect(groups[0]!.machine).toBe(groups[1]!.machine);
  });

  it("lists the attached machine's other daemon first, and never the attached one", () => {
    const rows = machineRows([mac, other, host, pod], "saved:wss://kserv", null);
    expect(otherSeats(rows, "saved:wss://kserv").map((group) => group.host.id)).toEqual(["saved:wss://pod", "saved:wss://box", "local"]);
  });

  it("asks a broker for the daemon beside the attached one", () => {
    const rows = machineRows([mac, host, broker("kai-server", "pod", { node: { ...node, contained: true } })], "saved:wss://kserv", null);
    expect(brokeredToAsk(rows, "saved:wss://kserv").map((each) => each.id)).toEqual(["broker:pod"]);
  });
});

describe("rolePinned", () => {
  const roles = [{ slug: "prod-director", pinnedByDefault: true }, { slug: "eng-platform" }] as Role[];

  it("reads the pin the seat's own daemon holds, so a director its host unpinned is not counted", () => {
    expect(rolePinned(seat("d", { role: "prod-director", pinned: false }), roles)).toBe(false);
    expect(rolePinned(seat("e", { role: "eng-platform", pinned: true }), roles)).toBe(true);
  });

  it("falls back to the role's default for a daemon that says nothing", () => {
    expect(rolePinned(seat("d", { role: "prod-director" }), roles)).toBe(true);
    expect(rolePinned(seat("e", { role: "eng-platform" }), roles)).toBe(false);
  });
});
