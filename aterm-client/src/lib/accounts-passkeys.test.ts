import { beforeEach, describe, expect, it, vi } from "vitest";
import { AccountsClient, AccountsError } from "./accounts";

const session = { access_token: "tok", expires_in: 600, refresh_token: "r1", account_id: "acct_1", name: "kai" };

/** Accounts answering a queue of replies, and every request it was sent. */
function server(...answers: [number, object][]) {
  const sent: { method: string; path: string; auth: string | null; body: Record<string, unknown> }[] = [];
  const fetchFake = vi.fn(async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({ method: String(init?.method), path: new URL(String(url)).pathname, auth: new Headers(init?.headers).get("authorization"), body: init?.body ? JSON.parse(String(init.body)) : {} });
    const [status, json] = answers.shift() ?? [200, {}];
    return new Response(status === 204 ? null : JSON.stringify(json), { status });
  }) as unknown as typeof fetch;
  return { sent, fetch: fetchFake };
}

async function signedIn(...answers: [number, object][]) {
  const accounts = server([200, session], ...answers);
  const client = new AccountsClient({ baseUrl: "https://accounts.example", fetch: accounts.fetch });
  await client.handoff("code", "verifier");
  accounts.sent.length = 0;
  return { client, sent: accounts.sent };
}

beforeEach(() => vi.clearAllMocks());

describe("passkeys on an account", () => {
  it("lists them, with each field accounts can say and none it cannot", async () => {
    const { client, sent } = await signedIn([200, { credentials: [{ id: "a", label: "iCloud Keychain", provider: "iCloud Keychain", created: 1_800_000_000, last_used: 1_800_100_000, current: true, transports: ["internal"], backup_eligible: true, backup_state: true }, { id: "b" }] }]);
    const { passkeys: list, googleLinked } = await client.passkeys();
    expect(googleLinked).toBe(false);
    expect(sent[0]).toMatchObject({ method: "GET", path: "/v1/auth/credentials", auth: "Bearer tok" });
    expect(list[0]).toEqual({ id: "a", label: "iCloud Keychain", provider: "iCloud Keychain", created: 1_800_000_000, lastUsed: 1_800_100_000, current: true, transports: ["internal"], backupEligible: true, backupState: true });
    expect(list[1], "a legacy passkey is a bare Passkey").toEqual({ id: "b", label: "Passkey", current: false, transports: [], backupEligible: false, backupState: false });
  });

  it("reads google_linked from the list", async () => {
    const { client } = await signedIn([200, { credentials: [], google_linked: true }]);
    expect((await client.passkeys()).googleLinked).toBe(true);
  });

  it("renames one by id, encoded, with the bearer", async () => {
    const { client, sent } = await signedIn([200, { id: "a/b", label: "Work laptop" }]);
    expect(await client.renamePasskey("a/b", "Work laptop")).toMatchObject({ id: "a/b", label: "Work laptop" });
    expect(sent[0]).toMatchObject({ method: "PATCH", path: "/v1/auth/credentials/a%2Fb", auth: "Bearer tok" });
    expect(sent[0]!.body).toEqual({ label: "Work laptop" });
  });

  it("removes one by id, encoded, with the bearer", async () => {
    const { client, sent } = await signedIn([204, {}]);
    await client.removePasskey("a/b+c");
    expect(sent[0]).toMatchObject({ method: "DELETE", path: "/v1/auth/credentials/a%2Fb%2Bc", auth: "Bearer tok" });
  });

  it("reports a refused removal as forbidden", async () => {
    const { client } = await signedIn([403, { error: "forbidden", message: "last" }]);
    await expect(client.removePasskey("a")).rejects.toBeInstanceOf(AccountsError);
  });
});

describe("page dismissals on an account", () => {
  const away = { pageId: "pg_1", at: 1_800_000_000_000, dismissed: true };

  it("reads the set with a GET, and merges some with a POST that returns the whole set", async () => {
    const { client, sent } = await signedIn([200, { dismissals: [away] }], [200, { dismissals: [away, { ...away, pageId: "pg_2" }] }]);
    expect(await client.pageDismissals()).toEqual([away]);
    expect(await client.pageDismissals([{ ...away, pageId: "pg_2" }])).toHaveLength(2);
    expect(sent[0]).toMatchObject({ method: "GET", path: "/v1/page-dismissals", auth: "Bearer tok" });
    expect(sent[1]).toMatchObject({ method: "POST", path: "/v1/page-dismissals", auth: "Bearer tok" });
    expect(sent[1]!.body).toEqual({ decisions: [{ ...away, pageId: "pg_2" }] });
  });

  it("surfaces a 404 as a refusal the caller can read", async () => {
    const { client } = await signedIn([404, { error: "not_found", message: "no" }]);
    await expect(client.pageDismissals()).rejects.toMatchObject({ status: 404 });
  });
});
