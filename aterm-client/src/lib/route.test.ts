import { describe, expect, it } from "vitest";
import { hashOf, parseHash, routeOf, sameRoute, type Shown } from "./route";

const none: Shown = { selectedSession: null, selectedRole: null, settingsOpen: false, configurationOpen: false, linearOpen: false };

describe("route", () => {
  it("names the screen a person is on, a seat first, and nothing on the overview", () => {
    expect(routeOf(none)).toBeNull();
    expect(routeOf({ ...none, selectedSession: "imp-1" })).toEqual({ kind: "seat", id: "imp-1" });
    expect(routeOf({ ...none, selectedSession: "imp-1", settingsOpen: true })).toEqual({ kind: "seat", id: "imp-1" });
    expect(routeOf({ ...none, settingsOpen: true })).toEqual({ kind: "settings" });
    expect(routeOf({ ...none, selectedRole: "scientist" })).toEqual({ kind: "role", slug: "scientist" });
  });

  it("round trips every route through its hash", () => {
    for (const route of [{ kind: "seat", id: "frontend-eng-careful-imp" }, { kind: "role", slug: "game-dev" }, { kind: "settings" }, { kind: "configuration" }, { kind: "linear" }] as const) {
      expect(parseHash(hashOf(route))).toEqual(route);
    }
  });

  it("reads nothing from a hash that is not a route, or is a malformed one", () => {
    for (const hash of ["", "#", "#/", "#/seat", "#/seat/", "#/seat/a/b", "#/settings/x", "#/nope", "#top", "#/seat/%E0%A4%A", "#/seat/a b", "#/seat/" + "a".repeat(200)]) {
      expect(parseHash(hash), hash).toBeNull();
    }
  });

  it("compares two routes as the same screen", () => {
    expect(sameRoute({ kind: "seat", id: "a" }, { kind: "seat", id: "a" })).toBe(true);
    expect(sameRoute({ kind: "seat", id: "a" }, { kind: "seat", id: "b" })).toBe(false);
    expect(sameRoute(null, null)).toBe(true);
    expect(sameRoute(null, { kind: "linear" })).toBe(false);
  });
});
