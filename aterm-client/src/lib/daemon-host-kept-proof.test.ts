import { afterEach, describe, expect, it, vi } from "vitest";
import { type Brokered, DaemonHost } from "./daemon-host";
import type { ProofStore } from "./resume-store";

// A direct connection's unlock proof, rested across a discarded page (COI-5411).
class StubSocket {
  static all: StubSocket[] = [];
  sent: string[] = [];
  private handlers = new Map<string, ((event: unknown) => void)[]>();
  constructor() {
    StubSocket.all.push(this);
  }
  addEventListener(type: string, handler: (event: unknown) => void): void {
    this.handlers.set(type, [...(this.handlers.get(type) ?? []), handler]);
  }
  send(line: string): void {
    this.sent.push(line);
  }
  close(): void {}
  opened(): void {
    for (const handler of this.handlers.get("open") ?? []) handler({});
  }
  receive(frame: Record<string, unknown>): void {
    for (const handler of this.handlers.get("message") ?? []) handler({ data: JSON.stringify(frame) });
  }
  drop(): void {
    for (const handler of this.handlers.get("close") ?? []) handler({});
  }
  frames(): Record<string, unknown>[] {
    return this.sent.map((line) => JSON.parse(line) as Record<string, unknown>);
  }
}

const LOCKED = { allowed: false, reason: "passkey_required", device_key: "enrolled" };
const WITH = { type: "welcome", format: "aterm.daemon.v1", features: ["typing-guard", "device-key", "resume"], typing: LOCKED };
const HOST = "ws://stub";
const resumes = (socket: StubSocket) => socket.frames().filter((frame) => frame.type === "resume");
const last = () => StubSocket.all.at(-1)!;

function memory(held: Record<string, string> = {}): ProofStore & { held: Record<string, string>; calls: string[] } {
  const store = {
    held,
    calls: [] as string[],
    read: async (host: string) => (store.calls.push(`read ${host}`), store.held[host] ?? null),
    write: async (host: string, proof: string) => void (store.calls.push(`write ${host}`), (store.held[host] = proof)),
    clear: async (host: string) => void (store.calls.push(`clear ${host}`), delete store.held[host]),
  };
  return store;
}

const open = (proofs: ProofStore, via?: Brokered) => {
  vi.stubGlobal("WebSocket", StubSocket);
  return new DaemonHost(HOST, via, undefined, proofs);
};

/** Unlocks with the phone's key, the daemon answering with `proof`. */
async function unlock(host: DaemonHost, proof: string | null): Promise<void> {
  vi.stubGlobal("__TAURI__", {
    core: { invoke: vi.fn(async (command: string) => (command.endsWith("status") ? { enrolled: true, key_id: "k1", biometric: "ready" } : { key_id: "k1", signature: "SIG" })) },
  });
  const socket = last();
  socket.receive(WITH);
  const done = host.deviceKey!.assert();
  const lastFrame = () => socket.frames().at(-1)!;
  await vi.waitFor(() => expect(lastFrame().type).toBe("device_assert_begin"));
  socket.receive({ type: "device_assert_challenge", id: lastFrame().id, challenge: "CHAL" });
  await vi.waitFor(() => expect(lastFrame().type).toBe("device_assert_finish"));
  socket.receive({ type: "device_asserted", id: lastFrame().id, ...(proof ? { resume: proof, expires_in: 600 } : {}) });
  await done;
}

