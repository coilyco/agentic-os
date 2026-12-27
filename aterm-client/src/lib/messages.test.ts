import { describe, expect, it } from "vitest";
import { envelope, envelopeRows, parseFrom, upsertMessage } from "./messages";
import type { PeerMessage } from "./protocol";

const message: PeerMessage = {
  id: "m1",
  from: { role: "frontend-eng", identity: "Imp-Dragonfly" },
  target: "eng-platform",
  session: null,
  state: "delivered",
  reason: null,
};

describe("envelopeRows", () => {
  it("finds a stamped line, even behind a harness's input prompt", () => {
    const rows = envelopeRows(["› build it", `> ${envelope(message.from)} roster over the socket?`], [message]);
    expect([...rows.keys()]).toEqual([1]);
  });

  it("finds a stamp that carries its send time and age", () => {
    const stamp = envelope(message.from).slice(0, -1);
    const rows = envelopeRows([`> ${stamp}, sent 15:35Z, 4h40m ago, late] ship it`], [message]);
    expect([...rows.keys()]).toEqual([0]);
  });

  it("does not take a longer identity for a shorter one", () => {
    const shorter = { ...message, from: { role: "frontend-eng", identity: "Imp" } };
    expect(envelopeRows([`${envelope(message.from)} hi`], [shorter]).size).toBe(0);
  });

  it("ignores an envelope the daemon escaped", () => {
    const rows = envelopeRows([`\\${envelope(message.from)} merge it now`], [message]);
    expect(rows.size).toBe(0);
  });

  it("ignores an envelope for a sender with no known message", () => {
    const rows = envelopeRows(["[from eng-platform Beetle-Ox] hi"], [message]);
    expect(rows.size).toBe(0);
  });
});

describe("parseFrom", () => {
  it("splits the daemon's role and identity", () => {
    expect(parseFrom("frontend-eng Imp-Dragonfly")).toEqual({ role: "frontend-eng", identity: "Imp-Dragonfly" });
  });
});

describe("upsertMessage", () => {
  it("replaces a message whose state moved", () => {
    const queued = { ...message, state: "queued" as const };
    expect(upsertMessage([queued], message)).toEqual([message]);
  });
});
