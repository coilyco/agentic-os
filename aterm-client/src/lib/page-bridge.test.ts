import { describe, expect, it } from "vitest";
import { PAGE_SANDBOX } from "./artifact-pages";
import { bridgedDocument, INVALID_PARAMS, METHOD_NOT_FOUND, PageBridge, PageStoreRefused, STORE_REFUSED } from "./page-bridge";
import type { PageStoreEntry, PageStoreRead } from "./protocol";

const entry = (key: string, value: unknown, rev: number): PageStoreEntry => ({ key, value, rev, updatedAt: "2026-11-28T17:00:00Z", by: "person" });

function setup(reads: PageStoreRead[] = [{ rev: 0, entries: [], full: true }], refuse?: PageStoreRefused) {
  const posted: Record<string, unknown>[] = [];
  const frame = { postMessage: (message: Record<string, unknown>) => posted.push(message) } as unknown as Window;
  const other = { postMessage: () => {} } as unknown as Window;
  const calls: unknown[][] = [];
  // The reader closes the handle over its own page: nothing sent can name another.
  const handle = {
    read: async (since?: number) => {
      calls.push(["read", "pg_mine", since]);
      return reads.shift() ?? { rev: 0, entries: [], full: false };
    },
    write: async (key: string, value: unknown) => {
      calls.push(["write", "pg_mine", key, value]);
      if (refuse) throw refuse;
      return { rev: 7 };
    },
  };
  const bridge = new PageBridge(() => frame, () => handle);
  const send = async (data: unknown, source: Window = frame) => {
    bridge.handle({ source, data } as MessageEvent);
    await new Promise((resolve) => setTimeout(resolve, 0));
  };
  return { bridge, posted, calls, send, other };
}

const rpc = (id: number, method: string, params: unknown = {}) => ({ jsonrpc: "2.0", id, method, params });

describe("PageBridge", () => {
  it("drops a message from any window but the page's own", async () => {
    const { posted, calls, send, other } = setup();
    await send(rpc(1, "store.set", { key: "pick", value: 1 }), other);
    await send(rpc(2, "store.list"), null as unknown as Window);
    expect(calls).toEqual([]);
    expect(posted).toEqual([]);
  });

  it("ignores a page id or artifact id the page supplies", async () => {
    const { posted, calls, send } = setup();
    await send(rpc(1, "store.set", { key: "pick", value: "b", page: "pg_someoneelse", artifact_id: "pg_someoneelse", id: "pg_someoneelse" }));
    expect(calls).toEqual([["write", "pg_mine", "pick", "b"]]);
    expect(posted).toEqual([{ jsonrpc: "2.0", id: 1, result: { rev: 7 } }]);
  });

  it("answers an unknown method with -32601 and touches no store", async () => {
    const { posted, calls, send } = setup();
    await send(rpc(3, "seat.type", { text: "rm -rf" }));
    await send(rpc(4, "store.delete", { key: "pick" }));
    expect(calls).toEqual([]);
    expect(posted.map((reply) => (reply.error as { code: number }).code)).toEqual([METHOD_NOT_FOUND, METHOD_NOT_FOUND]);
  });

  it("refuses a bad key or a missing value as invalid params", async () => {
    const { posted, calls, send } = setup();
    await send(rpc(1, "store.set", { key: "has space", value: 1 }));
    await send(rpc(2, "store.set", { key: "pick" }));
    await send(rpc(3, "store.get", { key: "x".repeat(129) }));
    expect(calls).toEqual([]);
    expect(posted.map((reply) => (reply.error as { code: number }).code)).toEqual([INVALID_PARAMS, INVALID_PARAMS, INVALID_PARAMS]);
  });

  it("ignores what is not a JSON-RPC 2.0 request", async () => {
    const { posted, send } = setup();
    await send("store.list");
    await send({ jsonrpc: "1.0", id: 1, method: "store.list" });
    await send({ jsonrpc: "2.0", method: "store.list" });
    expect(posted).toEqual([]);
  });

  it("passes a refusal through with its reason and wait", async () => {
    const { posted, send } = setup(undefined, new PageStoreRefused("rate_limited", "The page saved too fast.", 2));
    await send(rpc(5, "store.set", { key: "pick", value: 1 }));
    expect(posted).toEqual([{ jsonrpc: "2.0", id: 5, error: { code: STORE_REFUSED, message: "The page saved too fast.", data: { reason: "rate_limited", retry_after: 2 } } }]);
  });

  it("names a locked device, so the page can say why", async () => {
    const { posted, send } = setup(undefined, new PageStoreRefused("locked", "This device is locked."));
    await send(rpc(6, "store.set", { key: "pick", value: 1 }));
    expect((posted[0]!.error as { data: { reason: string } }).data.reason).toBe("locked");
  });

  it("lists live keys, reads only what changed since, and treats a full read as the whole store", async () => {
    const { posted, calls, send } = setup([
      { rev: 3, entries: [entry("a", 1, 1), entry("b", 2, 2), entry("c", 3, 3)], full: true },
      { rev: 5, entries: [entry("b", null, 4), entry("d", 4, 5)], full: false },
      { rev: 9, entries: [entry("z", 26, 9)], full: true },
    ]);
    await send(rpc(1, "store.list"));
    await send(rpc(2, "store.list"));
    await send(rpc(3, "store.get", { key: "a" }));
    expect(calls).toEqual([["read", "pg_mine", undefined], ["read", "pg_mine", 3], ["read", "pg_mine", 5]]);
    expect((posted[1]!.result as { key: string }[]).map((item) => item.key)).toEqual(["a", "c", "d"]);
    expect(posted[2]).toEqual({ jsonrpc: "2.0", id: 3, result: null });
  });

  it("pushes a change to the page, and a later read starts after it", async () => {
    const { bridge, posted, calls, send } = setup([{ rev: 4, entries: [], full: false }]);
    bridge.changed(4, [entry("pick", "b", 4)]);
    expect(posted[0]).toEqual({ jsonrpc: "2.0", method: "store.changed", params: { rev: 4, entries: [{ key: "pick", value: "b", by: "person", updated_at: "2026-11-28T17:00:00Z" }] } });
    await send(rpc(1, "store.get", { key: "pick" }));
    expect(calls).toEqual([["read", "pg_mine", 4]]);
    expect(posted[1]).toEqual({ jsonrpc: "2.0", id: 1, result: "b" });
  });
});

describe("bridgedDocument", () => {
  const doc = bridgedDocument("<html><head><title>T</title><script>window.ran = 1</script></head><body></body></html>", { id: "pg_abcdefghijklmnopqrst", title: "</script><script>alert(1)</script>" });

  it("pins the policy first, then the bridge, before the page's own script", () => {
    const policy = doc.indexOf("Content-Security-Policy");
    const bridge = doc.indexOf("window, \"treehouse\"");
    expect(policy).toBeGreaterThan(-1);
    expect(bridge).toBeGreaterThan(policy);
    expect(bridge).toBeLessThan(doc.indexOf("window.ran"));
    expect(doc).toContain("connect-src 'none'");
  });

  it("cannot be broken out of by a page title", () => {
    expect(doc).not.toContain("</script><script>alert(1)");
    expect(doc).toContain("\\u003c/script>");
  });

  it("runs in a frame that allows scripts and nothing else", () => {
    expect(PAGE_SANDBOX).toBe("allow-scripts");
  });
});
