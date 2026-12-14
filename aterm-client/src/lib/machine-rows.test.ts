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
});
