// A locked direct connection's way in: the same machine, opened through the account,
// where the account's passkey unlocks it (references/treehouse-broker.md, COI-4762).
import type { Host } from "./protocol";

export type AccountPath =
  | { kind: "none" }
  /** One button. The machine is null until the account's list is in. */
  | { kind: "reopen"; name: string; daemonId: string | null; machine: Host | null }
  | { kind: "offline"; name: string; daemonId: string | null }
  | { kind: "unlisted"; name: string; daemonId: string | null };

interface Standing {
  configured: boolean;
  brokered: boolean;
  locked: boolean;
  signedIn: boolean;
  listed: boolean;
  hosts: readonly Host[];
  attachedHostId: string | null;
}

// A tailnet address's first label is the name a daemon enrolls with.
const short = (label: string): string => label.trim().toLowerCase().split(".")[0] ?? "";

/** The account's machine of that name. Two of them is no answer. */
export function machineNamed(hosts: readonly Host[], name: string): Host | null {
  const found = hosts.filter((host) => host.brokered && short(host.label) === short(name));
  return found.length === 1 ? found[0]! : null;
}

/**
 * The account's row for a direct connection. The daemon id from its welcome is the identity,
 * since a pod can enroll under a name its tailnet address never carries (COI-4827). Only a
 * connection that reported no id is matched by name, and a known id is never second-guessed by one.
 */
export function machineFor(hosts: readonly Host[], name: string, daemonId: string | null): Host | null {
  if (daemonId) return hosts.find((host) => host.brokered?.daemonId === daemonId) ?? null;
  return machineNamed(hosts, name);
}

export function accountPath(standing: Standing): AccountPath {
  if (!standing.configured || standing.brokered || !standing.locked) return { kind: "none" };
  const attached = standing.hosts.find((host) => host.id === standing.attachedHostId);
  if (!attached?.label) return { kind: "none" };
  const name = attached.label;
  const daemonId = attached.daemonId ?? null;
  if (!standing.signedIn || !standing.listed) return { kind: "reopen", name, daemonId, machine: null };
  const machine = machineFor(standing.hosts, name, daemonId);
  if (!machine) return { kind: "unlisted", name, daemonId };
  return machine.status.kind === "online" ? { kind: "reopen", name, daemonId, machine } : { kind: "offline", name, daemonId };
}
