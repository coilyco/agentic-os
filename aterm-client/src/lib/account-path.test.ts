import { describe, expect, it } from "vitest";
import { accountPath, machineNamed } from "./account-path";
import type { Host } from "./protocol";

const direct: Host = { id: "found:ser8", label: "ser8", address: "ser8:1", kind: "daemon", status: { kind: "online", sessionCount: 2 } };
const machine = (label: string, online = true, id = label): Host => ({ id: `broker:${id}`, label, address: "through the broker", kind: "daemon", brokered: { daemonId: id, substrate: "other" }, status: online ? { kind: "online", sessionCount: null } : { kind: "unreachable", reason: "Offline." } });
const base = { configured: true, brokered: false, locked: true, signedIn: true, listed: true, hosts: [direct, machine("ser8")], attachedHostId: direct.id };

describe("accountPath", () => {
  it("offers to reopen the same machine through the account", () => {
    expect(accountPath(base)).toMatchObject({ kind: "reopen", name: "ser8", machine: { id: "broker:ser8" } });
  });

  it("offers it before the list is in, since the button signs in first", () => {
    expect(accountPath({ ...base, signedIn: false, hosts: [direct] })).toMatchObject({ kind: "reopen", machine: null });
    expect(accountPath({ ...base, listed: false, hosts: [direct] })).toMatchObject({ kind: "reopen", machine: null });
  });

  it("says when the account has no such machine, or has it offline", () => {
    expect(accountPath({ ...base, hosts: [direct, machine("kai-server")] })).toEqual({ kind: "unlisted", name: "ser8" });
    expect(accountPath({ ...base, hosts: [direct, machine("ser8", false)] })).toEqual({ kind: "offline", name: "ser8" });
  });

  it("offers nothing where it cannot help", () => {
    for (const change of [{ configured: false }, { brokered: true }, { locked: false }, { attachedHostId: null }]) expect(accountPath({ ...base, ...change })).toEqual({ kind: "none" });
  });

  it("matches a tailnet address by its first label, and never guesses between two", () => {
    expect(machineNamed([machine("ser8")], "SER8.example.ts.net")?.id).toBe("broker:ser8");
    expect(machineNamed([machine("ser8", true, "a"), machine("ser8", true, "b")], "ser8")).toBeNull();
  });
});
