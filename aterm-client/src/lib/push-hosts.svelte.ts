// The Notifications section's per-host state (COI-6554): what each host says of its push
// legs, a test push through it, and subscribing this browser to it. Each host is asked on
// its own short socket, so one the page is not attached to can be read and tried.
import { app, placeNow, shortSocketTo } from "./app.svelte";
import { askPushStatus, askPushTest, oneShotPushChannel, PushStatusUnsupported } from "./daemon-host";
import { enablePush, liveBrowser, PushError } from "./push";
import { pushHostAddresses, rememberPushHost } from "./push.svelte";
import type { Host, PushStatus, PushTestResult } from "./protocol";
import { Refusal } from "./typing";

export interface HostPush {
  /** idle before the first read, then reading, ready (a status) or failed (a message). */
  phase: "idle" | "reading" | "ready" | "failed";
  status?: PushStatus;
  /** Why the read failed, in words. Empty when it did not. */
  message: string;
  /** A test push or a subscribe is in flight. */
  busy: "" | "test" | "subscribe";
  test?: PushTestResult;
  /** What the last test or subscribe refused with, in words. */
  action: string;
  actionFailed: boolean;
}

export const hostPush: Record<string, HostPush> = $state({});

const blank = (): HostPush => ({ phase: "idle", message: "", busy: "", action: "", actionFailed: false });
// Read back through the proxy: `??=` yields the plain object, and a change to that one
// never reaches the screen.
const entry = (id: string): HostPush => {
  hostPush[id] ??= blank();
  return hostPush[id]!;
};

/** The machines this section can ask: daemons the page can reach now. */
export const pushHosts = (): Host[] => app.hosts.filter((host) => host.kind === "daemon" && host.status.kind === "online");

/** In words, what a failed ask means for this host. */
function failure(error: unknown, host: Host): string {
  if (error instanceof PushStatusUnsupported) return error.message;
  if (error instanceof Refusal) return `This device is locked on ${host.label}. Unlock it there, then try again.`;
  return error instanceof Error && error.message ? error.message : `${host.label} did not answer.`;
}

/** Reads one host's status. A failure leaves its row saying why, the rest unaffected. */
export async function readHostPush(host: Host): Promise<void> {
  const row = entry(host.id);
  if (row.phase === "reading") return;
  row.phase = "reading";
  try {
    const { url, unlock } = await shortSocketTo(host);
    row.status = await askPushStatus(url, undefined, unlock);
    row.message = "";
    row.phase = "ready";
  } catch (error) {
    row.phase = "failed";
    row.message = failure(error, host);
  }
}

/** Reads every reachable host, one at a time: the broker caps the tickets left unused. */
export async function readAllHostPush(): Promise<void> {
  for (const host of pushHosts()) await readHostPush(host);
}

/** Sends one real test push through a host and shows what each leg did. */
export async function testHostPush(host: Host): Promise<void> {
  const row = entry(host.id);
  if (row.busy) return;
  row.busy = "test";
  row.action = "";
  row.actionFailed = false;
  row.test = undefined;
  try {
    const { url, unlock } = await shortSocketTo(host, true);
    row.test = await askPushTest(url, unlock);
    // The push services took it or did not, and the delivery time may have moved.
    void readHostPush(host);
  } catch (error) {
    row.actionFailed = true;
    row.action = failure(error, host);
  } finally {
    row.busy = "";
  }
}

/** Whether this browser holds a subscription it made through the host. */
export const browserSubscribed = (host: Host): boolean => pushHostAddresses().includes(host.address);

/** Subscribes this browser through the host, again if it already was. */
export async function subscribeHost(host: Host): Promise<void> {
  const row = entry(host.id);
  if (row.busy) return;
  row.busy = "subscribe";
  row.action = "";
  row.actionFailed = false;
  try {
    const { url, unlock } = await shortSocketTo(host, true);
    await enablePush(oneShotPushChannel(url, unlock), liveBrowser(), placeNow());
    rememberPushHost(host.address, true);
    row.action = `This browser is subscribed to ${host.label}.`;
    void readHostPush(host);
  } catch (error) {
    row.actionFailed = true;
    row.action = error instanceof PushError ? error.message : failure(error, host);
  } finally {
    row.busy = "";
  }
}

/** Takes this browser off one host, and off the browser once no host is left. */
export async function unsubscribeHost(host: Host): Promise<void> {
  const row = entry(host.id);
  if (row.busy) return;
  row.busy = "subscribe";
  row.action = "";
  row.actionFailed = false;
  try {
    const browser = liveBrowser();
    const held = await browser.existing();
    if (held) {
      const { url, unlock } = await shortSocketTo(host, true);
      await oneShotPushChannel(url, unlock).unsubscribe(held.endpoint);
    }
    rememberPushHost(host.address, false);
    if (held && pushHostAddresses().length === 0) await held.unsubscribe();
    row.action = `This browser is no longer subscribed to ${host.label}.`;
    void readHostPush(host);
  } catch (error) {
    row.actionFailed = true;
    row.action = failure(error, host);
  } finally {
    row.busy = "";
  }
}
