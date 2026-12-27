import { describe, expect, it } from "vitest";
import { parseKnownRoles, placementFailure, planPlacement, weightOf } from "./placement";
import type { Host } from "./protocol";

const host = (label: string, extra: Partial<Host> = {}): Host => ({ id: `saved:${label}`, label, address: `wss://${label}:7419/`, kind: "daemon", status: { kind: "online", sessionCount: 0 }, ...extra });
const counts = (by: Record<string, number | null>) => (each: Host) => by[each.label] ?? null;

describe("planPlacement", () => {
  it("orders by weight, then fewest running seats, then name", () => {
    const hosts = [host("cedar"), host("birch"), host("alder", { placement: 5 }), host("dogwood")];
    const plan = planPlacement(hosts, counts({ alder: 9, birch: 2, cedar: 0, dogwood: 0 }), null, true);
    expect(plan.order.map((each) => each.label)).toEqual(["alder", "cedar", "dogwood", "birch"]);
    expect(plan.passed).toEqual([]);
  });

  it("passes every host that cannot take a seat, with the reason", () => {
    const hosts = [
      host("down", { status: { kind: "unreachable", reason: "the tailnet did not answer" } }),
      host("busy", { status: { kind: "checking" } }),
      host("never", { placement: 0 }),
      host("relayed", { brokered: { daemonId: "d1", substrate: "s" } }),
      host("mock", { kind: "mock" }),
      host("up"),
    ];
    const plan = planPlacement(hosts, counts({}), null, true);
    expect(plan.order.map((each) => each.label)).toEqual(["up"]);
    expect(Object.fromEntries(plan.passed.map((each) => [each.host, each.reason]))).toEqual({
      down: "not answering, the tailnet did not answer",
      busy: "still being checked",
      never: "set to take no seat started without a host (placement 0)",
      relayed: "reached through the broker, open it to start a seat there",
      mock: "the scripted mock host runs no seats",
    });
  });

  it("takes the attached brokered host, and passes the attached host while its link is down", () => {
    const relayed = host("relayed", { brokered: { daemonId: "d1", substrate: "s" } });
    expect(planPlacement([relayed], counts({}), relayed.id, true).order).toEqual([relayed]);
    expect(planPlacement([relayed], counts({}), relayed.id, false).passed).toEqual([{ host: "relayed", reason: "not answering, the connection is down" }]);
  });

  it("reads a daemon that predates placement as weight 1", () => {
    expect(weightOf(host("old"))).toBe(1);
    expect(weightOf(host("off", { placement: 0 }))).toBe(0);
  });
});

describe("placementFailure", () => {
  it("names every host and why", () => {
    expect(placementFailure("eng-platform", [{ host: "alder", reason: "not answering, timed out" }, { host: "birch", reason: "would not launch that seat" }])).toBe(
      "No host could start eng-platform. alder: not answering, timed out. birch: would not launch that seat.",
    );
    expect(placementFailure("eng-platform", [])).toMatch(/No host is listed/);
  });
});

describe("parseKnownRoles", () => {
  it("keeps role-shaped entries and survives junk", () => {
    expect(parseKnownRoles('[{"slug":"a","seats":[]},{"slug":1},null]')).toEqual([{ slug: "a", seats: [] }]);
    expect(parseKnownRoles("not json")).toEqual([]);
    expect(parseKnownRoles(null)).toEqual([]);
  });
});