describe("an unlock proof kept across a discarded page", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    vi.useRealTimers();
    StubSocket.all = [];
  });

  it("dials at once and presents a stored proof that was read in time to a locked welcome", async () => {
    const store = memory({ [HOST]: "P1" });
    const host = open(store);
    expect(StubSocket.all).toHaveLength(1);
    await vi.waitFor(() => expect(store.calls).toEqual([`read ${HOST}`]));
    await Promise.resolve();
    last().receive(WITH);
    expect(resumes(last())[0]).toMatchObject({ resume: "P1" });
    host.close();
  });

  it("presents a proof the store returns after the welcome, once it lands", async () => {
    let land!: (proof: string) => void;
    const slow = new Promise<string>((resolve) => void (land = resolve));
    const host = open({ read: () => slow, write: async () => {}, clear: async () => {} });
    expect(StubSocket.all).toHaveLength(1);
    last().receive(WITH);
    expect(resumes(last())).toEqual([]);
    land("P2");
    await vi.waitFor(() => expect(resumes(last())[0]).toMatchObject({ resume: "P2" }));
    host.close();
  });

  it("never holds the dial for a store that does not answer", () => {
    const host = open({ read: () => new Promise<never>(() => {}), write: async () => {}, clear: async () => {} });
    expect(StubSocket.all).toHaveLength(1);
    host.close();
  });

  it("keeps a proof per host, so another address's proof is never presented", async () => {
    const store = memory({ "ws://other": "P9" });
    const host = open(store);
    await vi.waitFor(() => expect(store.calls).toHaveLength(1));
    last().receive(WITH);
    expect(resumes(last())).toEqual([]);
    host.close();
  });

  it("dials as before when the store refuses", async () => {
    const host = open({ read: async () => Promise.reject(new Error("no store")), write: async () => {}, clear: async () => {} });
    last().receive(WITH);
    await Promise.resolve();
    expect(resumes(last())).toEqual([]);
    host.close();
  });

  it("stores the proof an unlock returns, and each one that replaces it", async () => {
    const store = memory();
    const host = open(store);
    await vi.waitFor(() => expect(store.calls.length).toBeGreaterThan(0));
    await unlock(host, "T1");
    expect(store.held).toEqual({ [HOST]: "T1" });
    const first = last();
    first.drop();
    await vi.waitFor(() => expect(StubSocket.all.length).toBeGreaterThan(1), { timeout: 5000 });
    last().opened();
    last().receive(WITH);
    expect(resumes(last())[0]).toMatchObject({ resume: "T1" });
    last().receive({ type: "resumed", id: resumes(last())[0]!.id, resume: "T2", expires_in: 600 });
    await vi.waitFor(() => expect(store.held).toEqual({ [HOST]: "T2" }));
    host.close();
  });

  it("removes the proof when the daemon locks the connection", async () => {
    const store = memory();
    const host = open(store);
    await vi.waitFor(() => expect(store.calls.length).toBeGreaterThan(0));
    await unlock(host, "T1");
    last().receive({ type: "locked", reason: "idle" });
    await vi.waitFor(() => expect(store.held).toEqual({}));
    host.close();
  });

  it("removes the proof when the daemon says the window ended", async () => {
    const store = memory({ [HOST]: "P1" });
    const host = open(store);
    await vi.waitFor(() => expect(store.calls.length).toBeGreaterThan(0));
    last().receive(WITH);
    await vi.waitFor(() => expect(resumes(last())).toHaveLength(1));
    last().receive({ type: "error", id: resumes(last())[0]!.id, code: 6, error: "the unlock ended", reason: "resume_ended" });
    await vi.waitFor(() => expect(store.held).toEqual({}));
    host.close();
  });

  it("removes the proof when the daemon offers no resume", async () => {
    const store = memory({ [HOST]: "P1" });
    const host = open(store);
    await vi.waitFor(() => expect(store.calls.length).toBeGreaterThan(0));
    last().receive({ ...WITH, features: ["typing-guard", "device-key"] });
    await vi.waitFor(() => expect(store.held).toEqual({}));
    host.close();
  });

  it("stores nothing when an unlock names no proof", async () => {
    const store = memory({ [HOST]: "OLD" });
    const host = open(store);
    await vi.waitFor(() => expect(store.calls.length).toBeGreaterThan(0));
    await unlock(host, null);
    await vi.waitFor(() => expect(store.held).toEqual({}));
    host.close();
  });

  it("leaves a brokered connection out of the store", async () => {
    const store = memory({ [HOST]: "P1" });
    const host = open(store, { dial: async () => "ws://channel", unlock: async () => "tok" });
    await vi.waitFor(() => expect(StubSocket.all).toHaveLength(1));
    expect(store.calls).toEqual([]);
    host.close();
  });
});
