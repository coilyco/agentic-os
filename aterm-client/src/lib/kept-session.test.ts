import { describe, expect, it, vi } from "vitest";
import { AccountsClient, AccountsError } from "./accounts";
import { brokeredFor } from "./brokered";
import { nativeTokenStore, type TokenStore } from "./kept-session";

const UV_KEY = "k".repeat(43);
const reply = (refresh: string, extra: object = {}) => ({ access_token: `a-${refresh}`, expires_in: 600, refresh_token: refresh, account_id: "acct_1", name: "kai", ...extra });
const refusal = (error: string) => ({ error, message: error });

/** Accounts answering a queue of replies, and every body it was sent. */
function server(...answers: [number, object][]) {
  const sent: { path: string; body: Record<string, unknown> }[] = [];
  const fetchFake = vi.fn(async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({ path: new URL(String(url)).pathname, body: init?.body ? JSON.parse(String(init.body)) : {} });
    const [status, json] = answers.shift() ?? [200, {}];
    return new Response(status === 204 ? null : JSON.stringify(json), { status });
  }) as unknown as typeof fetch;
  return { sent, fetch: fetchFake };
}

function memory(first: string | null = null): TokenStore & { value: string | null } {
  const store = {
    value: first,
    read: async () => store.value,
    write: async (token: string) => void (store.value = token),
    clear: async () => void (store.value = null),
  };
  return store;
}

const client = (fetchFake: typeof fetch, store?: TokenStore) => new AccountsClient({ baseUrl: "https://accounts.example", fetch: fetchFake, store });

