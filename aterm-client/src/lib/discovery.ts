// Hosts a daemon found on its tailnet (the `hosts` frame). Discovery only suggests
// addresses, so a found host that refuses this device shows as not answering.
import { closeAs, recordClose, trackSocket } from "./conn-log";
import { FORMAT } from "./daemon-host";
import type { Host } from "./protocol";
import { parseHostInput } from "./saved-hosts";
import { parseMachineKind, type MachineKind } from "./machine-kind";

export interface FoundHost {
  name: string;
  host: string;
  port: string;
  version?: string;
  /** The peer's kind from its welcome. Absent from a daemon that predates it. */
  machineKind?: MachineKind;
}

export const FOUND_PREFIX = "found:";

/** The reply's hosts, dropping any entry that is not a name and a port. */
export function parseFound(raw: unknown): FoundHost[] {
  if (!Array.isArray(raw)) return [];
  return raw.flatMap((entry): FoundHost[] => {
    const { name, host, port, version, host_kind } = (entry ?? {}) as Record<string, unknown>;
    if (typeof host !== "string" || typeof port !== "string" || !host || !/^\d+$/.test(port)) return [];
    const machineKind = parseMachineKind(host_kind);
    return [{ name: typeof name === "string" && name ? name : host, host, port, ...(typeof version === "string" ? { version } : {}), ...(machineKind ? { machineKind } : {}) }];
  });
}

function addressOf(daemon: FoundHost): string | null {
  try {
    return parseHostInput(`${daemon.host}:${daemon.port}`).address;
  } catch {
    return null;
  }
}

/** The addresses a set of replies names, as host addresses. */
export function listedAddresses(found: readonly FoundHost[]): Set<string> {
  return new Set(found.flatMap((daemon) => addressOf(daemon) ?? []));
}

/** Ids of found hosts no reply lists now and whose daemon never answered. */
export function staleFoundHosts(hosts: readonly Host[], listed: ReadonlySet<string>): string[] {
  return hosts.filter((host) => host.found && !host.answered && !listed.has(host.address)).map((host) => host.id);
}

/** Each listed address's kind, for rows already shown. A peer with none is left out. */
export function foundKinds(found: readonly FoundHost[]): Map<string, MachineKind> {
  const kinds = new Map<string, MachineKind>();
  for (const daemon of found) {
    const address = addressOf(daemon);
    if (address !== null && daemon.machineKind) kinds.set(address, daemon.machineKind);
  }
  return kinds;
}

/** Hosts for found daemons this device does not list yet, by address. */
export function newFoundHosts(existing: readonly Host[], found: readonly FoundHost[]): Host[] {
  const known = new Set(existing.map((host) => host.address));
  const added: Host[] = [];
  for (const daemon of found) {
    const address = addressOf(daemon);
    if (address === null || known.has(address)) continue;
    known.add(address);
    added.push({ id: `${FOUND_PREFIX}${address}`, label: daemon.name, address, kind: "daemon", found: true, status: { kind: "checking" }, ...(daemon.machineKind ? { machineKind: daemon.machineKind } : {}) });
  }
  return added;
}

interface HostsFrame {
  type: string;
  format?: string;
  error?: string;
  hosts?: unknown;
}

/** Asks the daemon at url which daemons it sees. Rejects when it cannot answer. */
export function discover(url: string, timeoutMs = 10000): Promise<FoundHost[]> {
  return new Promise((resolve, reject) => {
    const socket = new WebSocket(url);
    const openedAt = Date.now();
    trackSocket(socket, "discovery", url, openedAt);
    const timer = setTimeout(() => finish(new Error("no answer")), timeoutMs);
    let settled = false;
    let failed = false;
    function finish(result: FoundHost[] | Error): void {
      if (settled) return;
      settled = true;
      failed = result instanceof Error;
      clearTimeout(timer);
      if (result instanceof Error) closeAs(socket, `discovery: ${result.message}`);
      else socket.close();
      if (result instanceof Error) reject(result);
      else resolve(result);
    }
    socket.addEventListener("open", () => socket.send(JSON.stringify({ type: "hello", format: FORMAT, socket: "discovery" })));
    socket.addEventListener("error", () => finish(new Error("no answer")));
    // An answered refresh is routine and the daemon logs it, so only a failure is kept.
    socket.addEventListener("close", (event) => {
      if (!settled || failed) recordClose(socket, "discovery", url, openedAt, event);
      finish(new Error("closed"));
    });
    socket.addEventListener("message", (event) => {
      const frame = JSON.parse(String(event.data)) as HostsFrame;
      if (frame.type === "welcome") {
        if (frame.error || frame.format !== FORMAT) finish(new Error(frame.error ?? "unsupported format"));
        else socket.send(JSON.stringify({ type: "hosts", id: "discover" }));
      } else if (frame.type === "hosts") finish(parseFound(frame.hosts));
      else if (frame.type === "error") finish(new Error(frame.error ?? "refused"));
    });
  });
}
