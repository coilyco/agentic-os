import { describe, expect, it } from "vitest";
import fixture from "./fixtures/roster.json";
import { parseRoster, RosterError } from "./roster";

describe("parseRoster", () => {
  it("reads opens_on when the host sends it and leaves it off when it does not", () => {
    const roles = parseRoster(fixture);
    expect(roles.find((role) => role.slug === "sysadmin-senior")?.opensOn).toBe("terminal");
    expect(roles.find((role) => role.slug === "eng-platform")).not.toHaveProperty("opensOn");
  });

  it("decodes the live aterm.roster.v1 snapshot", () => {
    const roles = parseRoster(fixture);
    const frontend = roles.find((role) => role.slug === "frontend-eng");
    expect(frontend?.identity).toBe("Imp-Dragonfly");
    expect(frontend?.color).toMatch(/^#[0-9a-f]{6}$/);
    expect(frontend?.seats.map((seat) => seat.key)).toContain("claude");
  });

  it("refuses another contract instead of guessing", () => {
    expect(() => parseRoster({ format: "aterm.roster.v2", roles: [] })).toThrow(RosterError);
  });

  it("refuses a colour that is not #rrggbb", () => {
    const bad = { format: "aterm.roster.v1", roles: [{ slug: "x", display_name: "X", favorite_color: "pink", identity: { name: "Y" }, seats: [] }] };
    expect(() => parseRoster(bad)).toThrow(/favorite_color/);
  });

  it("reads the pool of later names, and leaves out anything that is not a name", () => {
    const roles = parseRoster(fixture);
    expect(roles.find((role) => role.slug === "eng-platform")?.alternates).toEqual(["Stag-Ox", "Weevil-Ox", "Cricket-Ox"]);
    expect(roles.find((role) => role.slug === "scientist")?.alternates).toBeUndefined();
    const odd = { format: "aterm.roster.v1", roles: [{ slug: "x", display_name: "X", favorite_color: "#112233", identity: { name: "Y", alternates: ["A", 3, "", null, "B"] }, seats: [] }] };
    expect(parseRoster(odd)[0]?.alternates).toEqual(["A", "B"]);
    const none = { format: "aterm.roster.v1", roles: [{ slug: "x", display_name: "X", favorite_color: "#112233", identity: { name: "Y", alternates: [] }, seats: [] }] };
    expect(parseRoster(none)[0]?.alternates).toBeUndefined();
  });
});
