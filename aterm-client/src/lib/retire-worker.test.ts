import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const SOURCE = readFileSync(new URL("../../pwa/sw-retire.js", import.meta.url), "utf8");

type Handler = (event: unknown) => void;

/** Runs the worker against fakes, so what it leaves behind needs no browser. */
function boot(cacheNames: string[], navigate: (url: string) => Promise<unknown>) {
  const handlers: Record<string, Handler> = {};
  const names = new Set(cacheNames);
  const calls: string[] = [];
  const windows = ["https://old.example/app/?page=one", "https://old.example/app/"].map((url) => ({
    url,
    navigate: (to: string) => (calls.push(`navigate ${to}`), navigate(to)),
  }));
  const self = {
    skipWaiting: async () => void calls.push("skipWaiting"),
    clients: { claim: async () => void calls.push("claim"), matchAll: async () => windows },
    registration: { unregister: async () => void calls.push("unregister") },
    addEventListener: (type: string, handler: Handler) => void (handlers[type] = handler),
  };
  const caches = { keys: async () => [...names], delete: async (name: string) => names.delete(name) };
  new Function("self", "caches", SOURCE)(self, caches);
  const run = async (type: string) => {
    let work: Promise<unknown> = Promise.resolve();
    handlers[type]!({ waitUntil: (promise: Promise<unknown>) => (work = promise) });
    await work;
  };
  return { run, names, calls };
}

describe("the retiring worker", () => {
  it("takes over at once, then unregisters and reloads every window", async () => {
    const worker = boot(["aterm-shell-abc", "someone-else"], async () => null);
    await worker.run("install");
    await worker.run("activate");
    expect([...worker.names]).toEqual(["someone-else"]);
    expect(worker.calls).toEqual(["skipWaiting", "claim", "unregister", "navigate https://old.example/app/?page=one", "navigate https://old.example/app/"]);
  });

  it("still unregisters when a window will not move", async () => {
    const worker = boot(["aterm-shell-abc"], async () => Promise.reject(new TypeError("not allowed")));
    await worker.run("activate");
    expect(worker.calls).toContain("unregister");
    expect(worker.names.size).toBe(0);
  });
});
