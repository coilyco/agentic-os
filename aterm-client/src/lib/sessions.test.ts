import { describe, expect, it } from "vitest";
import type { Host, Session } from "./protocol";
import type { Role } from "./roster";
import { hostRunning, nameSeats, orderSessions, roleFor, seatsText, sessionCode, sessionLabel, splitSessions } from "./sessions";

function live(id: string, role: string, identity: string, seat = "claude"): Session {
  return { id, role, identity, seat, state: "idle", pending: 0, drafting: false, paste: true, degraded: [] };
}

function role(slug: string, displayName = slug): Role {
  return { slug, displayName, purpose: "", color: "#112233", identity: "", launchable: true, seats: [] };
}

describe("sessionCode", () => {
  it("reads the daemon's suffix, and nothing from an unsuffixed name", () => {
    expect(sessionCode(live("eng-platform-beetle-ox-gd85", "eng-platform", "Beetle-Ox"))).toBe("gd85");
    expect(sessionCode(live("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox"))).toBe("");
  });
});

describe("nameSeats", () => {
  const names = (seats: Session[]) => nameSeats(seats).map((each) => each.identity);

  it("numbers two live seats of one name, so neither answers to it alone", () => {
    const pair = [live("frontend-eng-imp", "frontend-eng", "Imp"), live("frontend-eng-imp-2", "frontend-eng", "Imp")];
    expect(names(pair)).toEqual(["Imp 1", "Imp 2"]);
    expect(nameSeats(pair).map(sessionCode)).toEqual(["", "2"]);
  });

  it("keeps a numbered seat's name after its twin closes, and leaves a lone first seat bare", () => {
    expect(names([live("frontend-eng-imp-2", "frontend-eng", "Imp")])).toEqual(["Imp 2"]);
    expect(names([live("frontend-eng-imp", "frontend-eng", "Imp")])).toEqual(["Imp"]);
  });

  it("finds the slot of a two-word name, and leaves distinct names alone", () => {
    const seats = [live("sysadmin-senior-calm-turtle", "sysadmin-senior", "Calm Turtle"), live("sysadmin-senior-calm-turtle-2", "sysadmin-senior", "Calm Turtle"), live("sysadmin-senior-warm-turtle", "sysadmin-senior", "Warm Turtle")];
    expect(names(seats)).toEqual(["Calm Turtle 1", "Calm Turtle 2", "Warm Turtle"]);
  });
});

describe("orderSessions", () => {
  it("keeps every instance, grouped in roster order", () => {
    const sessions = [
      live("scientist-frog-ox-va67", "scientist", "Frog-Ox"),
      live("eng-platform-beetle-ox-gd85", "eng-platform", "Beetle-Ox", "codex"),
      live("mystery-x-aa11", "mystery", "X"),
      live("eng-platform-beetle-ox-eb64", "eng-platform", "Beetle-Ox"),
    ];
    const ordered = orderSessions(sessions, [role("eng-platform"), role("scientist")]).map((each) => each.id);
    expect(ordered).toEqual(["eng-platform-beetle-ox-eb64", "eng-platform-beetle-ox-gd85", "scientist-frog-ox-va67", "mystery-x-aa11"]);
  });
});

describe("roleFor", () => {
  it("draws a role the roster does not list instead of dropping its session", () => {
    expect(roleFor(live("mystery-x", "mystery", "X"), [])).toMatchObject({ slug: "mystery", displayName: "mystery", identity: "X" });
  });
});

describe("sessionLabel", () => {
  it("names role, harness, code, state, and a degraded start", () => {
    const session = { ...live("eng-platform-beetle-ox-gd85", "eng-platform", "Beetle-Ox", "codex"), degraded: ["telemetry"] };
    expect(sessionLabel(session, role("eng-platform", "Platform Engineer"), "working")).toBe(
      "Beetle-Ox, Platform Engineer on codex, session gd85, working, started without telemetry",
    );
  });

  it("says how many harness warnings are open, so the badge is heard too", () => {
    const one = { ...live("eng-platform-beetle-ox-eb64", "eng-platform", "Beetle-Ox", "claude"), notices: [{ text: "1 MCP server needs authentication · run /mcp", since: 0 }] };
    expect(sessionLabel(one, role("eng-platform", "Platform Engineer"), "idle")).toBe("Beetle-Ox, Platform Engineer on claude, session eb64, idle, 1 warning from claude");
    const two = { ...one, notices: [...one.notices, { text: "3 instruction files add up to 157.7k chars", since: 0 }] };
    expect(sessionLabel(two, role("eng-platform", "Platform Engineer"), "idle")).toMatch(/2 warnings from claude$/);
  });
});

describe("hostRunning", () => {
  const online = (id: string, sessionCount: number): Host => ({ id, label: id, address: id, kind: "daemon", status: { kind: "online", sessionCount } });
  const five = ["a", "b", "c", "d", "e"].map((id) => live(id, "scientist", "Frog-Ox"));

  it("follows a roster push that adds one session, so the tab and the Running heading agree", () => {
    const host = online("local", 5);
    expect(hostRunning(host, "local", five)).toBe(5);
    const pushed = [...five, live("f", "scientist", "Frog-Ox")];
    expect(hostRunning(host, "local", pushed)).toBe(6);
    expect(hostRunning(host, "local", pushed)).toBe(orderSessions(pushed, []).length);
  });

  it("drops with a close, and shows zero rather than the stale probe", () => {
    expect(hostRunning(online("local", 5), "local", [])).toBe(0);
  });

  it("does not count a failed launch as running, so the tab agrees with the Running heading and the lede", () => {
    const withFailure = [...five, { ...live("f", "scientist", "Frog-Ox"), state: "failed" as const }];
    const running = splitSessions(withFailure).running.length;
    expect(hostRunning(online("local", 5), "local", withFailure)).toBe(5);
    expect(running).toBe(5);
  });

  it("keeps the probe for a host it is not attached to, and says nothing for one that is not online", () => {
    expect(hostRunning(online("saved:x", 3), "local", five)).toBe(3);
    expect(hostRunning({ ...online("local", 5), status: { kind: "checking" } }, "local", five)).toBeNull();
  });
});

describe("splitSessions", () => {
  it("sets a failed launch beside the running seats, keeping its place in the list", () => {
    const failed = { ...live("b", "scientist", "Frog-Ox"), state: "failed" as const };
    const split = splitSessions([live("a", "scientist", "Frog-Ox"), failed, { ...live("c", "scientist", "Frog-Ox"), state: "working" as const }]);
    expect(split.running.map((each) => each.id)).toEqual(["a", "c"]);
    expect(split.failed).toEqual([failed]);
  });

  it("is all running with no failure, and all failed when nothing started", () => {
    expect(splitSessions([live("a", "scientist", "Frog-Ox")]).failed).toEqual([]);
    expect(splitSessions([{ ...live("a", "scientist", "Frog-Ox"), state: "failed" as const }]).running).toEqual([]);
  });
});

describe("seatsText (COI-4110)", () => {
  it("reads live seats against the limit, and the count alone with none", () => {
    expect(seatsText(2, 2)).toBe("2 of 2");
    expect(seatsText(1, 8)).toBe("1 of 8");
    expect(seatsText(3, undefined)).toBe("3");
  });
});
