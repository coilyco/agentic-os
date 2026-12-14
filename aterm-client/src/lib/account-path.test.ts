import { describe, expect, it } from "vitest";
import { accountPath, machineFor, machineNamed } from "./account-path";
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
    expect(accountPath({ ...base, hosts: [direct, machine("kai-server")] })).toEqual({ kind: "unlisted", name: "ser8", daemonId: null });
    expect(accountPath({ ...base, hosts: [direct, machine("ser8", false)] })).toEqual({ kind: "offline", name: "ser8", daemonId: null });
  });

  it("offers nothing where it cannot help", () => {
    for (const change of [{ configured: false }, { brokered: true }, { locked: false }, { attachedHostId: null }]) expect(accountPath({ ...base, ...change })).toEqual({ kind: "none" });
  });

  it("matches a tailnet address by its first label, and never guesses between two", () => {
    expect(machineNamed([machine("ser8")], "SER8.example.ts.net")?.id).toBe("broker:ser8");
    expect(machineNamed([machine("ser8", true, "a"), machine("ser8", true, "b")], "ser8")).toBeNull();
  });

  // A pod's tailnet name is kai-server-aterm, and it enrolled as kai-server (COI-4827).
  const pod: Host = { ...direct, id: "saved:pod", label: "kai-server-aterm", daemonId: "dmn_pod" };
  const enrolled = machine("kai-server", true, "dmn_pod");

  it("matches the account's machine by the daemon id, whatever either is called", () => {
    expect(accountPath({ ...base, hosts: [pod, enrolled], attachedHostId: pod.id })).toMatchObject({ kind: "reopen", name: "kai-server-aterm", daemonId: "dmn_pod", machine: { id: "broker:dmn_pod" } });
    expect(machineFor([enrolled, machine("kai-server-aterm", true, "dmn_other")], "kai-server-aterm", "dmn_pod")?.id).toBe("broker:dmn_pod");
  });

  it("never lets a name stand in for a daemon id it knows", () => {
    const lookalike = machine("kai-server-aterm", true, "dmn_other");
    expect(accountPath({ ...base, hosts: [pod, lookalike], attachedHostId: pod.id })).toEqual({ kind: "unlisted", name: "kai-server-aterm", daemonId: "dmn_pod" });
    expect(accountPath({ ...base, hosts: [pod, machine("kai-server", false, "dmn_pod")], attachedHostId: pod.id })).toMatchObject({ kind: "offline", daemonId: "dmn_pod" });
  });

  it("falls back to the name for a daemon that reported no id", () => {
    expect(machineFor([machine("ser8")], "ser8", null)?.id).toBe("broker:ser8");
  });
});
