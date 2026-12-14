// A locked direct connection's way in: the same machine, opened through the account,
// where the account's passkey unlocks it (references/treehouse-broker.md, COI-4762).
import type { Host } from "./protocol";

export type AccountPath =
  | { kind: "none" }
  /** One button. The machine is null until the account's list is in. */
  | { kind: "reopen"; name: string; machine: Host | null }
  | { kind: "offline"; name: string }
  | { kind: "unlisted"; name: string };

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

export function accountPath(standing: Standing): AccountPath {
  if (!standing.configured || standing.brokered || !standing.locked) return { kind: "none" };
  const name = standing.hosts.find((host) => host.id === standing.attachedHostId)?.label;
  if (!name) return { kind: "none" };
  if (!standing.signedIn || !standing.listed) return { kind: "reopen", name, machine: null };
  const machine = machineNamed(standing.hosts, name);
  if (!machine) return { kind: "unlisted", name };
  return machine.status.kind === "online" ? { kind: "reopen", name, machine } : { kind: "offline", name };
}