describe("a kept session", () => {
  it("asks to be kept, stores the token with its key, and sends the key with each refresh", async () => {
    const accounts = server([200, reply("r1", { uv_key: UV_KEY })], [200, reply("r2")]);
    const store = memory();
    const app = client(accounts.fetch, store);
    await app.handoff("code", "verifier");
    expect(accounts.sent[0]!.body).toMatchObject({ keep: true });
    expect(JSON.parse(store.value!)).toEqual({ refresh: "r1", key: UV_KEY });
    await app.refresh();
    expect(accounts.sent[1]!.body).toEqual({ refresh_token: "r1", uv_key: UV_KEY });
    expect(JSON.parse(store.value!)).toEqual({ refresh: "r2", key: UV_KEY });
    expect(app.restored).toBe(false);
  });

  it("comes back after a relaunch still able to unlock, sending the kept key", async () => {
    const accounts = server([200, reply("r2")], [200, { token: "unlock-1", expires_in: 120 }]);
    const store = memory(JSON.stringify({ refresh: "r1", key: UV_KEY }));
    const app = client(accounts.fetch, store);
    expect((await app.restore())?.name).toBe("kai");
    expect(accounts.sent[0]!.body).toEqual({ refresh_token: "r1", uv_key: UV_KEY });
    expect(JSON.parse(store.value!)).toEqual({ refresh: "r2", key: UV_KEY });
    expect(app.restored).toBe(true);
    expect(app.readOnly).toBe(false);
    const brokered = brokeredFor(app, { connect: vi.fn() }, "dmn_1");
    await expect(brokered.unlock("dmn_1", "nonce")).resolves.toBe("unlock-1");
    expect(accounts.sent[1]!.body).toMatchObject({ method: "session" });
  });

  it("drops a kept key accounts refuses, so the person signs in once instead of retrying it", async () => {
    const accounts = server([200, reply("r2")], [403, refusal("forbidden")], [200, reply("r3")]);
    const store = memory(JSON.stringify({ refresh: "r1", key: UV_KEY }));
    const app = client(accounts.fetch, store);
    await app.restore();
    const brokered = brokeredFor(app, { connect: vi.fn() }, "dmn_1");
    await expect(brokered.unlock("dmn_1", "nonce")).rejects.toThrow("Sign in once to type.");
    expect(app.readOnly).toBe(true);
    expect(store.value).toBe("r2");
    await app.refresh();
    expect(accounts.sent[2]!.body).toEqual({ refresh_token: "r2" });
  });

  it("reads an entry an earlier build wrote as a session that cannot unlock", async () => {
    const accounts = server([200, reply("r2")], [403, refusal("forbidden")]);
    const store = memory("r1");
    const app = client(accounts.fetch, store);
    expect((await app.restore())?.name).toBe("kai");
    expect(accounts.sent[0]!.body).toEqual({ refresh_token: "r1" });
    expect(store.value).toBe("r2");
    expect(app.restored).toBe(true);
    expect(app.readOnly).toBe(true);
    const brokered = brokeredFor(app, { connect: vi.fn() }, "dmn_1");
    await expect(brokered.unlock("dmn_1", "nonce")).rejects.toThrow("Sign in once to type.");
    expect(accounts.sent.map((call) => call.path)).toEqual(["/v1/auth/refresh", "/v1/unlock/finish"]);
  });

  it("drops the stored token when accounts refuses it, and keeps it through a rate limit or no network", async () => {
    const limited = server([429, refusal("rate_limited")]);
    const store = memory("r1");
    await expect(client(limited.fetch, store).restore()).rejects.toBeInstanceOf(AccountsError);
    expect(store.value).toBe("r1");

    const offline = vi.fn(async () => Promise.reject(new TypeError("offline"))) as unknown as typeof fetch;
    await expect(client(offline, store).restore()).rejects.toMatchObject({ code: "network" });
    expect(store.value).toBe("r1");

    const ended = server([401, refusal("unauthorized")]);
    await expect(client(ended.fetch, store).restore()).rejects.toMatchObject({ status: 401 });
    expect(store.value).toBeNull();
  });

  it("is forgotten on sign-out, and a refresh still in flight cannot bring it back", async () => {
    let answer: (response: Response) => void = () => {};
    const held = new Promise<Response>((done) => (answer = done));
    const fetchFake = vi.fn(async (url: string | URL | Request) => (String(url).endsWith("/refresh") ? held : new Response(JSON.stringify(reply("r1", { uv_key: UV_KEY }))))) as unknown as typeof fetch;
    const store = memory();
    const app = client(fetchFake, store);
    await app.handoff("code", "verifier");
    const late = app.refresh();
    await app.signOut();
    answer(new Response(JSON.stringify(reply("r2"))));
    await expect(late).rejects.toMatchObject({ status: 401 });
    expect(app.session).toBeNull();
    expect(store.value).toBeNull();
  });

  it("signs in to an older accounts that refuses the field, and keeps nothing", async () => {
    const accounts = server([400, refusal("bad_request")], [200, reply("r1")]);
    const store = memory("stale");
    await client(accounts.fetch, store).handoff("code", "verifier");
    expect(accounts.sent[1]!.body).not.toHaveProperty("keep");
    expect(store.value).toBeNull();
  });

  it("is not asked for by a browser page", async () => {
    const accounts = server([200, reply("r1")]);
    const page = client(accounts.fetch);
    await page.handoff("code", "verifier");
    expect(accounts.sent[0]!.body).toEqual({ code: "code", verifier: "verifier" });
    expect(await page.restore()).toBeNull();
  });
});

describe("the native token store", () => {
  it("calls the plugin, and reads as empty when it cannot answer", async () => {
    const invoke = vi.fn(async (command: string) => (command.endsWith("session_read") ? { value: "r1" } : undefined));
    const store = nativeTokenStore({ invoke });
    expect(await store.read()).toBe("r1");
    await store.write("r2");
    await store.clear();
    expect(invoke.mock.calls).toEqual([["plugin:devicekey|session_read", undefined], ["plugin:devicekey|session_write", { value: "r2" }], ["plugin:devicekey|session_clear", undefined]]);
    const broken = nativeTokenStore({ invoke: async () => Promise.reject(new Error("no keychain")) });
    expect(await broken.read()).toBeNull();
    await expect(broken.write("r")).resolves.toBeUndefined();
  });
});
