import { describe, expect, it } from "vitest";
import { flipMachinePin, hasOtherMachines, isMachinePinned, machineIdents, machineSections, parseMachinePins } from "./machine-pins";
import type { MachineRow } from "./machine-rows";
import type { Host } from "./protocol";

const host = (id: string, daemonId?: string): Host => ({ id, label: id, address: id, kind: "daemon", status: { kind: "online", sessionCount: null }, ...(daemonId ? { daemonId } : {}) });
const row = (label: string, ids: string[], daemonId?: string): MachineRow => ({ host: host(ids[0]!, daemonId), also: [], label, ids, stale: [], beside: [] });
const everyone = (_row?: MachineRow) => true;

describe("parseMachinePins", () => {
  it("reads a list of names, and nothing, junk or a wrong shape as none", () => {
    expect(parseMachinePins('["a","b"]')).toEqual(["a", "b"]);
    expect(parseMachinePins(null)).toEqual([]);
    expect(parseMachinePins("not json")).toEqual([]);
    expect(parseMachinePins('{"a":1}')).toEqual([]);
    expect(parseMachinePins('["a",1,null]')).toEqual(["a"]);
  });
});

describe("machineIdents", () => {
  it("names every route and the daemon, once", () => {
    expect(machineIdents(row("box", ["a", "b"], "d1")).sort()).toEqual(["a", "b", "d1"]);
  });
});

describe("flipMachinePin", () => {
  it("pins under every name, and unpins them all", () => {
    const box = row("box", ["a", "b"], "d1");
    const pinned = flipMachinePin(box, ["other"]);
    expect(pinned).toEqual(["other", "a", "b", "d1"]);
    expect(flipMachinePin(box, pinned)).toEqual(["other"]);
  });

  it("keeps the pin when a route comes or goes, as long as one name matches", () => {
    const before = row("box", ["a"], "d1");
    const after = row("box", ["z"], "d1");
    expect(isMachinePinned(after, flipMachinePin(before, []))).toBe(true);
  });
});

describe("machineSections", () => {
  const mac = row("mac", ["local"]);
  const ser = row("ser", ["s"]);
  const kserv = row("kserv", ["k"]);
  const order = (rows: MachineRow[], attached: string, pinned: string[], answering: (each: MachineRow) => boolean = everyone) => machineSections(rows, attached, pinned, answering).map((each) => `${each.row.label}:${each.expanded ? "open" : "fold"}`);

  it("leaves the attached machine open and folds the others when nothing is pinned", () => {
    expect(order([ser, kserv, mac], "local", [])).toEqual(["mac:open", "kserv:fold", "ser:fold"]);
  });

  it("opens a pinned machine at the top, and folds the attached one when it is not pinned", () => {
    expect(order([mac, ser, kserv], "local", ["s"])).toEqual(["ser:open", "mac:fold", "kserv:fold"]);
  });

  it("puts every pinned machine first, the attached one leading them", () => {
    expect(order([ser, kserv, mac], "local", ["s", "local"])).toEqual(["mac:open", "ser:open", "kserv:fold"]);
  });

  it("drops a machine that does not answer unless it is pinned", () => {
    const silent = (each: MachineRow) => each.label !== "ser";
    expect(order([mac, ser, kserv], "local", [], silent)).toEqual(["mac:open", "kserv:fold"]);
    expect(order([mac, ser, kserv], "local", ["s"], silent)).toEqual(["ser:open", "mac:fold", "kserv:fold"]);
  });

  it("has no other machines when this is the only one", () => {
    expect(hasOtherMachines(machineSections([mac], "local", [], everyone))).toBe(false);
    expect(hasOtherMachines(machineSections([mac, ser], "local", [], everyone))).toBe(true);
  });
});
