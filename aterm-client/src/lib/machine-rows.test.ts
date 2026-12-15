import { describe, expect, it } from "vitest";
import { machineRows, routeOf } from "./machine-rows";
import type { Host } from "./protocol";

const online = (sessionCount: number | null = 1): Host["status"] => ({ kind: "online", sessionCount });
const route = (id: string, label: string, daemonId?: string, extra: Partial<Host> = {}): Host => ({ id, label, address: `wss://${label}`, kind: "daemon", status: online(), ...(daemonId ? { daemonId } : {}), ...extra });
const broker = (label: string, daemonId: string): Host => ({ id: `broker:${daemonId}`, label, address: "through the broker", kind: "daemon", status: online(null), brokered: { daemonId, substrate: "host" } });

// The list Kai saw: saved, found, brokered and an alias, for four daemons.
const HOSTS = [
  route("local", "this Mac", "mac"),
  route("saved:wss://pod", "pod", "pod"),
  route("found:wss://server", "server", "server", { found: true }),
  route("found:wss://box", "box", "box", { found: true }),
  broker("server", "server"),
  broker("laptop.local", "mac"),
  broker("box", "box"),
  route("saved:wss://srv", "srv", "server"),
];
const labels = (rows: ReturnType<typeof machineRows>) => rows.map((row) => row.label);

describe("machineRows", () => {
  it("shows one row per daemon across saved, found, brokered and alias routes", () => {
    expect(labels(machineRows(HOSTS, null, null))).toEqual(["this Mac", "pod", "server", "box"]);
  });

  it("opens a direct route over the broker's, which has no seat count", () => {
    const rows = machineRows(HOSTS, null, null);
    expect(rows.map((row) => row.host.id)).toEqual(["local", "saved:wss://pod", "saved:wss://srv", "found:wss://box"]);
    expect(rows[2]!.also.map(routeOf)).toEqual(["found on tailnet", "through the broker"]);
  });

  it("keeps the attached route as the row, under this machine's own name", () => {
    const rows = machineRows(HOSTS, "broker:mac", null);
    expect(rows[0]).toMatchObject({ label: "this Mac", ids: ["local", "broker:mac"] });
    expect(rows[0]!.host.id).toBe("broker:mac");
  });

  it("takes the broker's route when no direct one answers", () => {
    const down = route("saved:wss://srv", "srv", "server", { status: { kind: "unreachable", reason: "no answer" } });
    expect(machineRows([down, broker("server", "server")], null, null)[0]!.host.id).toBe("broker:server");
  });

  it("never joins routes on a name or an address", () => {
    const rows = machineRows([route("local", "this Mac"), route("saved:wss://server", "server"), route("found:wss://server", "server", undefined, { found: true })], null, null);
    expect(rows).toHaveLength(3);
  });

  const dead = (label: string, id = `found:wss://${label}.example.ts.net/`): Host => ({ id, label, address: `wss://${label}.example.ts.net/`, kind: "daemon", found: true, status: { kind: "unreachable", reason: "refused", layer: "ownership" } });

  it("folds a dead route that gave no id into the one machine of its name", () => {
    const rows = machineRows([route("local", "this Mac", "mac"), broker("laptop.local", "mac"), dead("laptop"), broker("ser8", "ser8"), dead("ser8")], "local", null);
    expect(labels(rows)).toEqual(["this Mac", "ser8"]);
    expect(rows.map((row) => row.stale.map((each) => each.label))).toEqual([["laptop"], ["ser8"]]);
    expect(rows[1]!.ids).toContain("found:wss://ser8.example.ts.net/");
  });

  it("keeps the healthy route as the row while the dead one is being looked at", () => {
    const rows = machineRows([broker("ser8", "ser8"), dead("ser8")], null, "found:wss://ser8.example.ts.net/");
    expect(rows[0]!.host.id).toBe("broker:ser8");
    expect(rows[0]!.also).toEqual([]);
  });

  it("takes no name from an IP address", () => {
    const local = route("local", "this Mac", "mac", { address: "ws://127.0.0.1:7419/" });
    const down: Host = { id: "saved:ws://127.0.0.1:9/", label: "other", address: "ws://127.0.0.1:9/", kind: "daemon", status: { kind: "unreachable", reason: "no" } };
    expect(machineRows([local, down], null, null)).toHaveLength(2);
  });

  it("leaves a dead route alone when two machines share its name, or none does", () => {
    const rows = machineRows([broker("ser8", "one"), broker("ser8", "two"), dead("ser8"), dead("lonely")], null, null);
    expect(labels(rows)).toEqual(["ser8", "ser8", "ser8", "lonely"]);
    expect(rows.every((row) => row.stale.length === 0)).toBe(true);
  });
});

describe("machineRows, daemons on one machine", () => {
  const host = (extra: Partial<Host> = {}): Host => route("saved:wss://kserv", "kserv", "host", { node: { key: "k3s", contained: false }, ...extra });
  const pod = (extra: Partial<Host> = {}): Host => route("saved:wss://kai-server-aterm", "kai-server-aterm", "pod", { node: { key: "k3s", contained: true }, ...extra });

  it("shows one row under the name of the daemon outside a container", () => {
    const rows = machineRows([pod(), host(), broker("box", "box")], null, null);
    expect(labels(rows)).toEqual(["kserv", "box"]);
    expect(rows[0]).toMatchObject({ host: { id: "saved:wss://kserv" }, ids: ["saved:wss://kai-server-aterm", "saved:wss://kserv"] });
    expect(rows[0]!.beside.map((daemon) => daemon.host.id)).toEqual(["saved:wss://kai-server-aterm"]);
  });

  it("opens the attached daemon and keeps the machine's name", () => {
    const rows = machineRows([host(), pod()], "saved:wss://kai-server-aterm", null);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ label: "kserv", host: { id: "saved:wss://kai-server-aterm" } });
    expect(rows[0]!.beside.map((daemon) => daemon.host.id)).toEqual(["saved:wss://kserv"]);
  });

  it("takes the machine from whichever route to a daemon said it", () => {
    const rows = machineRows([host(), broker("kai-server", "pod"), route("found:wss://kai-server-aterm", "kai-server-aterm", "pod", { found: true, node: { key: "k3s", contained: true } })], null, null);
    expect(rows).toHaveLength(1);
    expect(rows[0]!.beside[0]!.also.map(routeOf)).toEqual(["through the broker"]);
  });

  it("keeps daemons apart on different machines, and ones that name none", () => {
    expect(machineRows([host(), pod({ node: { key: "other", contained: true } })], null, null)).toHaveLength(2);
    expect(machineRows([route("saved:a", "a", "a"), route("saved:b", "b", "b")], null, null)).toHaveLength(2);
  });
});
