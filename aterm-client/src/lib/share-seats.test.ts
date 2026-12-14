import { describe, expect, it } from "vitest";
import { machineRows } from "./machine-rows";
import { otherSeats } from "./machine-seats";
import type { Host, Session } from "./protocol";
import { missingSeats, rankSeats } from "./share-seats";

const seat = (id: string, more: Partial<Session> = {}) => ({ id, identity: id, role: "eng", seat: "claude", state: "idle", ...more }) as Session;
const host = (id: string, status: Host["status"], seats?: Session[]) => ({ id, label: id, address: `wss://${id}/`, kind: "daemon", status, ...(seats ? { seats } : {}) }) as Host;
const online = { kind: "online", sessionCount: 0 } as const;

describe("rankSeats", () => {
  it("puts the newest finished reply first, falls back to last output, and drops a failed launch", () => {
    const here = host("here", online);
    const there = host("there", online);
    const ranked = rankSeats([
      { host: here, label: "this Mac", sessions: [seat("old", { lastReplyAt: 10 }), seat("broken", { state: "failed" })] },
      { host: there, label: "tower", sessions: [seat("quiet", { quietSince: 20 }), seat("new", { lastReplyAt: 30, quietSince: 1 })] },
    ]);
    expect(ranked.map((one) => `${one.session.id}@${one.hostLabel}`)).toEqual(["new@tower", "quiet@tower", "old@this Mac"]);
  });
});

describe("missingSeats", () => {
  const missing = (hosts: Host[]) => {
    const rows = machineRows(hosts, "here", null);
    return missingSeats(rows, otherSeats(rows, "here"), "here");
  };

  it("names a machine still being asked and one that does not answer", () => {
    expect(missing([host("here", online), host("asking", online), host("starting", { kind: "checking" }), host("gone", { kind: "unreachable", reason: "no answer" })])).toEqual([
      { label: "asking", why: "checking" },
      { label: "starting", why: "checking" },
      { label: "gone", why: "unreachable" },
    ]);
  });

  it("says nothing of a machine that listed, empty or not, or of the attached one", () => {
    expect(missing([host("here", online), host("full", online, [seat("a")]), host("empty", online, [])])).toEqual([]);
  });
});
